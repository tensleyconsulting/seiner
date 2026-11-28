package cloudrun

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/api/option"
	run "google.golang.org/api/run/v2"

	"github.com/tensleyconsulting/seiner/internal/gcp/lazy"
	"github.com/tensleyconsulting/seiner/internal/gcp/regions"
	"github.com/tensleyconsulting/seiner/internal/model"
)

type liveAPI struct{ svc *run.Service }

// NewLazy defers client construction to the first call, so a slow or failing
// constructor cannot block startup; the failure surfaces as this service's
// ProviderError instead. locs is the shared region lister for jobs.list; if
// nil, a new Compute-backed lister is created.
func NewLazy(locs regions.Lister, opts ...option.ClientOption) API {
	l := lazy.New(func(ctx context.Context) (*run.Service, error) {
		return run.NewService(ctx, opts...)
	})
	if locs == nil {
		locs = regions.NewLive(opts...)
	}
	return lazyAPI{l: l, locs: locs}
}

type lazyAPI struct {
	l    *lazy.Value[*run.Service]
	locs regions.Lister
}

func (a lazyAPI) Locations(ctx context.Context, project string) ([]string, error) {
	return a.locs.Regions(ctx, project)
}

func (a lazyAPI) ListServices(ctx context.Context, project string) ([]Service, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListServices(ctx, project)
}

func (a lazyAPI) ListRevisions(ctx context.Context, project, location, service string, limit int) ([]Revision, bool, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, false, err
	}
	return liveAPI{svc: svc}.ListRevisions(ctx, project, location, service, limit)
}

func (a lazyAPI) ListJobs(ctx context.Context, project, location string) ([]Job, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListJobs(ctx, project, location)
}

func (a lazyAPI) ListExecutions(ctx context.Context, project, location, job string, limit int) ([]Execution, bool, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, false, err
	}
	return liveAPI{svc: svc}.ListExecutions(ctx, project, location, job, limit)
}

func (a lazyAPI) GetServiceIAMPolicy(ctx context.Context, project, location, service string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetServiceIAMPolicy(ctx, project, location, service)
}

func (a lazyAPI) GetJobIAMPolicy(ctx context.Context, project, location, job string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetJobIAMPolicy(ctx, project, location, job)
}

var (
	_ API = lazyAPI{}
)

// errStop ends paging once the child list limit is reached.
var errStop = errors.New("stop")

func (a liveAPI) ListServices(ctx context.Context, project string) ([]Service, error) {
	var out []Service
	parent := "projects/" + project + "/locations/-"
	err := a.svc.Projects.Locations.Services.List(parent).Pages(ctx, func(resp *run.GoogleCloudRunV2ListServicesResponse) error {
		if len(resp.Unreachable) > 0 {
			slog.Debug("cloudrun: unreachable locations listing services", "project", project, "unreachable", resp.Unreachable)
		}
		for _, s := range resp.Services {
			out = append(out, fromService(s))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListRevisions(ctx context.Context, project, location, service string, limit int) ([]Revision, bool, error) {
	var out []Revision
	truncated := false
	parent := "projects/" + project + "/locations/" + location + "/services/" + service
	call := a.svc.Projects.Locations.Services.Revisions.List(parent).PageSize(int64(min(limit, 100)))
	err := call.Pages(ctx, func(resp *run.GoogleCloudRunV2ListRevisionsResponse) error {
		for _, rev := range resp.Revisions {
			if len(out) == limit {
				truncated = true
				return errStop
			}
			out = append(out, fromRevision(rev))
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStop) {
		return nil, false, err
	}
	return out, truncated, nil
}

func (a liveAPI) ListJobs(ctx context.Context, project, location string) ([]Job, error) {
	var out []Job
	parent := "projects/" + project + "/locations/" + location
	err := a.svc.Projects.Locations.Jobs.List(parent).Pages(ctx, func(resp *run.GoogleCloudRunV2ListJobsResponse) error {
		for _, j := range resp.Jobs {
			out = append(out, fromJob(j))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListExecutions(ctx context.Context, project, location, job string, limit int) ([]Execution, bool, error) {
	var out []Execution
	truncated := false
	parent := "projects/" + project + "/locations/" + location + "/jobs/" + job
	call := a.svc.Projects.Locations.Jobs.Executions.List(parent).PageSize(int64(min(limit, 100)))
	err := call.Pages(ctx, func(resp *run.GoogleCloudRunV2ListExecutionsResponse) error {
		for _, e := range resp.Executions {
			if len(out) == limit {
				truncated = true
				return errStop
			}
			out = append(out, fromExecution(e))
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStop) {
		return nil, false, err
	}
	return out, truncated, nil
}

func (a liveAPI) GetServiceIAMPolicy(ctx context.Context, project, location, service string) ([]Binding, error) {
	name := "projects/" + project + "/locations/" + location + "/services/" + service
	policy, err := a.svc.Projects.Locations.Services.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func (a liveAPI) GetJobIAMPolicy(ctx context.Context, project, location, job string) ([]Binding, error) {
	name := "projects/" + project + "/locations/" + location + "/jobs/" + job
	policy, err := a.svc.Projects.Locations.Jobs.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func fromPolicy(policy *run.GoogleIamV1Policy) []Binding {
	if policy == nil {
		return nil
	}
	out := make([]Binding, 0, len(policy.Bindings))
	for _, b := range policy.Bindings {
		out = append(out, Binding{
			Role:      b.Role,
			Members:   append([]string(nil), b.Members...),
			Condition: conditionTitle(b.Condition),
		})
	}
	return out
}

func conditionTitle(e *run.GoogleTypeExpr) string {
	if e == nil {
		return ""
	}
	if e.Title != "" {
		return e.Title
	}
	return e.Expression
}

func fromService(s *run.GoogleCloudRunV2Service) Service {
	loc, name := locAndName(s.Name)
	out := Service{
		Name:                name,
		Location:            loc,
		Description:         s.Description,
		URI:                 s.Uri,
		Ingress:             s.Ingress,
		LatestReadyRevision: lastSeg(s.LatestReadyRevision),
		Traffic:             formatTraffic(s.TrafficStatuses),
		IAPEnabled:          s.IapEnabled,
		InvokerIAMDisabled:  s.InvokerIamDisabled,
		State:               conditionState(s.TerminalCondition, s.Reconciling, false),
		Created:             parseTime(s.CreateTime),
		Labels:              s.Labels,
	}
	if sc := s.Scaling; sc != nil {
		out.MinInstances = sc.MinInstanceCount
		out.MaxInstances = sc.MaxInstanceCount
	}
	if tpl := s.Template; tpl != nil {
		out.Image, out.CPU, out.Memory = containerSummary(tpl.Containers)
		out.Concurrency = tpl.MaxInstanceRequestConcurrency
		out.Timeout = tpl.Timeout
		out.ServiceAccount = tpl.ServiceAccount
		out.ExecutionEnvironment = tpl.ExecutionEnvironment
		if tpl.Scaling != nil {
			if out.MinInstances == 0 {
				out.MinInstances = tpl.Scaling.MinInstanceCount
			}
			if out.MaxInstances == 0 {
				out.MaxInstances = tpl.Scaling.MaxInstanceCount
			}
		}
		out.VPCAccess = formatVPCAccess(tpl.VpcAccess)
	}
	return out
}

func fromRevision(rev *run.GoogleCloudRunV2Revision) Revision {
	loc, name := locAndName(rev.Name)
	image, cpu, mem := containerSummary(rev.Containers)
	var term *run.GoogleCloudRunV2Condition
	for _, c := range rev.Conditions {
		if c.Type == "Ready" {
			term = c
			break
		}
	}
	out := Revision{
		Name:                 name,
		Location:             loc,
		Image:                image,
		CPU:                  cpu,
		Memory:               mem,
		Concurrency:          rev.MaxInstanceRequestConcurrency,
		Timeout:              rev.Timeout,
		ServiceAccount:       rev.ServiceAccount,
		ExecutionEnvironment: rev.ExecutionEnvironment,
		State:                conditionState(term, rev.Reconciling, false),
		Created:              parseTime(rev.CreateTime),
		Labels:               rev.Labels,
	}
	if rev.Scaling != nil {
		out.MinInstances = rev.Scaling.MinInstanceCount
		out.MaxInstances = rev.Scaling.MaxInstanceCount
	}
	return out
}

func fromJob(j *run.GoogleCloudRunV2Job) Job {
	loc, name := locAndName(j.Name)
	out := Job{
		Name:           name,
		Location:       loc,
		ExecutionCount: j.ExecutionCount,
		State:          conditionState(j.TerminalCondition, j.Reconciling, false),
		Created:        parseTime(j.CreateTime),
		Labels:         j.Labels,
	}
	if latest := j.LatestCreatedExecution; latest != nil {
		out.LatestExecution = lastSeg(latest.Name)
		out.LatestExecutionStatus = latest.CompletionStatus
	}
	if tpl := j.Template; tpl != nil {
		out.TaskCount = tpl.TaskCount
		out.Parallelism = tpl.Parallelism
		if tt := tpl.Template; tt != nil {
			out.Image, out.CPU, out.Memory = containerSummary(tt.Containers)
			out.MaxRetries = tt.MaxRetries
			out.Timeout = tt.Timeout
			out.ServiceAccount = tt.ServiceAccount
		}
	}
	return out
}

func fromExecution(e *run.GoogleCloudRunV2Execution) Execution {
	loc, name := locAndName(e.Name)
	var term *run.GoogleCloudRunV2Condition
	for _, c := range e.Conditions {
		if c.Type == "Completed" {
			term = c
			break
		}
	}
	state := conditionState(term, e.Reconciling, true)
	if state == "" && e.RunningCount > 0 {
		state = "RUNNING"
	}
	return Execution{
		Name:           name,
		Location:       loc,
		TaskCount:      e.TaskCount,
		Parallelism:    e.Parallelism,
		SucceededCount: e.SucceededCount,
		FailedCount:    e.FailedCount,
		RunningCount:   e.RunningCount,
		CancelledCount: e.CancelledCount,
		RetriedCount:   e.RetriedCount,
		State:          state,
		Created:        parseTime(e.CreateTime),
		Started:        parseTime(e.StartTime),
		Completed:      parseTime(e.CompletionTime),
		Labels:         e.Labels,
	}
}

func conditionState(c *run.GoogleCloudRunV2Condition, reconciling, isExecution bool) string {
	if reconciling {
		if isExecution {
			return "RUNNING"
		}
		return "RECONCILING"
	}
	if c == nil {
		return ""
	}
	switch c.State {
	case "CONDITION_SUCCEEDED":
		if isExecution {
			return "SUCCEEDED"
		}
		return "READY"
	case "CONDITION_FAILED":
		if isExecution && c.ExecutionReason == "CANCELLED" {
			return "CANCELLED"
		}
		return "FAILED"
	case "CONDITION_RECONCILING":
		if isExecution {
			return "RUNNING"
		}
		return "RECONCILING"
	case "CONDITION_PENDING":
		return "PENDING"
	default:
		return ""
	}
}

func containerSummary(containers []*run.GoogleCloudRunV2Container) (image, cpu, memory string) {
	if len(containers) == 0 {
		return "", "", ""
	}
	c := containers[0]
	image = c.Image
	if c.Resources != nil {
		cpu = c.Resources.Limits["cpu"]
		memory = c.Resources.Limits["memory"]
	}
	return image, cpu, memory
}

func formatTraffic(targets []*run.GoogleCloudRunV2TrafficTargetStatus) string {
	if len(targets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(targets))
	for _, t := range targets {
		if t.Percent == 0 {
			continue
		}
		target := lastSeg(t.Revision)
		if t.Type == "TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST" {
			target = "latest"
		}
		parts = append(parts, fmt.Sprintf("%d%% %s", t.Percent, target))
	}
	return strings.Join(parts, ", ")
}

func formatVPCAccess(v *run.GoogleCloudRunV2VpcAccess) string {
	if v == nil {
		return ""
	}
	if v.Connector != "" {
		return lastSeg(v.Connector)
	}
	if len(v.NetworkInterfaces) > 0 {
		ni := v.NetworkInterfaces[0]
		if ni.Subnetwork != "" {
			return lastSeg(ni.Subnetwork)
		}
		if ni.Network != "" {
			return lastSeg(ni.Network)
		}
	}
	return ""
}

func locAndName(full string) (loc, name string) {
	if n, ok := model.ParseName(full); ok {
		if len(n.Rest) >= 2 {
			return n.Location, n.Rest[len(n.Rest)-1]
		}
		return n.Location, n.Name
	}
	return "", lastSeg(full)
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
