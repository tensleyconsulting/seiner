package cloudrun

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"strings"

	"github.com/tensleyconsulting/seiner/internal/gcp/display"
	"github.com/tensleyconsulting/seiner/internal/gcp/fanout"
	"github.com/tensleyconsulting/seiner/internal/model"
)

const (
	maxRevisions        = 50
	maxExecutions       = 50
	locationConcurrency = 24
)

// Services implements model.ResourceProvider and model.RelatedLister for Cloud Run services.
type Services struct{ api API }

// NewServices builds a Cloud Run services provider.
func NewServices(api API) Services { return Services{api: api} }

func (p Services) Service() model.ServiceType { return model.ServiceCloudRun }

func (p Services) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "run.services.list")
}

func (p Services) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("cloudrun: no API")
	}
	svcs, err := p.api.ListServices(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(svcs))
	for _, s := range svcs {
		out = append(out, serviceResource(project, s))
	}
	return out, nil
}

// ListRelated lists a service's revisions or IAM bindings.
func (p Services) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServiceCloudRun || (facetID != model.FacetRevisions && facetID != model.FacetPermissions) {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Location == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("cloudrun: no API")
	}
	if facetID == model.FacetPermissions {
		bindings, err := p.api.GetServiceIAMPolicy(ctx, n.Project, n.Location, n.Name)
		if err != nil {
			return nil, false, err
		}
		return bindingResources(parent, bindings), false, nil
	}
	revs, truncated, err := p.api.ListRevisions(ctx, n.Project, n.Location, n.Name, maxRevisions)
	if err != nil {
		return nil, false, err
	}
	out := make([]model.Resource, 0, len(revs))
	for _, rev := range revs {
		out = append(out, revisionResource(parent, rev))
	}
	return out, truncated, nil
}

// Jobs implements model.ResourceProvider and model.RelatedLister for Cloud Run jobs.
type Jobs struct{ api API }

// NewJobs builds a Cloud Run jobs provider.
func NewJobs(api API) Jobs { return Jobs{api: api} }

func (p Jobs) Service() model.ServiceType { return model.ServiceCloudRunJob }

func (p Jobs) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "run.jobs.list")
}

// List lists Cloud Run jobs across the project's regions. Cloud Run v2 does
// not accept the "-" wildcard for jobs.list, so Jobs fans out per region and
// ignores partial regional failures.
func (p Jobs) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("cloudrun: no API")
	}
	locs, err := p.api.Locations(ctx, project)
	if err != nil {
		return nil, err
	}
	items, locErrs := fanout.Regions(ctx, locs, locationConcurrency, func(ctx context.Context, loc string) ([]model.Resource, error) {
		jobs, err := p.api.ListJobs(ctx, project, loc)
		if err != nil {
			return nil, err
		}
		out := make([]model.Resource, 0, len(jobs))
		for _, j := range jobs {
			out = append(out, jobResource(project, j))
		}
		return out, nil
	})
	if len(locErrs) > 0 {
		if len(locErrs) == len(locs) {
			return nil, fmt.Errorf("cloudrun: every location failed: %w", locErrs[0])
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		slog.Debug("cloudrun: some locations failed listing jobs", "project", project, "failed", len(locErrs), "locations", len(locs), "err", locErrs[0])
	}
	return items, nil
}

// ListRelated lists a job's executions or IAM bindings.
func (p Jobs) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServiceCloudRunJob || (facetID != model.FacetExecutions && facetID != model.FacetPermissions) {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Location == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("cloudrun: no API")
	}
	if facetID == model.FacetPermissions {
		bindings, err := p.api.GetJobIAMPolicy(ctx, n.Project, n.Location, n.Name)
		if err != nil {
			return nil, false, err
		}
		return bindingResources(parent, bindings), false, nil
	}
	execs, truncated, err := p.api.ListExecutions(ctx, n.Project, n.Location, n.Name, maxExecutions)
	if err != nil {
		return nil, false, err
	}
	out := make([]model.Resource, 0, len(execs))
	for _, e := range execs {
		out = append(out, executionResource(parent, n.Name, e))
	}
	return out, truncated, nil
}

func serviceResource(project string, s Service) model.Resource {
	md := map[string]string{}
	if s.URI != "" {
		md["url"] = s.URI
	}
	if ing := formatIngress(s.Ingress); ing != "" {
		md["ingress"] = ing
	}
	if s.LatestReadyRevision != "" {
		md["revision"] = s.LatestReadyRevision
	}
	if s.Traffic != "" {
		md["traffic"] = s.Traffic
	}
	if s.Image != "" {
		md["image"] = s.Image
	}
	if s.CPU != "" {
		md["cpu"] = s.CPU
	}
	if s.Memory != "" {
		md["memory"] = s.Memory
	}
	if sc := formatScaling(s.MinInstances, s.MaxInstances); sc != "" {
		md["scaling"] = sc
	}
	if s.Concurrency > 0 {
		md["concurrency"] = strconv.FormatInt(s.Concurrency, 10)
	}
	if s.Timeout != "" {
		md["timeout"] = s.Timeout
	}
	if s.ServiceAccount != "" {
		md["serviceAccount"] = s.ServiceAccount
	}
	if s.VPCAccess != "" {
		md["vpcAccess"] = s.VPCAccess
	}
	if env := formatExecEnv(s.ExecutionEnvironment); env != "" {
		md["executionEnv"] = env
	}
	if s.IAPEnabled {
		md["iap"] = "on"
	}
	if s.InvokerIAMDisabled {
		md["invokerIAM"] = "disabled"
	}
	return model.Resource{
		ID:          "projects/" + project + "/locations/" + s.Location + "/services/" + s.Name,
		Name:        s.Name,
		Service:     model.ServiceCloudRun,
		ScopeID:     "projects/" + project,
		Location:    s.Location,
		Status:      runStatus(s.State),
		State:       s.State,
		Description: s.Description,
		Created:     s.Created,
		Labels:      maps.Clone(s.Labels),
		Metadata:    md,
		Fields:      model.FieldsOf(md, "url", "ingress", "revision", "traffic", "image", "cpu", "memory", "scaling", "concurrency", "timeout", "serviceAccount", "vpcAccess", "executionEnv", "iap", "invokerIAM"),
		Facets: []model.Facet{
			{ID: model.FacetRevisions, Label: "Revisions"},
			{ID: model.FacetPermissions, Label: "Permissions", Optional: true},
		},
	}
}

func revisionResource(parent model.Resource, rev Revision) model.Resource {
	md := map[string]string{}
	if rev.Image != "" {
		md["image"] = rev.Image
	}
	if rev.CPU != "" {
		md["cpu"] = rev.CPU
	}
	if rev.Memory != "" {
		md["memory"] = rev.Memory
	}
	if sc := formatScaling(rev.MinInstances, rev.MaxInstances); sc != "" {
		md["scaling"] = sc
	}
	if rev.Concurrency > 0 {
		md["concurrency"] = strconv.FormatInt(rev.Concurrency, 10)
	}
	if rev.Timeout != "" {
		md["timeout"] = rev.Timeout
	}
	if rev.ServiceAccount != "" {
		md["serviceAccount"] = rev.ServiceAccount
	}
	if env := formatExecEnv(rev.ExecutionEnvironment); env != "" {
		md["executionEnv"] = env
	}
	loc := rev.Location
	if loc == "" {
		loc = parent.Location
	}
	return model.Resource{
		ID:       parent.ScopeID + "/locations/" + loc + "/revisions/" + rev.Name,
		Name:     rev.Name,
		Service:  model.ServiceCloudRunRevision,
		ScopeID:  parent.ScopeID,
		ParentID: parent.ID,
		FacetID:  model.FacetRevisions,
		Location: loc,
		Status:   runStatus(rev.State),
		State:    rev.State,
		Created:  rev.Created,
		Labels:   maps.Clone(rev.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "image", "cpu", "memory", "scaling", "concurrency", "timeout", "serviceAccount", "executionEnv"),
	}
}

func jobResource(project string, j Job) model.Resource {
	md := map[string]string{}
	if j.Image != "" {
		md["image"] = j.Image
	}
	if j.CPU != "" {
		md["cpu"] = j.CPU
	}
	if j.Memory != "" {
		md["memory"] = j.Memory
	}
	if j.TaskCount > 0 {
		t := strconv.FormatInt(j.TaskCount, 10)
		if j.Parallelism > 0 {
			t += fmt.Sprintf(" (parallelism %d)", j.Parallelism)
		}
		md["tasks"] = t
	}
	if j.MaxRetries > 0 {
		md["maxRetries"] = strconv.FormatInt(j.MaxRetries, 10)
	}
	if j.Timeout != "" {
		md["timeout"] = j.Timeout
	}
	if j.ExecutionCount > 0 {
		md["executions"] = strconv.FormatInt(j.ExecutionCount, 10)
	}
	if j.LatestExecution != "" {
		v := j.LatestExecution
		if j.LatestExecutionStatus != "" && j.LatestExecutionStatus != "COMPLETION_STATUS_UNSPECIFIED" {
			v += " (" + j.LatestExecutionStatus + ")"
		}
		md["latestExecution"] = v
	}
	if j.ServiceAccount != "" {
		md["serviceAccount"] = j.ServiceAccount
	}
	return model.Resource{
		ID:       "projects/" + project + "/locations/" + j.Location + "/jobs/" + j.Name,
		Name:     j.Name,
		Service:  model.ServiceCloudRunJob,
		ScopeID:  "projects/" + project,
		Location: j.Location,
		Status:   runStatus(j.State),
		State:    j.State,
		Created:  j.Created,
		Labels:   maps.Clone(j.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "image", "cpu", "memory", "tasks", "maxRetries", "timeout", "executions", "latestExecution", "serviceAccount"),
		Facets: []model.Facet{
			{ID: model.FacetExecutions, Label: "Executions"},
			{ID: model.FacetPermissions, Label: "Permissions", Optional: true},
		},
	}
}

func executionResource(parent model.Resource, jobName string, e Execution) model.Resource {
	md := map[string]string{}
	if e.TaskCount > 0 {
		parts := []string{fmt.Sprintf("%d/%d succeeded", e.SucceededCount, e.TaskCount)}
		if e.RunningCount > 0 {
			parts = append(parts, fmt.Sprintf("%d running", e.RunningCount))
		}
		if e.FailedCount > 0 {
			parts = append(parts, fmt.Sprintf("%d failed", e.FailedCount))
		}
		if e.CancelledCount > 0 {
			parts = append(parts, fmt.Sprintf("%d cancelled", e.CancelledCount))
		}
		md["tasks"] = strings.Join(parts, ", ")
	}
	if e.Parallelism > 0 {
		md["parallelism"] = strconv.FormatInt(e.Parallelism, 10)
	}
	if e.RetriedCount > 0 {
		md["retried"] = strconv.FormatInt(e.RetriedCount, 10)
	}
	if s := display.Stamp(e.Started); s != "" {
		md["started"] = s
	}
	if c := display.Stamp(e.Completed); c != "" {
		md["completed"] = c
	}
	loc := e.Location
	if loc == "" {
		loc = parent.Location
	}
	return model.Resource{
		ID:       parent.ScopeID + "/locations/" + loc + "/jobs/" + jobName + "/executions/" + e.Name,
		Name:     e.Name,
		Service:  model.ServiceCloudRunExecution,
		ScopeID:  parent.ScopeID,
		ParentID: parent.ID,
		FacetID:  model.FacetExecutions,
		Location: loc,
		Status:   executionStatus(e.State),
		State:    e.State,
		Created:  e.Created,
		Labels:   maps.Clone(e.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "tasks", "parallelism", "retried", "started", "completed"),
	}
}

func bindingResources(parent model.Resource, bindings []Binding) []model.Resource {
	out := make([]model.Resource, 0, len(bindings))
	for _, b := range bindings {
		r := model.BindingResource(parent.ID, parent.ScopeID, b.Role, b.Members, b.Condition)
		r.ParentID = parent.ID
		r.FacetID = model.FacetPermissions
		out = append(out, r)
	}
	return out
}

func runStatus(state string) model.ResourceStatus {
	switch state {
	case "READY":
		return model.StatusHealthy
	case "RECONCILING", "PENDING":
		return model.StatusWarning
	case "FAILED":
		return model.StatusError
	default:
		return model.StatusUnknown
	}
}

func executionStatus(state string) model.ResourceStatus {
	switch state {
	case "SUCCEEDED":
		return model.StatusHealthy
	case "RUNNING", "PENDING", "RECONCILING":
		return model.StatusWarning
	case "FAILED", "CANCELLED":
		return model.StatusError
	default:
		return model.StatusUnknown
	}
}

func formatIngress(v string) string {
	switch v {
	case "INGRESS_TRAFFIC_ALL":
		return "all"
	case "INGRESS_TRAFFIC_INTERNAL_ONLY":
		return "internal"
	case "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER":
		return "internal and Cloud Load Balancing"
	case "INGRESS_TRAFFIC_NONE":
		return "none"
	case "", "INGRESS_TRAFFIC_UNSPECIFIED":
		return ""
	default:
		return v
	}
}

func formatExecEnv(v string) string {
	switch v {
	case "EXECUTION_ENVIRONMENT_GEN1":
		return "gen1"
	case "EXECUTION_ENVIRONMENT_GEN2":
		return "gen2"
	case "", "EXECUTION_ENVIRONMENT_UNSPECIFIED":
		return ""
	default:
		return v
	}
}

func formatScaling(minI, maxI int64) string {
	if minI == 0 && maxI == 0 {
		return ""
	}
	if maxI > 0 {
		return fmt.Sprintf("%d–%d", minI, maxI)
	}
	return fmt.Sprintf("min %d", minI)
}

var (
	_ model.ResourceProvider   = Services{}
	_ model.PermissionDeclarer = Services{}
	_ model.RelatedLister      = Services{}

	_ model.ResourceProvider   = Jobs{}
	_ model.PermissionDeclarer = Jobs{}
	_ model.RelatedLister      = Jobs{}
)
