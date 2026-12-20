package pubsub

import (
	"context"
	"net/url"
	"strings"
	"time"

	"google.golang.org/api/option"
	ps "google.golang.org/api/pubsub/v1"

	"github.com/tensleyconsulting/seiner/internal/gcp/lazy"
)

type liveAPI struct{ svc *ps.Service }

// NewLazy defers client construction to the first call, so a slow or failing
// constructor cannot block startup; the failure surfaces as this service's
// ProviderError instead.
func NewLazy(opts ...option.ClientOption) API {
	l := lazy.New(func(ctx context.Context) (*ps.Service, error) {
		return ps.NewService(ctx, opts...)
	})
	return lazyAPI{l: l}
}

type lazyAPI struct{ l *lazy.Value[*ps.Service] }

func (a lazyAPI) ListTopics(ctx context.Context, project string) ([]Topic, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListTopics(ctx, project)
}

func (a lazyAPI) ListTopicSubscriptions(ctx context.Context, project, topic string) ([]string, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListTopicSubscriptions(ctx, project, topic)
}

func (a lazyAPI) ListSubscriptions(ctx context.Context, project string) ([]Subscription, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListSubscriptions(ctx, project)
}

func (a lazyAPI) ListSchemas(ctx context.Context, project string) ([]Schema, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListSchemas(ctx, project)
}

func (a lazyAPI) ListSnapshots(ctx context.Context, project string) ([]Snapshot, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.ListSnapshots(ctx, project)
}

func (a lazyAPI) GetTopicIAMPolicy(ctx context.Context, project, topic string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetTopicIAMPolicy(ctx, project, topic)
}

func (a lazyAPI) GetSubscriptionIAMPolicy(ctx context.Context, project, sub string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetSubscriptionIAMPolicy(ctx, project, sub)
}

func (a lazyAPI) GetSchemaIAMPolicy(ctx context.Context, project, schema string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetSchemaIAMPolicy(ctx, project, schema)
}

func (a lazyAPI) GetSnapshotIAMPolicy(ctx context.Context, project, snapshot string) ([]Binding, error) {
	svc, err := a.l.Get(ctx)
	if err != nil {
		return nil, err
	}
	return liveAPI{svc: svc}.GetSnapshotIAMPolicy(ctx, project, snapshot)
}

var (
	_ API = lazyAPI{}
	_ API = liveAPI{}
)

func (a liveAPI) ListTopics(ctx context.Context, project string) ([]Topic, error) {
	var out []Topic
	err := a.svc.Projects.Topics.List("projects/"+project).Pages(ctx, func(resp *ps.ListTopicsResponse) error {
		for _, t := range resp.Topics {
			out = append(out, fromTopic(t))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListTopicSubscriptions(ctx context.Context, project, topic string) ([]string, error) {
	var out []string
	name := "projects/" + project + "/topics/" + topic
	err := a.svc.Projects.Topics.Subscriptions.List(name).Pages(ctx, func(resp *ps.ListTopicSubscriptionsResponse) error {
		out = append(out, resp.Subscriptions...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListSubscriptions(ctx context.Context, project string) ([]Subscription, error) {
	var out []Subscription
	err := a.svc.Projects.Subscriptions.List("projects/"+project).Pages(ctx, func(resp *ps.ListSubscriptionsResponse) error {
		for _, s := range resp.Subscriptions {
			out = append(out, fromSubscription(s))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListSchemas(ctx context.Context, project string) ([]Schema, error) {
	var out []Schema
	err := a.svc.Projects.Schemas.List("projects/"+project).View("FULL").Pages(ctx, func(resp *ps.ListSchemasResponse) error {
		for _, s := range resp.Schemas {
			out = append(out, fromSchema(s))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) ListSnapshots(ctx context.Context, project string) ([]Snapshot, error) {
	var out []Snapshot
	err := a.svc.Projects.Snapshots.List("projects/"+project).Pages(ctx, func(resp *ps.ListSnapshotsResponse) error {
		for _, s := range resp.Snapshots {
			out = append(out, fromSnapshot(s))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a liveAPI) GetTopicIAMPolicy(ctx context.Context, project, topic string) ([]Binding, error) {
	name := "projects/" + project + "/topics/" + topic
	policy, err := a.svc.Projects.Topics.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func (a liveAPI) GetSubscriptionIAMPolicy(ctx context.Context, project, sub string) ([]Binding, error) {
	name := "projects/" + project + "/subscriptions/" + sub
	policy, err := a.svc.Projects.Subscriptions.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func (a liveAPI) GetSchemaIAMPolicy(ctx context.Context, project, schema string) ([]Binding, error) {
	name := "projects/" + project + "/schemas/" + schema
	policy, err := a.svc.Projects.Schemas.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func (a liveAPI) GetSnapshotIAMPolicy(ctx context.Context, project, snapshot string) ([]Binding, error) {
	name := "projects/" + project + "/snapshots/" + snapshot
	policy, err := a.svc.Projects.Snapshots.GetIamPolicy(name).OptionsRequestedPolicyVersion(3).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return fromPolicy(policy), nil
}

func fromPolicy(policy *ps.Policy) []Binding {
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

func conditionTitle(e *ps.Expr) string {
	if e == nil {
		return ""
	}
	if e.Title != "" {
		return e.Title
	}
	return e.Expression
}

func fromTopic(t *ps.Topic) Topic {
	out := Topic{
		Name:      lastSeg(t.Name),
		State:     t.State,
		KMSKey:    t.KmsKeyName,
		Retention: t.MessageRetentionDuration,
		Labels:    t.Labels,
	}
	if s := t.SchemaSettings; s != nil {
		out.Schema = s.Schema
		out.SchemaEncoding = s.Encoding
	}
	if p := t.MessageStoragePolicy; p != nil {
		out.StorageRegions = append([]string(nil), p.AllowedPersistenceRegions...)
		out.EnforceInTransit = p.EnforceInTransit
	}
	if ing := t.IngestionDataSourceSettings; ing != nil {
		switch {
		case ing.CloudStorage != nil:
			out.IngestionSource = "Cloud Storage"
		case ing.AwsKinesis != nil:
			out.IngestionSource = "AWS Kinesis"
		case ing.AwsMsk != nil:
			out.IngestionSource = "AWS MSK"
		case ing.AzureEventHubs != nil:
			out.IngestionSource = "Azure Event Hubs"
		case ing.ConfluentCloud != nil:
			out.IngestionSource = "Confluent Cloud"
		}
	}
	return out
}

func fromSubscription(s *ps.Subscription) Subscription {
	out := Subscription{
		Name:               lastSeg(s.Name),
		Topic:              s.Topic,
		State:              s.State,
		Detached:           s.Detached,
		Delivery:           deliveryType(s),
		AckDeadlineSeconds: s.AckDeadlineSeconds,
		Retention:          s.MessageRetentionDuration,
		RetainAcked:        s.RetainAckedMessages,
		Filter:             s.Filter,
		Ordering:           s.EnableMessageOrdering,
		ExactlyOnce:        s.EnableExactlyOnceDelivery,
		Labels:             s.Labels,
	}
	if e := s.ExpirationPolicy; e != nil {
		out.ExpirationSet = true
		out.ExpirationTTL = e.Ttl
	}
	if dl := s.DeadLetterPolicy; dl != nil {
		out.DeadLetterTopic = dl.DeadLetterTopic
		out.MaxDeliveryAttempts = dl.MaxDeliveryAttempts
	}
	if r := s.RetryPolicy; r != nil {
		out.MinRetryBackoff = r.MinimumBackoff
		out.MaxRetryBackoff = r.MaximumBackoff
	}
	return out
}

func deliveryType(s *ps.Subscription) string {
	switch {
	case s.PushConfig != nil && s.PushConfig.PushEndpoint != "":
		return "push (" + sanitizePushEndpoint(s.PushConfig.PushEndpoint) + ")"
	case s.BigqueryConfig != nil && s.BigqueryConfig.Table != "":
		return "BigQuery (" + s.BigqueryConfig.Table + ")"
	case s.CloudStorageConfig != nil && s.CloudStorageConfig.Bucket != "":
		return "Cloud Storage (gs://" + s.CloudStorageConfig.Bucket + ")"
	case s.BigtableConfig != nil && s.BigtableConfig.Table != "":
		return "Bigtable (" + s.BigtableConfig.Table + ")"
	default:
		return "pull"
	}
}

// sanitizePushEndpoint strips credentials, query strings, and fragments from a
// push webhook URL so embedded secrets (e.g. ?token=...) are never shown or
// exported.
func sanitizePushEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		s, _, _ := strings.Cut(raw, "?")
		s, _, _ = strings.Cut(s, "#")
		prefix, rest := "", s
		if scheme, after, ok := strings.Cut(s, "://"); ok {
			prefix, rest = scheme+"://", after
		}
		auth, path, hasSlash := strings.Cut(rest, "/")
		if i := strings.LastIndex(auth, "@"); i >= 0 {
			host := auth[i+1:]
			if hasSlash {
				return prefix + host + "/" + path
			}
			return prefix + host
		}
		return s
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

func fromSchema(s *ps.Schema) Schema {
	return Schema{
		Name:            lastSeg(s.Name),
		Type:            s.Type,
		RevisionID:      s.RevisionId,
		RevisionCreated: parseTime(s.RevisionCreateTime),
		Definition:      s.Definition,
	}
}

func fromSnapshot(s *ps.Snapshot) Snapshot {
	return Snapshot{
		Name:    lastSeg(s.Name),
		Topic:   s.Topic,
		Expires: parseTime(s.ExpireTime),
		Labels:  s.Labels,
	}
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
