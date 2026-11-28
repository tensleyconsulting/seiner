package firestore

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tensleyconsulting/seiner/internal/model"
)

type fakeAPI struct {
	databases []Database
	indexes   map[string][]Index
	schedules map[string][]BackupSchedule
	backups   []Backup
	err       error
}

func (f *fakeAPI) ListDatabases(_ context.Context, _ string) ([]Database, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.databases, nil
}

func (f *fakeAPI) ListIndexes(_ context.Context, _, database string) ([]Index, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.indexes[database], nil
}

func (f *fakeAPI) ListBackupSchedules(_ context.Context, _, database string) ([]BackupSchedule, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.schedules[database], nil
}

func (f *fakeAPI) ListBackups(_ context.Context, _, _ string) ([]Backup, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.backups, nil
}

func TestScopeHandling(t *testing.T) {
	t.Parallel()
	p := New(&fakeAPI{err: errors.New("must not be called")})
	for _, scope := range []string{"organizations/1", "folders/2", ""} {
		got, err := p.List(context.Background(), scope)
		if err != nil || len(got) != 0 {
			t.Errorf("List(%q) = %v, %v; want nil, nil", scope, got, err)
		}
		if perms := p.ListPermissions(scope); len(perms) != 0 {
			t.Errorf("ListPermissions(%q) = %v, want nil", scope, perms)
		}
	}
	if got := p.ListPermissions("projects/p"); !slices.Equal(got, []string{"datastore.databases.list"}) {
		t.Errorf("ListPermissions(projects/p) = %v", got)
	}
}

func TestDatabaseMapping(t *testing.T) {
	t.Parallel()
	created := time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		databases: []Database{{
			Name:             "(default)",
			Location:         "nam5",
			Type:             "FIRESTORE_NATIVE",
			Edition:          "STANDARD",
			ConcurrencyMode:  "OPTIMISTIC",
			PITR:             "POINT_IN_TIME_RECOVERY_ENABLED",
			VersionRetention: "604800s",
			DeleteProtection: "DELETE_PROTECTION_ENABLED",
			FreeTier:         true,
			KMSKey:           "projects/p/locations/us/keyRings/r/cryptoKeys/k",
			Created:          created,
		}},
	}
	got, err := New(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d, want 1", len(got))
	}
	r := got[0]
	if r.ID != "projects/p/databases/(default)" || r.Name != "(default)" || r.Service != model.ServiceFirestore || r.ScopeID != "projects/p" || r.Location != "nam5" {
		t.Fatalf("unexpected header: %+v", r)
	}
	if r.Status != model.StatusUnknown || !r.Created.Equal(created) {
		t.Errorf("status=%v created=%v", r.Status, r.Created)
	}
	if r.Metadata["pitr"] != "enabled" || r.Metadata["versionRetention"] != "7d" || r.Metadata["deleteProtection"] != "enabled" || r.Metadata["freeTier"] != "yes" {
		t.Errorf("metadata=%+v", r.Metadata)
	}
	if len(r.Facets) != 3 || r.Facets[0].ID != model.FacetIndexes || r.Facets[1].ID != model.FacetBackupSchedules || r.Facets[2].ID != model.FacetBackups {
		t.Errorf("facets=%+v", r.Facets)
	}
}

func TestStatusMapping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		state string
		want  model.ResourceStatus
	}{
		{"READY", model.StatusHealthy},
		{"CREATING", model.StatusWarning},
		{"NEEDS_REPAIR", model.StatusError},
		{"STATE_UNSPECIFIED", model.StatusUnknown},
		{"", model.StatusUnknown},
	} {
		if got := indexStatus(tc.state); got != tc.want {
			t.Errorf("indexStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
	for _, tc := range []struct {
		state string
		want  model.ResourceStatus
	}{
		{"READY", model.StatusHealthy},
		{"CREATING", model.StatusWarning},
		{"BACKUP_STATE_UNSPECIFIED", model.StatusUnknown},
		{"", model.StatusUnknown},
	} {
		if got := backupStatus(tc.state); got != tc.want {
			t.Errorf("backupStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
}

func TestFacets(t *testing.T) {
	t.Parallel()
	parent := model.Resource{
		ID:       "projects/p/databases/(default)",
		Name:     "(default)",
		Service:  model.ServiceFirestore,
		ScopeID:  "projects/p",
		Location: "nam5",
	}
	snapTime := time.Date(2026, 10, 30, 2, 0, 0, 0, time.UTC)
	expTime := time.Date(2026, 11, 6, 2, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		indexes: map[string][]Index{
			"(default)": {{
				ID:              "projects/p/databases/(default)/collectionGroups/orders/indexes/idx1",
				CollectionGroup: "orders",
				IndexID:         "idx1",
				QueryScope:      "COLLECTION",
				APIScope:        "ANY_API",
				State:           "READY",
				Fields:          []string{"status ASC", "createdAt DESC"},
			}},
		},
		schedules: map[string][]BackupSchedule{
			"(default)": {{
				ID:         "projects/p/databases/(default)/backupSchedules/s1",
				Name:       "s1",
				Recurrence: "daily",
				Retention:  "604800s",
			}},
		},
		backups: []Backup{
			{
				ID:            "projects/p/locations/nam5/backups/b1",
				Name:          "b1",
				Location:      "nam5",
				Database:      "projects/p/databases/(default)",
				State:         "READY",
				SnapshotTime:  snapTime,
				ExpireTime:    expTime,
				SizeBytes:     2 * 1024 * 1024,
				DocumentCount: 100,
				IndexCount:    2,
			},
			{
				ID:       "projects/p/locations/nam5/backups/other",
				Name:     "other",
				Location: "nam5",
				Database: "projects/p/databases/other-db",
				State:    "READY",
			},
		},
	}
	p := New(f)

	idxs, trunc, err := p.ListRelated(context.Background(), parent, model.FacetIndexes)
	if err != nil || trunc || len(idxs) != 1 || idxs[0].Name != "orders (status ASC, createdAt DESC)" || idxs[0].ParentID != parent.ID {
		t.Fatalf("indexes=%+v trunc=%v err=%v", idxs, trunc, err)
	}
	scheds, trunc, err := p.ListRelated(context.Background(), parent, model.FacetBackupSchedules)
	if err != nil || trunc || len(scheds) != 1 || scheds[0].Name != "daily (7d retention)" || scheds[0].ParentID != parent.ID {
		t.Fatalf("schedules=%+v trunc=%v err=%v", scheds, trunc, err)
	}
	bks, trunc, err := p.ListRelated(context.Background(), parent, model.FacetBackups)
	if err != nil || trunc || len(bks) != 1 || bks[0].Name != "2026-10-30 02:00 UTC" || bks[0].Metadata["size"] != "2.0 MiB" {
		t.Fatalf("backups=%+v trunc=%v err=%v", bks, trunc, err)
	}

	// Wrong parent or undeclared facet returns nil, false, nil.
	wrong := parent
	wrong.Service = model.ServiceCloudStorage
	if got, _, err := p.ListRelated(context.Background(), wrong, model.FacetIndexes); err != nil || got != nil {
		t.Errorf("wrong parent: %v, %v", got, err)
	}
	if got, _, err := p.ListRelated(context.Background(), parent, model.FacetPermissions); err != nil || got != nil {
		t.Errorf("wrong facet: %v, %v", got, err)
	}
}

func TestErrorPropagation(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	p := New(&fakeAPI{err: sentinel})
	if _, err := p.List(context.Background(), "projects/p"); !errors.Is(err, sentinel) {
		t.Errorf("List err=%v", err)
	}
	parent := model.Resource{ID: "projects/p/databases/(default)", Service: model.ServiceFirestore, ScopeID: "projects/p", Location: "nam5"}
	for _, facet := range []string{model.FacetIndexes, model.FacetBackupSchedules, model.FacetBackups} {
		if _, _, err := p.ListRelated(context.Background(), parent, facet); !errors.Is(err, sentinel) {
			t.Errorf("%s err=%v", facet, err)
		}
	}
}
