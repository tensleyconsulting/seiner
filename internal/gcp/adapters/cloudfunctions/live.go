package cloudfunctions

import (
	"context"
	"log/slog"
	"strings"
	"time"

	cf "google.golang.org/api/cloudfunctions/v2"
	"google.golang.org/api/option"

	"github.com/tensleyconsulting/seiner/internal/gcp/lazy"
	"github.com/tensleyconsulting/seiner/internal/model"
)

type liveAPI struct{ svc *cf.Service }

// NewLazy defers client construction to the first call, so a slow or failing
// constructor cannot block startup; the failure surfaces as this service's
// ProviderError instead.
func NewLazy(opts ...option.ClientOption) Provider {
	l := lazy.New(func(ctx context.Context) (*cf.Service, error) {
		return cf.NewService(ctx, opts...)
	})
	return New(lazyAPI{l: l})
}

type lazyAPI struct{ l *lazy.Value[*cf.Service] }

func (a lazyAPI) ListFunctions(ctx context.Context, project string) ([]Function, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListFunctions(ctx, project)
}

func (a lazyAPI) GetIAMPolicy(ctx context.Context, project, location, function string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetIAMPolicy(ctx, project, location, function)
}

var (
	_ API = lazyAPI{}
	_ API = liveAPI{}
)

func (a liveAPI) ListFunctions(ctx context.Context, project string) ([]Function, error) {
	var out []Function
	parent := "projects/" + project + "/locations/-"
	err := a.svc.Projects.Locations.Functions.List(parent).Pages(ctx, func(resp *cf.ListFunctionsResponse) error {
		if len(resp.Unreachable) > 0 {
			slog.Debug("cloudfunctions: unreachable locations", "project", project, "unreachable", resp.Unreachable)
		}
		for _, fn := range resp.Functions {
			out = append(out, fromFunction(fn))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) GetIAMPolicy(ctx context.Context, project, location, function string) ([]Binding, error) {
	name := "projects/" + project + "/locations/" + location + "/functions/" + function
	policy, err := a.svc.Projects.Locations.Functions.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return nil, nil
	}
	out := make([]Binding, 0, len(policy.Bindings))
	for _, b := range policy.Bindings {
		out = append(out, Binding{
			Role:      b.Role,
			Members:   append([]string(nil), b.Members...),
			Condition: conditionTitle(b.Condition),
		})
	}
	return out, nil
}

func conditionTitle(e *cf.Expr) string {
	if e == nil {
		return ""
	}
	if e.Title != "" {
		return e.Title
	}
	return e.Expression
}

func fromFunction(fn *cf.Function) Function {
	var loc, name string
	if n, ok := model.ParseName(fn.Name); ok {
		loc, name = n.Location, n.Name
	} else {
		name = lastSeg(fn.Name)
	}
	out := Function{
		Name:        name,
		Location:    loc,
		Description: fn.Description,
		Environment: fn.Environment,
		State:       fn.State,
		URL:         fn.Url,
		KMSKey:      fn.KmsKeyName,
		Created:     parseTime(fn.CreateTime),
		Labels:      fn.Labels,
	}
	if b := fn.BuildConfig; b != nil {
		out.Runtime = b.Runtime
		out.EntryPoint = b.EntryPoint
	}
	if sc := fn.ServiceConfig; sc != nil {
		if out.URL == "" {
			out.URL = sc.Uri
		}
		out.Service = lastSeg(sc.Service)
		out.Memory = sc.AvailableMemory
		out.CPU = sc.AvailableCpu
		out.TimeoutSeconds = sc.TimeoutSeconds
		out.MinInstances = sc.MinInstanceCount
		out.MaxInstances = sc.MaxInstanceCount
		out.Concurrency = sc.MaxInstanceRequestConcurrency
		out.Ingress = sc.IngressSettings
		out.VPCConnector = lastSeg(sc.VpcConnector)
		out.ServiceAccount = sc.ServiceAccountEmail
	}
	if et := fn.EventTrigger; et != nil {
		t := et.EventType
		if et.PubsubTopic != "" {
			t += " (" + lastSeg(et.PubsubTopic) + ")"
		}
		out.Trigger = t
	} else if out.URL != "" {
		out.Trigger = "HTTP"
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
