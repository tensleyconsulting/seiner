package pubsub

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tensleyconsulting/seiner/internal/model"
)

type fakeAPI struct {
	topics       []Topic
	topicSubs    map[string][]string
	subs         []Subscription
	subsErr      error
	schemas      []Schema
	snapshots    []Snapshot
	topicIAM     map[string][]Binding
	subIAM       map[string][]Binding
	schemaIAM    map[string][]Binding
	snapshotIAM  map[string][]Binding
	err          error
	calledTopics bool
}

func (f *fakeAPI) ListTopics(_ context.Context, _ string) ([]Topic, error) {
	f.calledTopics = true
	if f.err != nil {
		return nil, f.err
	}
	return f.topics, nil
}

func (f *fakeAPI) ListTopicSubscriptions(_ context.Context, _, topic string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.topicSubs[topic], nil
}

func (f *fakeAPI) ListSubscriptions(_ context.Context, _ string) ([]Subscription, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.subsErr != nil {
		return nil, f.subsErr
	}
	return f.subs, nil
}

func (f *fakeAPI) ListSchemas(_ context.Context, _ string) ([]Schema, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.schemas, nil
}

func (f *fakeAPI) ListSnapshots(_ context.Context, _ string) ([]Snapshot, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.snapshots, nil
}

func (f *fakeAPI) GetTopicIAMPolicy(_ context.Context, _, topic string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.topicIAM[topic], nil
}

func (f *fakeAPI) GetSubscriptionIAMPolicy(_ context.Context, _, sub string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.subIAM[sub], nil
}

func (f *fakeAPI) GetSchemaIAMPolicy(_ context.Context, _, schema string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.schemaIAM[schema], nil
}

func (f *fakeAPI) GetSnapshotIAMPolicy(_ context.Context, _, snapshot string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.snapshotIAM[snapshot], nil
}

func TestScopeHandling(t *testing.T) {
	t.Parallel()
	providers := []struct {
		name string
		make func(API) model.ResourceProvider
		perm string
	}{
		{"topics", func(a API) model.ResourceProvider { return NewTopics(a) }, "pubsub.topics.list"},
		{"subscriptions", func(a API) model.ResourceProvider { return NewSubscriptions(a) }, "pubsub.subscriptions.list"},
		{"schemas", func(a API) model.ResourceProvider { return NewSchemas(a) }, "pubsub.schemas.list"},
		{"snapshots", func(a API) model.ResourceProvider { return NewSnapshots(a) }, "pubsub.snapshots.list"},
	}
	for _, pr := range providers {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			f := &fakeAPI{err: errors.New("must not be called")}
			p := pr.make(f)
			for _, scope := range []string{"organizations/1", "folders/2", ""} {
				got, err := p.List(context.Background(), scope)
				if err != nil || len(got) != 0 {
					t.Errorf("List(%q) = %v, %v; want nil, nil", scope, got, err)
				}
				pd := p.(model.PermissionDeclarer)
				if perms := pd.ListPermissions(scope); len(perms) != 0 {
					t.Errorf("ListPermissions(%q) = %v, want nil", scope, perms)
				}
			}
			pd := p.(model.PermissionDeclarer)
			if got := pd.ListPermissions("projects/p"); !slices.Equal(got, []string{pr.perm}) {
				t.Errorf("ListPermissions(projects/p) = %v, want [%s]", got, pr.perm)
			}
		})
	}
}

func TestTopicsMapping(t *testing.T) {
	t.Parallel()
	f := &fakeAPI{
		topics: []Topic{{
			Name:             "events",
			State:            "ACTIVE",
			Retention:        "604800s",
			Schema:           "projects/p/schemas/ev-schema",
			SchemaEncoding:   "JSON",
			StorageRegions:   []string{"us-central1", "us-east1"},
			EnforceInTransit: true,
			IngestionSource:  "Cloud Storage",
			KMSKey:           "projects/p/locations/us/keyRings/r/cryptoKeys/k",
			Labels:           map[string]string{"env": "prod"},
		}},
	}
	got, err := NewTopics(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d, want 1", len(got))
	}
	r := got[0]
	if r.ID != "projects/p/topics/events" || r.Name != "events" || r.Service != model.ServicePubSub || r.ScopeID != "projects/p" || r.Location != "global" {
		t.Fatalf("unexpected header fields: %+v", r)
	}
	if r.Status != model.StatusHealthy || r.State != "ACTIVE" {
		t.Errorf("status=%v state=%q", r.Status, r.State)
	}
	if r.Labels["env"] != "prod" {
		t.Errorf("labels=%v", r.Labels)
	}
	wantFields := []model.Field{
		{Key: "retention", Value: "7d"},
		{Key: "schema", Value: "ev-schema (JSON)"},
		{Key: "storageRegions", Value: "us-central1, us-east1 (in-transit enforced)"},
		{Key: "ingestion", Value: "Cloud Storage"},
		{Key: "kmsKey", Value: "projects/p/locations/us/keyRings/r/cryptoKeys/k"},
	}
	if !slices.Equal(r.Fields, wantFields) {
		t.Errorf("fields=%+v\nwant  =%+v", r.Fields, wantFields)
	}
	if len(r.Facets) != 2 || r.Facets[0].ID != model.FacetSubscriptions || r.Facets[1].ID != model.FacetPermissions || !r.Facets[1].Optional {
		t.Errorf("facets=%+v", r.Facets)
	}
}

func TestTopicStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		state string
		want  model.ResourceStatus
	}{
		{"ACTIVE", model.StatusHealthy},
		{"INGESTION_RESOURCE_ERROR", model.StatusError},
		{"STATE_UNSPECIFIED", model.StatusUnknown},
		{"", model.StatusUnknown},
		{"SOMETHING_NEW", model.StatusUnknown},
	}
	for _, tc := range cases {
		if got := topicStatus(tc.state); got != tc.want {
			t.Errorf("topicStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
}

func TestSubscriptionsMappingAndStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		sub        Subscription
		wantStatus model.ResourceStatus
		wantState  string
		wantBadge  string
	}{
		{
			name: "active pull",
			sub: Subscription{
				Name:                "events-sub",
				Topic:               "projects/p/topics/events",
				State:               "ACTIVE",
				Delivery:            "pull",
				AckDeadlineSeconds:  30,
				Retention:           "604800s",
				ExpirationSet:       true,
				Filter:              `attributes.type = "order"`,
				DeadLetterTopic:     "projects/p/topics/events-dlq",
				MaxDeliveryAttempts: 5,
				MinRetryBackoff:     "10s",
				MaxRetryBackoff:     "600s",
				Ordering:            true,
				ExactlyOnce:         true,
				RetainAcked:         true,
				Labels:              map[string]string{"team": "web"},
			},
			wantStatus: model.StatusHealthy,
			wantState:  "ACTIVE",
		},
		{
			name:       "detached",
			sub:        Subscription{Name: "old", Topic: "projects/p/topics/events", State: "ACTIVE", Detached: true},
			wantStatus: model.StatusWarning,
			wantState:  "DETACHED",
			wantBadge:  "DETACHED",
		},
		{
			name:       "deleted topic",
			sub:        Subscription{Name: "orphan", Topic: deletedTopic, State: "ACTIVE"},
			wantStatus: model.StatusWarning,
			wantState:  "ACTIVE",
			wantBadge:  "DELETED TOPIC",
		},
		{
			name:       "resource error",
			sub:        Subscription{Name: "broken-bq", Topic: "projects/p/topics/events", State: "RESOURCE_ERROR"},
			wantStatus: model.StatusError,
			wantState:  "RESOURCE_ERROR",
		},
		{
			name:       "unknown state",
			sub:        Subscription{Name: "mystery", Topic: "projects/p/topics/events", State: "STATE_UNSPECIFIED"},
			wantStatus: model.StatusUnknown,
			wantState:  "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := NewSubscriptions(&fakeAPI{subs: []Subscription{tc.sub}}).List(context.Background(), "projects/p")
			if err != nil {
				t.Fatal(err)
			}
			r := got[0]
			if r.Status != tc.wantStatus || r.State != tc.wantState || r.Badge != tc.wantBadge {
				t.Errorf("got (%v, %q, %q), want (%v, %q, %q)", r.Status, r.State, r.Badge, tc.wantStatus, tc.wantState, tc.wantBadge)
			}
			if tc.name == "active pull" {
				if r.Metadata["expiration"] != "never" || r.Metadata["deadLetterTopic"] != "events-dlq (max 5)" || r.Metadata["retry"] != "10s – 10m" {
					t.Errorf("metadata=%+v", r.Metadata)
				}
			}
		})
	}
}

func TestSchemasAndSnapshotsMapping(t *testing.T) {
	t.Parallel()
	created := time.Date(2025, 4, 10, 15, 30, 0, 0, time.UTC)
	expires := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		schemas: []Schema{
			{Name: "event-schema", Type: "AVRO", RevisionID: "a1b2c3d4", RevisionCreated: created, Definition: `{"type":"record"}`},
			{Name: "empty-def", Type: "PROTOCOL_BUFFER"},
		},
		snapshots: []Snapshot{
			{Name: "snap-1", Topic: "projects/p/topics/events", Expires: expires, Labels: map[string]string{"env": "prod"}},
		},
	}

	schemas, err := NewSchemas(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(schemas) != 2 {
		t.Fatalf("schemas len=%d", len(schemas))
	}
	if schemas[0].ID != "projects/p/schemas/event-schema" || schemas[0].Status != model.StatusUnknown || !schemas[0].Created.Equal(created) {
		t.Errorf("schema[0]=%+v", schemas[0])
	}
	if len(schemas[0].Copies) != 1 || schemas[0].Copies[0].Title != "Schema definition" || schemas[0].Copies[0].Text != `{"type":"record"}` {
		t.Errorf("schema[0].Copies=%+v", schemas[0].Copies)
	}
	if len(schemas[1].Copies) != 0 {
		t.Errorf("schema[1].Copies=%+v, want empty", schemas[1].Copies)
	}

	snaps, err := NewSnapshots(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 {
		t.Fatalf("snapshots len=%d", len(snaps))
	}
	if snaps[0].ID != "projects/p/snapshots/snap-1" || snaps[0].Metadata["topic"] != "events" || snaps[0].Metadata["expires"] != "2026-12-05 00:00 UTC" {
		t.Errorf("snap[0]=%+v", snaps[0])
	}
}

func TestTopicSubscriptionsFacet(t *testing.T) {
	t.Parallel()
	parent := model.Resource{
		ID:      "projects/p/topics/events",
		Name:    "events",
		Service: model.ServicePubSub,
		ScopeID: "projects/p",
	}
	f := &fakeAPI{
		topicSubs: map[string][]string{
			"events": {
				"projects/p/subscriptions/local-sub",
				"projects/other-proj/subscriptions/cross-sub",
			},
		},
		subs: []Subscription{
			{Name: "local-sub", Topic: "projects/p/topics/events", State: "ACTIVE", Delivery: "pull"},
		},
	}
	items, trunc, err := NewTopics(f).ListRelated(context.Background(), parent, model.FacetSubscriptions)
	if err != nil || trunc {
		t.Fatalf("err=%v trunc=%v", err, trunc)
	}
	if len(items) != 2 {
		t.Fatalf("len=%d, want 2", len(items))
	}
	if items[0].Name != "local-sub" || items[0].Metadata["delivery"] != "pull" || items[0].ParentID != parent.ID || items[0].FacetID != model.FacetSubscriptions {
		t.Errorf("local item=%+v", items[0])
	}
	if items[1].Name != "cross-sub" || items[1].Metadata["project"] != "other-proj" || items[1].ParentID != parent.ID || items[1].ScopeID != parent.ScopeID {
		t.Errorf("cross item=%+v", items[1])
	}

	// Graceful fallback if ListSubscriptions fails (e.g. caller lacks pubsub.subscriptions.list).
	f.subsErr = errors.New("denied")
	items, _, err = NewTopics(f).ListRelated(context.Background(), parent, model.FacetSubscriptions)
	if err != nil || len(items) != 2 {
		t.Fatalf("fallback err=%v len=%d", err, len(items))
	}
}

func TestPermissionsFacets(t *testing.T) {
	t.Parallel()
	b := []Binding{{Role: "roles/pubsub.viewer", Members: []string{"user:alice@example.com"}, Condition: "Work hours"}}
	f := &fakeAPI{
		topicIAM:    map[string][]Binding{"t": b},
		subIAM:      map[string][]Binding{"s": b},
		schemaIAM:   map[string][]Binding{"sc": b},
		snapshotIAM: map[string][]Binding{"sn": b},
	}
	cases := []struct {
		name   string
		lister model.RelatedLister
		parent model.Resource
	}{
		{"topic", NewTopics(f), model.Resource{ID: "projects/p/topics/t", Name: "t", Service: model.ServicePubSub, ScopeID: "projects/p"}},
		{"subscription", NewSubscriptions(f), model.Resource{ID: "projects/p/subscriptions/s", Name: "s", Service: model.ServicePubSubSubscription, ScopeID: "projects/p"}},
		{"schema", NewSchemas(f), model.Resource{ID: "projects/p/schemas/sc", Name: "sc", Service: model.ServicePubSubSchema, ScopeID: "projects/p"}},
		{"snapshot", NewSnapshots(f), model.Resource{ID: "projects/p/snapshots/sn", Name: "sn", Service: model.ServicePubSubSnapshot, ScopeID: "projects/p"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items, trunc, err := tc.lister.ListRelated(context.Background(), tc.parent, model.FacetPermissions)
			if err != nil || trunc {
				t.Fatalf("err=%v trunc=%v", err, trunc)
			}
			if len(items) != 1 || items[0].Service != model.ServiceIAMBinding || items[0].ParentID != tc.parent.ID || items[0].FacetID != model.FacetPermissions {
				t.Fatalf("items=%+v", items)
			}
			// Wrong service or undeclared facet returns nil, false, nil.
			wrongParent := tc.parent
			wrongParent.Service = model.ServiceCloudStorage
			if got, _, err := tc.lister.ListRelated(context.Background(), wrongParent, model.FacetPermissions); err != nil || got != nil {
				t.Errorf("wrong parent: %v, %v", got, err)
			}
			if got, _, err := tc.lister.ListRelated(context.Background(), tc.parent, model.FacetObjects); err != nil || got != nil {
				t.Errorf("wrong facet: %v, %v", got, err)
			}
		})
	}
}

func TestErrorPropagation(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	f := &fakeAPI{err: sentinel}

	for _, p := range []model.ResourceProvider{NewTopics(f), NewSubscriptions(f), NewSchemas(f), NewSnapshots(f)} {
		if _, err := p.List(context.Background(), "projects/p"); !errors.Is(err, sentinel) {
			t.Errorf("%s List err=%v, want %v", p.Service(), err, sentinel)
		}
	}
	related := []struct {
		lister model.RelatedLister
		parent model.Resource
		facet  string
	}{
		{NewTopics(f), model.Resource{ID: "projects/p/topics/t", Service: model.ServicePubSub, ScopeID: "projects/p"}, model.FacetSubscriptions},
		{NewTopics(f), model.Resource{ID: "projects/p/topics/t", Service: model.ServicePubSub, ScopeID: "projects/p"}, model.FacetPermissions},
		{NewSubscriptions(f), model.Resource{ID: "projects/p/subscriptions/s", Service: model.ServicePubSubSubscription, ScopeID: "projects/p"}, model.FacetPermissions},
		{NewSchemas(f), model.Resource{ID: "projects/p/schemas/sc", Service: model.ServicePubSubSchema, ScopeID: "projects/p"}, model.FacetPermissions},
		{NewSnapshots(f), model.Resource{ID: "projects/p/snapshots/sn", Service: model.ServicePubSubSnapshot, ScopeID: "projects/p"}, model.FacetPermissions},
	}
	for _, tc := range related {
		if _, _, err := tc.lister.ListRelated(context.Background(), tc.parent, tc.facet); !errors.Is(err, sentinel) {
			t.Errorf("%s/%s ListRelated err=%v, want %v", tc.parent.Service, tc.facet, err, sentinel)
		}
	}
}
