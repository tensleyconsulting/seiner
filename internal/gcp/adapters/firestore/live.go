package firestore

import (
	"context"
	"log/slog"
	"strings"
	"time"

	fs "google.golang.org/api/firestore/v1"
	"google.golang.org/api/option"

	"github.com/tensleyconsulting/seiner/internal/gcp/lazy"
	"github.com/tensleyconsulting/seiner/internal/model"
)

type liveAPI struct{ svc *fs.Service }

// NewLazy defers client construction to the first call, so a slow or failing
// constructor cannot block startup; the failure surfaces as this service's
// ProviderError instead.
func NewLazy(opts ...option.ClientOption) Provider {
	l := lazy.New(func(ctx context.Context) (*fs.Service, error) {
		return fs.NewService(ctx, opts...)
	})
	return New(lazyAPI{l: l})
}

type lazyAPI struct{ l *lazy.Value[*fs.Service] }

func (a lazyAPI) ListDatabases(ctx context.Context, project string) ([]Database, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListDatabases(ctx, project)
}

func (a lazyAPI) ListIndexes(ctx context.Context, project, database string) ([]Index, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListIndexes(ctx, project, database)
}

func (a lazyAPI) ListBackupSchedules(ctx context.Context, project, database string) ([]BackupSchedule, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListBackupSchedules(ctx, project, database)
}

func (a lazyAPI) ListBackups(ctx context.Context, project, location string) ([]Backup, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListBackups(ctx, project, location)
}

var (
	_ API = lazyAPI{}
	_ API = liveAPI{}
)

func (a liveAPI) ListDatabases(ctx context.Context, project string) ([]Database, error) {
	resp, err := a.svc.Projects.Databases.List("projects/" + project).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	if len(resp.Unreachable) > 0 {
		slog.Debug("firestore: unreachable databases", "project", project, "unreachable", resp.Unreachable)
	}
	out := make([]Database, 0, len(resp.Databases))
	for _, db := range resp.Databases {
		out = append(out, fromDatabase(db))
	}
	return out, nil
}

func (a liveAPI) ListIndexes(ctx context.Context, project, database string) ([]Index, error) {
	var out []Index
	parent := "projects/" + project + "/databases/" + database + "/collectionGroups/-"
	err := a.svc.Projects.Databases.CollectionGroups.Indexes.List(parent).Pages(ctx, func(resp *fs.GoogleFirestoreAdminV1ListIndexesResponse) error {
		for _, idx := range resp.Indexes {
			out = append(out, fromIndex(idx))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListBackupSchedules(ctx context.Context, project, database string) ([]BackupSchedule, error) {
	parent := "projects/" + project + "/databases/" + database
	resp, err := a.svc.Projects.Databases.BackupSchedules.List(parent).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	out := make([]BackupSchedule, 0, len(resp.BackupSchedules))
	for _, s := range resp.BackupSchedules {
		out = append(out, fromBackupSchedule(s))
	}
	return out, nil
}

func (a liveAPI) ListBackups(ctx context.Context, project, location string) ([]Backup, error) {
	parent := "projects/" + project + "/locations/" + location
	resp, err := a.svc.Projects.Locations.Backups.List(parent).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	if len(resp.Unreachable) > 0 {
		slog.Debug("firestore: unreachable backup locations", "project", project, "unreachable", resp.Unreachable)
	}
	out := make([]Backup, 0, len(resp.Backups))
	for _, b := range resp.Backups {
		out = append(out, fromBackup(b))
	}
	return out, nil
}

func fromDatabase(db *fs.GoogleFirestoreAdminV1Database) Database {
	out := Database{
		Name:             lastSeg(db.Name),
		Location:         db.LocationId,
		Type:             db.Type,
		Edition:          db.DatabaseEdition,
		ConcurrencyMode:  db.ConcurrencyMode,
		PITR:             db.PointInTimeRecoveryEnablement,
		VersionRetention: db.VersionRetentionPeriod,
		DeleteProtection: db.DeleteProtectionState,
		FreeTier:         db.FreeTier,
		Created:          parseTime(db.CreateTime),
		DeleteTime:       parseTime(db.DeleteTime),
	}
	if db.CmekConfig != nil {
		out.KMSKey = db.CmekConfig.KmsKeyName
	}
	return out
}

func fromIndex(idx *fs.GoogleFirestoreAdminV1Index) Index {
	var cg string
	if n, ok := model.ParseName(idx.Name); ok && len(n.Rest) >= 2 && n.Rest[0] == "collectionGroups" {
		cg = n.Rest[1]
	}
	fields := make([]string, 0, len(idx.Fields))
	for _, f := range idx.Fields {
		if f.FieldPath == "" {
			continue
		}
		switch {
		case f.Order == "ASCENDING":
			fields = append(fields, f.FieldPath+" ASC")
		case f.Order == "DESCENDING":
			fields = append(fields, f.FieldPath+" DESC")
		case f.ArrayConfig == "CONTAINS":
			fields = append(fields, f.FieldPath+" CONTAINS")
		case f.VectorConfig != nil:
			fields = append(fields, f.FieldPath+" VECTOR")
		default:
			fields = append(fields, f.FieldPath)
		}
	}
	return Index{
		ID:              idx.Name,
		CollectionGroup: cg,
		IndexID:         lastSeg(idx.Name),
		QueryScope:      idx.QueryScope,
		APIScope:        idx.ApiScope,
		State:           idx.State,
		Fields:          fields,
	}
}

func fromBackupSchedule(s *fs.GoogleFirestoreAdminV1BackupSchedule) BackupSchedule {
	rec := ""
	switch {
	case s.DailyRecurrence != nil:
		rec = "daily"
	case s.WeeklyRecurrence != nil:
		rec = "weekly"
		if s.WeeklyRecurrence.Day != "" && s.WeeklyRecurrence.Day != "DAY_OF_WEEK_UNSPECIFIED" {
			rec += " (" + s.WeeklyRecurrence.Day + ")"
		}
	}
	return BackupSchedule{
		ID:         s.Name,
		Name:       lastSeg(s.Name),
		Recurrence: rec,
		Retention:  s.Retention,
		Created:    parseTime(s.CreateTime),
	}
}

func fromBackup(b *fs.GoogleFirestoreAdminV1Backup) Backup {
	var loc string
	if n, ok := model.ParseName(b.Name); ok {
		loc = n.Location
	}
	out := Backup{
		ID:           b.Name,
		Name:         lastSeg(b.Name),
		Location:     loc,
		Database:     b.Database,
		State:        b.State,
		SnapshotTime: parseTime(b.SnapshotTime),
		ExpireTime:   parseTime(b.ExpireTime),
	}
	if b.Stats != nil {
		out.SizeBytes = b.Stats.SizeBytes
		out.DocumentCount = b.Stats.DocumentCount
		out.IndexCount = b.Stats.IndexCount
	}
	return out
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func lastSeg(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}
