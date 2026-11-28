package cloudfunctions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"

	"github.com/tensleyconsulting/seiner/internal/model"
)

// Provider implements model.ResourceProvider and model.RelatedLister for Cloud Functions.
type Provider struct{ api API }

// New builds a Cloud Functions provider.
func New(api API) Provider { return Provider{api: api} }

func (p Provider) Service() model.ServiceType { return model.ServiceCloudFunctions }

func (p Provider) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "cloudfunctions.functions.list")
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
		return nil, errors.New("cloudfunctions: no API")
	}
	fns, err := p.api.ListFunctions(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(fns))
	for _, fn := range fns {
		out = append(out, functionResource(project, fn))
	}
	return out, nil
}

// ListRelated lists a function's IAM bindings.
func (p Provider) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServiceCloudFunctions || facetID != model.FacetPermissions {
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
		return nil, false, errors.New("cloudfunctions: no API")
	}
	bindings, err := p.api.GetIAMPolicy(ctx, n.Project, n.Location, n.Name)
	if err != nil {
		return nil, false, err
	}
	out := make([]model.Resource, 0, len(bindings))
	for _, b := range bindings {
		r := model.BindingResource(parent.ID, parent.ScopeID, b.Role, b.Members, b.Condition)
		r.ParentID = parent.ID
		r.FacetID = model.FacetPermissions
		out = append(out, r)
	}
	return out, false, nil
}

func functionResource(project string, fn Function) model.Resource {
	md := map[string]string{}
	if fn.Environment != "" && fn.Environment != "ENVIRONMENT_UNSPECIFIED" {
		md["environment"] = fn.Environment
	}
	if fn.Runtime != "" {
		md["runtime"] = fn.Runtime
	}
	if fn.EntryPoint != "" {
		md["entryPoint"] = fn.EntryPoint
	}
	if fn.Trigger != "" {
		md["trigger"] = fn.Trigger
	}
	if fn.URL != "" {
		md["url"] = fn.URL
	}
	if fn.Service != "" {
		md["service"] = fn.Service
	}
	if fn.Memory != "" {
		md["memory"] = fn.Memory
	}
	if fn.CPU != "" {
		md["cpu"] = fn.CPU
	}
	if fn.TimeoutSeconds > 0 {
		md["timeout"] = fmt.Sprintf("%ds", fn.TimeoutSeconds)
	}
	if sc := formatScaling(fn.MinInstances, fn.MaxInstances); sc != "" {
		md["scaling"] = sc
	}
	if fn.Concurrency > 0 {
		md["concurrency"] = strconv.FormatInt(fn.Concurrency, 10)
	}
	if ing := formatIngress(fn.Ingress); ing != "" {
		md["ingress"] = ing
	}
	if fn.VPCConnector != "" {
		md["vpcConnector"] = fn.VPCConnector
	}
	if fn.ServiceAccount != "" {
		md["serviceAccount"] = fn.ServiceAccount
	}
	if fn.KMSKey != "" {
		md["kmsKey"] = fn.KMSKey
	}
	return model.Resource{
		ID:          "projects/" + project + "/locations/" + fn.Location + "/functions/" + fn.Name,
		Name:        fn.Name,
		Service:     model.ServiceCloudFunctions,
		ScopeID:     "projects/" + project,
		Location:    fn.Location,
		Status:      functionStatus(fn.State),
		State:       cleanState(fn.State),
		Description: fn.Description,
		Created:     fn.Created,
		Labels:      maps.Clone(fn.Labels),
		Metadata:    md,
		Fields:      model.FieldsOf(md, "environment", "runtime", "entryPoint", "trigger", "url", "service", "memory", "cpu", "timeout", "scaling", "concurrency", "ingress", "vpcConnector", "serviceAccount", "kmsKey"),
		Facets:      []model.Facet{{ID: model.FacetPermissions, Label: "Permissions", Optional: true}},
	}
}

func functionStatus(state string) model.ResourceStatus {
	switch state {
	case "ACTIVE":
		return model.StatusHealthy
	case "DEPLOY_IN_PROGRESS", "DELETE_IN_PROGRESS", "DEPLOYING", "DELETING", "OFFLINE", "DETACHED":
		return model.StatusWarning
	case "FAILED":
		return model.StatusError
	default:
		return model.StatusUnknown
	}
}

func cleanState(state string) string {
	if state == "STATE_UNSPECIFIED" {
		return ""
	}
	return state
}

func formatIngress(v string) string {
	switch v {
	case "ALLOW_ALL":
		return "all"
	case "ALLOW_INTERNAL_ONLY":
		return "internal"
	case "ALLOW_INTERNAL_AND_GCLB":
		return "internal and Cloud Load Balancing"
	case "", "INGRESS_SETTINGS_UNSPECIFIED":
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
	_ model.ResourceProvider   = Provider{}
	_ model.PermissionDeclarer = Provider{}
	_ model.RelatedLister      = Provider{}
)
