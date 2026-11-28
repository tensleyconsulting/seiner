package cloudfunctions

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tensleyconsulting/seiner/internal/model"
)

type fakeAPI struct {
	functions []Function
	iam       map[string][]Binding
	err       error
}

func (f *fakeAPI) ListFunctions(_ context.Context, _ string) ([]Function, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.functions, nil
}

func (f *fakeAPI) GetIAMPolicy(_ context.Context, _, _, fn string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.iam[fn], nil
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
	if got := p.ListPermissions("projects/p"); !slices.Equal(got, []string{"cloudfunctions.functions.list"}) {
		t.Errorf("ListPermissions(projects/p) = %v", got)
	}
}

func TestFunctionMapping(t *testing.T) {
	t.Parallel()
	created := time.Date(2025, 5, 1, 9, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		functions: []Function{{
			Name:           "hello",
			Location:       "us-central1",
			Description:    "HTTP hello",
			Environment:    "GEN_2",
			State:          "ACTIVE",
			Runtime:        "go122",
			EntryPoint:     "HelloHTTP",
			Trigger:        "HTTP",
			URL:            "https://us-central1-p.cloudfunctions.net/hello",
			Service:        "hello",
			Memory:         "256M",
			CPU:            "1",
			TimeoutSeconds: 60,
			MinInstances:   0,
			MaxInstances:   10,
			Concurrency:    80,
			Ingress:        "ALLOW_ALL",
			VPCConnector:   "vpc-conn",
			ServiceAccount: "sa@p.iam.gserviceaccount.com",
			KMSKey:         "projects/p/locations/us/keyRings/r/cryptoKeys/k",
			Created:        created,
			Labels:         map[string]string{"env": "prod"},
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
	if r.ID != "projects/p/locations/us-central1/functions/hello" || r.Service != model.ServiceCloudFunctions || r.ScopeID != "projects/p" || r.Location != "us-central1" {
		t.Fatalf("header=%+v", r)
	}
	if r.Status != model.StatusHealthy || r.State != "ACTIVE" || !r.Created.Equal(created) {
		t.Errorf("status=%v state=%q created=%v", r.Status, r.State, r.Created)
	}
	if r.Metadata["ingress"] != "all" || r.Metadata["scaling"] != "0–10" || r.Metadata["timeout"] != "60s" {
		t.Errorf("metadata=%+v", r.Metadata)
	}
	if len(r.Facets) != 1 || r.Facets[0].ID != model.FacetPermissions || !r.Facets[0].Optional {
		t.Errorf("facets=%+v", r.Facets)
	}
}

func TestStatusMapping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		state string
		want  model.ResourceStatus
	}{
		{"ACTIVE", model.StatusHealthy},
		{"DEPLOY_IN_PROGRESS", model.StatusWarning},
		{"DELETE_IN_PROGRESS", model.StatusWarning},
		{"OFFLINE", model.StatusWarning},
		{"DETACHED", model.StatusWarning},
		{"FAILED", model.StatusError},
		{"STATE_UNSPECIFIED", model.StatusUnknown},
		{"", model.StatusUnknown},
	} {
		if got := functionStatus(tc.state); got != tc.want {
			t.Errorf("functionStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
}

func TestPermissionsFacet(t *testing.T) {
	t.Parallel()
	parent := model.Resource{
		ID:       "projects/p/locations/us-central1/functions/hello",
		Name:     "hello",
		Service:  model.ServiceCloudFunctions,
		ScopeID:  "projects/p",
		Location: "us-central1",
	}
	f := &fakeAPI{
		iam: map[string][]Binding{
			"hello": {{Role: "roles/cloudfunctions.invoker", Members: []string{"allUsers"}, Condition: "Always"}},
		},
	}
	p := New(f)
	items, trunc, err := p.ListRelated(context.Background(), parent, model.FacetPermissions)
	if err != nil || trunc || len(items) != 1 || items[0].Service != model.ServiceIAMBinding || items[0].ParentID != parent.ID {
		t.Fatalf("items=%+v trunc=%v err=%v", items, trunc, err)
	}
	wrong := parent
	wrong.Service = model.ServiceCloudStorage
	if got, _, err := p.ListRelated(context.Background(), wrong, model.FacetPermissions); err != nil || got != nil {
		t.Errorf("wrong parent: %v, %v", got, err)
	}
	if got, _, err := p.ListRelated(context.Background(), parent, model.FacetObjects); err != nil || got != nil {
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
	parent := model.Resource{ID: "projects/p/locations/us-central1/functions/hello", Service: model.ServiceCloudFunctions, ScopeID: "projects/p"}
	if _, _, err := p.ListRelated(context.Background(), parent, model.FacetPermissions); !errors.Is(err, sentinel) {
		t.Errorf("ListRelated err=%v", err)
	}
}
