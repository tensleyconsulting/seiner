package cloudrun

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tensleyconsulting/seiner/internal/model"
)

type fakeAPI struct {
	locs       []string
	services   []Service
	revisions  map[string][]Revision
	revTrunc   bool
	jobs       map[string][]Job
	jobErrLoc  string
	executions map[string][]Execution
	execTrunc  bool
	svcIAM     map[string][]Binding
	jobIAM     map[string][]Binding
	err        error
}

func (f *fakeAPI) Locations(_ context.Context, _ string) ([]string, error) {
	if len(f.locs) > 0 {
		return f.locs, nil
	}
	return []string{"us-central1"}, nil
}

func (f *fakeAPI) ListServices(_ context.Context, _ string) ([]Service, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.services, nil
}

func (f *fakeAPI) ListRevisions(_ context.Context, _, _, service string, _ int) ([]Revision, bool, error) {
	if f.err != nil {
		return nil, false, f.err
	}
	return f.revisions[service], f.revTrunc, nil
}

func (f *fakeAPI) ListJobs(_ context.Context, _, location string) ([]Job, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.jobErrLoc != "" && location == f.jobErrLoc {
		return nil, errors.New("region unavailable")
	}
	return f.jobs[location], nil
}

func (f *fakeAPI) ListExecutions(_ context.Context, _, _, job string, _ int) ([]Execution, bool, error) {
	if f.err != nil {
		return nil, false, f.err
	}
	return f.executions[job], f.execTrunc, nil
}

func (f *fakeAPI) GetServiceIAMPolicy(_ context.Context, _, _, service string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.svcIAM[service], nil
}

func (f *fakeAPI) GetJobIAMPolicy(_ context.Context, _, _, job string) ([]Binding, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.jobIAM[job], nil
}

func TestScopeHandling(t *testing.T) {
	t.Parallel()
	providers := []struct {
		name string
		make func(API) model.ResourceProvider
		perm string
	}{
		{"services", func(a API) model.ResourceProvider { return NewServices(a) }, "run.services.list"},
		{"jobs", func(a API) model.ResourceProvider { return NewJobs(a) }, "run.jobs.list"},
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
				if perms := p.(model.PermissionDeclarer).ListPermissions(scope); len(perms) != 0 {
					t.Errorf("ListPermissions(%q) = %v, want nil", scope, perms)
				}
			}
			if got := p.(model.PermissionDeclarer).ListPermissions("projects/p"); !slices.Equal(got, []string{pr.perm}) {
				t.Errorf("ListPermissions(projects/p) = %v, want [%s]", got, pr.perm)
			}
		})
	}
}

func TestServicesMapping(t *testing.T) {
	t.Parallel()
	created := time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		services: []Service{{
			Name:                 "api",
			Location:             "us-central1",
			Description:          "Public API",
			URI:                  "https://api-xyz.a.run.app",
			Ingress:              "INGRESS_TRAFFIC_ALL",
			LatestReadyRevision:  "api-00002",
			Traffic:              "100% latest",
			Image:                "us-docker.pkg.dev/cloudrun/container/hello",
			CPU:                  "2",
			Memory:               "1Gi",
			MinInstances:         1,
			MaxInstances:         10,
			Concurrency:          80,
			Timeout:              "300s",
			ServiceAccount:       "sa@p.iam.gserviceaccount.com",
			VPCAccess:            "vpc-conn",
			ExecutionEnvironment: "EXECUTION_ENVIRONMENT_GEN2",
			IAPEnabled:           true,
			State:                "READY",
			Created:              created,
			Labels:               map[string]string{"env": "prod"},
		}},
	}
	got, err := NewServices(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d, want 1", len(got))
	}
	r := got[0]
	if r.ID != "projects/p/locations/us-central1/services/api" || r.Service != model.ServiceCloudRun || r.ScopeID != "projects/p" || r.Location != "us-central1" {
		t.Fatalf("unexpected header: %+v", r)
	}
	if r.Status != model.StatusHealthy || r.State != "READY" || !r.Created.Equal(created) {
		t.Errorf("status=%v state=%q created=%v", r.Status, r.State, r.Created)
	}
	if r.Metadata["ingress"] != "all" || r.Metadata["scaling"] != "1–10" || r.Metadata["executionEnv"] != "gen2" || r.Metadata["iap"] != "on" {
		t.Errorf("metadata=%+v", r.Metadata)
	}
	if len(r.Facets) != 2 || r.Facets[0].ID != model.FacetRevisions || r.Facets[1].ID != model.FacetPermissions || !r.Facets[1].Optional {
		t.Errorf("facets=%+v", r.Facets)
	}
}

func TestJobsMapping(t *testing.T) {
	t.Parallel()
	created := time.Date(2025, 2, 1, 8, 0, 0, 0, time.UTC)
	f := &fakeAPI{
		locs:      []string{"us-central1", "europe-west1"},
		jobErrLoc: "europe-west1",
		jobs: map[string][]Job{"us-central1": {{
			Name:                  "nightly",
			Location:              "us-central1",
			Image:                 "us-docker.pkg.dev/cloudrun/container/job",
			CPU:                   "1",
			Memory:                "512Mi",
			TaskCount:             4,
			Parallelism:           2,
			MaxRetries:            3,
			Timeout:               "600s",
			ServiceAccount:        "sa@p.iam.gserviceaccount.com",
			ExecutionCount:        12,
			LatestExecution:       "nightly-abc",
			LatestExecutionStatus: "EXECUTION_SUCCEEDED",
			State:                 "READY",
			Created:               created,
			Labels:                map[string]string{"team": "data"},
		}}},
	}
	got, err := NewJobs(f).List(context.Background(), "projects/p")
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if r.ID != "projects/p/locations/us-central1/jobs/nightly" || r.Service != model.ServiceCloudRunJob || r.Status != model.StatusHealthy {
		t.Fatalf("job=%+v", r)
	}
	if r.Metadata["tasks"] != "4 (parallelism 2)" || r.Metadata["latestExecution"] != "nightly-abc (EXECUTION_SUCCEEDED)" {
		t.Errorf("metadata=%+v", r.Metadata)
	}
	if len(r.Facets) != 2 || r.Facets[0].ID != model.FacetExecutions || r.Facets[1].ID != model.FacetPermissions || !r.Facets[1].Optional {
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
		{"RECONCILING", model.StatusWarning},
		{"PENDING", model.StatusWarning},
		{"FAILED", model.StatusError},
		{"", model.StatusUnknown},
		{"OTHER", model.StatusUnknown},
	} {
		if got := runStatus(tc.state); got != tc.want {
			t.Errorf("runStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
	for _, tc := range []struct {
		state string
		want  model.ResourceStatus
	}{
		{"SUCCEEDED", model.StatusHealthy},
		{"RUNNING", model.StatusWarning},
		{"PENDING", model.StatusWarning},
		{"FAILED", model.StatusError},
		{"CANCELLED", model.StatusError},
		{"", model.StatusUnknown},
	} {
		if got := executionStatus(tc.state); got != tc.want {
			t.Errorf("executionStatus(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}
}

func TestFacetsAndTruncation(t *testing.T) {
	t.Parallel()
	svcParent := model.Resource{
		ID:       "projects/p/locations/us-central1/services/api",
		Name:     "api",
		Service:  model.ServiceCloudRun,
		ScopeID:  "projects/p",
		Location: "us-central1",
	}
	jobParent := model.Resource{
		ID:       "projects/p/locations/us-central1/jobs/nightly",
		Name:     "nightly",
		Service:  model.ServiceCloudRunJob,
		ScopeID:  "projects/p",
		Location: "us-central1",
	}
	b := []Binding{{Role: "roles/run.invoker", Members: []string{"allUsers"}}}
	f := &fakeAPI{
		revisions: map[string][]Revision{"api": {{Name: "api-00001", Location: "us-central1", Image: "img:v1", State: "READY"}}},
		revTrunc:  true,
		executions: map[string][]Execution{"nightly": {{
			Name: "nightly-001", Location: "us-central1", TaskCount: 4, SucceededCount: 3, FailedCount: 1, State: "FAILED",
		}}},
		execTrunc: true,
		svcIAM:    map[string][]Binding{"api": b},
		jobIAM:    map[string][]Binding{"nightly": b},
	}

	revs, trunc, err := NewServices(f).ListRelated(context.Background(), svcParent, model.FacetRevisions)
	if err != nil || !trunc || len(revs) != 1 || revs[0].ParentID != svcParent.ID || revs[0].FacetID != model.FacetRevisions {
		t.Fatalf("revs=%+v trunc=%v err=%v", revs, trunc, err)
	}
	execs, trunc, err := NewJobs(f).ListRelated(context.Background(), jobParent, model.FacetExecutions)
	if err != nil || !trunc || len(execs) != 1 || execs[0].ParentID != jobParent.ID || execs[0].Status != model.StatusError || execs[0].Metadata["tasks"] != "3/4 succeeded, 1 failed" {
		t.Fatalf("execs=%+v trunc=%v err=%v", execs, trunc, err)
	}
	for _, tc := range []struct {
		lister model.RelatedLister
		parent model.Resource
	}{
		{NewServices(f), svcParent},
		{NewJobs(f), jobParent},
	} {
		perms, trunc, err := tc.lister.ListRelated(context.Background(), tc.parent, model.FacetPermissions)
		if err != nil || trunc || len(perms) != 1 || perms[0].Service != model.ServiceIAMBinding {
			t.Errorf("perms=%+v trunc=%v err=%v", perms, trunc, err)
		}
		if got, _, err := tc.lister.ListRelated(context.Background(), tc.parent, model.FacetObjects); err != nil || got != nil {
			t.Errorf("wrong facet: %v, %v", got, err)
		}
		wrong := tc.parent
		wrong.Service = model.ServiceCloudStorage
		if got, _, err := tc.lister.ListRelated(context.Background(), wrong, model.FacetPermissions); err != nil || got != nil {
			t.Errorf("wrong parent: %v, %v", got, err)
		}
	}
}

func TestErrorPropagation(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	f := &fakeAPI{err: sentinel}

	if _, err := NewServices(f).List(context.Background(), "projects/p"); !errors.Is(err, sentinel) {
		t.Errorf("services List err=%v", err)
	}
	if _, err := NewJobs(f).List(context.Background(), "projects/p"); !errors.Is(err, sentinel) {
		t.Errorf("jobs List err=%v", err)
	}
	svcParent := model.Resource{ID: "projects/p/locations/us-central1/services/api", Service: model.ServiceCloudRun, ScopeID: "projects/p"}
	jobParent := model.Resource{ID: "projects/p/locations/us-central1/jobs/nightly", Service: model.ServiceCloudRunJob, ScopeID: "projects/p"}
	for _, tc := range []struct {
		lister model.RelatedLister
		parent model.Resource
		facet  string
	}{
		{NewServices(f), svcParent, model.FacetRevisions},
		{NewServices(f), svcParent, model.FacetPermissions},
		{NewJobs(f), jobParent, model.FacetExecutions},
		{NewJobs(f), jobParent, model.FacetPermissions},
	} {
		if _, _, err := tc.lister.ListRelated(context.Background(), tc.parent, tc.facet); !errors.Is(err, sentinel) {
			t.Errorf("%s/%s err=%v", tc.parent.Service, tc.facet, err)
		}
	}
}
