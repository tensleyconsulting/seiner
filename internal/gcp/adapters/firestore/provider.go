package firestore

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tensleyconsulting/seiner/internal/gcp/display"
	"github.com/tensleyconsulting/seiner/internal/model"
)

// Provider implements model.ResourceProvider and model.RelatedLister for Cloud Firestore.
type Provider struct{ api API }

// New builds a Firestore databases provider.
func New(api API) Provider { return Provider{api: api} }

func (p Provider) Service() model.ServiceType { return model.ServiceFirestore }

func (p Provider) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "datastore.databases.list")
}

func (p Provider) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("firestore: no API")
	}
	dbs, err := p.api.ListDatabases(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(dbs))
	for _, db := range dbs {
		out = append(out, databaseResource(project, db))
	}
	return out, nil
}

// ListRelated lists a Firestore database's composite indexes, backup schedules,
// or backups.
func (p Provider) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServiceFirestore {
		return nil, false, nil
	}
	switch facetID {
	case model.FacetIndexes, model.FacetBackupSchedules, model.FacetBackups:
	default:
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("firestore: no API")
	}
	switch facetID {
	case model.FacetIndexes:
		idxs, err := p.api.ListIndexes(ctx, n.Project, n.Name)
		if err != nil {
			return nil, false, err
		}
		out := make([]model.Resource, 0, len(idxs))
		for _, idx := range idxs {
			out = append(out, indexResource(parent, idx))
		}
		return out, false, nil

	case model.FacetBackupSchedules:
		scheds, err := p.api.ListBackupSchedules(ctx, n.Project, n.Name)
		if err != nil {
			return nil, false, err
		}
		out := make([]model.Resource, 0, len(scheds))
		for _, s := range scheds {
			out = append(out, backupScheduleResource(parent, s))
		}
		return out, false, nil

	case model.FacetBackups:
		loc := parent.Location
		if loc == "" {
			loc = "-"
		}
		backups, err := p.api.ListBackups(ctx, n.Project, loc)
		if err != nil {
			return nil, false, err
		}
		out := make([]model.Resource, 0, len(backups))
		for _, b := range backups {
			if b.Database != "" && b.Database != parent.ID {
				continue
			}
			out = append(out, backupResource(parent, b))
		}
		return out, false, nil
	}
	return nil, false, nil
}

func databaseResource(project string, db Database) model.Resource {
	md := map[string]string{}
	if db.Type != "" && db.Type != "DATABASE_TYPE_UNSPECIFIED" {
		md["type"] = db.Type
	}
	if db.Edition != "" && db.Edition != "DATABASE_EDITION_UNSPECIFIED" {
		md["edition"] = db.Edition
	}
	if db.ConcurrencyMode != "" && db.ConcurrencyMode != "CONCURRENCY_MODE_UNSPECIFIED" {
		md["concurrency"] = db.ConcurrencyMode
	}
	if p := formatEnabled(db.PITR, "POINT_IN_TIME_RECOVERY_ENABLED", "POINT_IN_TIME_RECOVERY_DISABLED"); p != "" {
		md["pitr"] = p
	}
	if d := formatDuration(db.VersionRetention); d != "" {
		md["versionRetention"] = d
	}
	if dp := formatEnabled(db.DeleteProtection, "DELETE_PROTECTION_ENABLED", "DELETE_PROTECTION_DISABLED"); dp != "" {
		md["deleteProtection"] = dp
	}
	if db.FreeTier {
		md["freeTier"] = "yes"
	}
	if db.KMSKey != "" {
		md["kmsKey"] = db.KMSKey
	}
	st := model.StatusUnknown
	state := ""
	if !db.DeleteTime.IsZero() {
		st = model.StatusWarning
		state = "DELETING"
	}
	return model.Resource{
		ID:       "projects/" + project + "/databases/" + db.Name,
		Name:     db.Name,
		Service:  model.ServiceFirestore,
		ScopeID:  "projects/" + project,
		Location: db.Location,
		Status:   st,
		State:    state,
		Created:  db.Created,
		Metadata: md,
		Fields:   model.FieldsOf(md, "type", "edition", "concurrency", "pitr", "versionRetention", "deleteProtection", "freeTier", "kmsKey"),
		Facets: []model.Facet{
			{ID: model.FacetIndexes, Label: "Indexes", Optional: true},
			{ID: model.FacetBackupSchedules, Label: "Backup Schedules", Optional: true},
			{ID: model.FacetBackups, Label: "Backups", Optional: true},
		},
	}
}

func indexResource(parent model.Resource, idx Index) model.Resource {
	md := map[string]string{}
	if idx.CollectionGroup != "" {
		md["collectionGroup"] = idx.CollectionGroup
	}
	fieldsStr := strings.Join(idx.Fields, ", ")
	if fieldsStr != "" {
		md["fields"] = fieldsStr
	}
	if idx.QueryScope != "" && idx.QueryScope != "QUERY_SCOPE_UNSPECIFIED" {
		md["queryScope"] = idx.QueryScope
	}
	if idx.APIScope != "" && idx.APIScope != "API_SCOPE_UNSPECIFIED" {
		md["apiScope"] = idx.APIScope
	}
	name := idx.IndexID
	if idx.CollectionGroup != "" && fieldsStr != "" {
		name = idx.CollectionGroup + " (" + fieldsStr + ")"
	} else if idx.CollectionGroup != "" {
		name = idx.CollectionGroup
	}
	return model.Resource{
		ID:       idx.ID,
		Name:     name,
		Service:  model.ServiceFirestoreIndex,
		ScopeID:  parent.ScopeID,
		ParentID: parent.ID,
		FacetID:  model.FacetIndexes,
		Location: parent.Location,
		Status:   indexStatus(idx.State),
		State:    cleanState(idx.State),
		Metadata: md,
		Fields:   model.FieldsOf(md, "collectionGroup", "fields", "queryScope", "apiScope"),
	}
}

func backupScheduleResource(parent model.Resource, s BackupSchedule) model.Resource {
	md := map[string]string{}
	if s.Recurrence != "" {
		md["recurrence"] = s.Recurrence
	}
	ret := formatDuration(s.Retention)
	if ret != "" {
		md["retention"] = ret
	}
	name := s.Name
	if s.Recurrence != "" {
		name = s.Recurrence
		if ret != "" {
			name += " (" + ret + " retention)"
		}
	}
	return model.Resource{
		ID:       s.ID,
		Name:     name,
		Service:  model.ServiceFirestoreBackupSchedule,
		ScopeID:  parent.ScopeID,
		ParentID: parent.ID,
		FacetID:  model.FacetBackupSchedules,
		Location: parent.Location,
		Status:   model.StatusUnknown,
		Created:  s.Created,
		Metadata: md,
		Fields:   model.FieldsOf(md, "recurrence", "retention"),
	}
}

func backupResource(parent model.Resource, b Backup) model.Resource {
	md := map[string]string{}
	if exp := display.Stamp(b.ExpireTime); exp != "" {
		md["expires"] = exp
	}
	if b.SizeBytes > 0 {
		md["size"] = formatBytes(b.SizeBytes)
	}
	if b.DocumentCount > 0 {
		md["documents"] = strconv.FormatInt(b.DocumentCount, 10)
	}
	if b.IndexCount > 0 {
		md["indexes"] = strconv.FormatInt(b.IndexCount, 10)
	}
	name := display.Stamp(b.SnapshotTime)
	if name == "" {
		name = b.Name
	}
	loc := b.Location
	if loc == "" {
		loc = parent.Location
	}
	return model.Resource{
		ID:       b.ID,
		Name:     name,
		Service:  model.ServiceFirestoreBackup,
		ScopeID:  parent.ScopeID,
		ParentID: parent.ID,
		FacetID:  model.FacetBackups,
		Location: loc,
		Status:   backupStatus(b.State),
		State:    cleanState(b.State),
		Created:  b.SnapshotTime,
		Metadata: md,
		Fields:   model.FieldsOf(md, "expires", "size", "documents", "indexes"),
	}
}

func indexStatus(state string) model.ResourceStatus {
	switch state {
	case "READY":
		return model.StatusHealthy
	case "CREATING":
		return model.StatusWarning
	case "NEEDS_REPAIR":
		return model.StatusError
	default:
		return model.StatusUnknown
	}
}

func backupStatus(state string) model.ResourceStatus {
	switch state {
	case "READY":
		return model.StatusHealthy
	case "CREATING":
		return model.StatusWarning
	default:
		return model.StatusUnknown
	}
}

func cleanState(state string) string {
	if state == "STATE_UNSPECIFIED" || state == "BACKUP_STATE_UNSPECIFIED" {
		return ""
	}
	return state
}

func formatEnabled(v, enabled, disabled string) string {
	switch v {
	case enabled:
		return "enabled"
	case disabled:
		return "disabled"
	default:
		return ""
	}
}

func formatDuration(raw string) string {
	if raw == "" {
		return ""
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return raw
	}
	switch {
	case d%(24*time.Hour) == 0:
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", d/time.Minute)
	default:
		return d.String()
	}
}

func formatBytes(n int64) string {
	const (
		kib = 1024
		mib = 1024 * kib
		gib = 1024 * mib
	)
	switch {
	case n >= gib:
		return fmt.Sprintf("%.1f GiB", float64(n)/gib)
	case n >= mib:
		return fmt.Sprintf("%.1f MiB", float64(n)/mib)
	case n >= kib:
		return fmt.Sprintf("%.1f KiB", float64(n)/kib)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

var (
	_ model.ResourceProvider   = Provider{}
	_ model.PermissionDeclarer = Provider{}
	_ model.RelatedLister      = Provider{}
)
