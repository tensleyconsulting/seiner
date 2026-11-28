package pubsub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/tensleyconsulting/seiner/internal/gcp/display"
	"github.com/tensleyconsulting/seiner/internal/model"
)

const deletedTopic = "_deleted-topic_"

// Topics implements model.ResourceProvider and model.RelatedLister for Pub/Sub topics.
type Topics struct{ api API }

// NewTopics builds a Pub/Sub topics provider.
func NewTopics(api API) Topics { return Topics{api: api} }

func (p Topics) Service() model.ServiceType { return model.ServicePubSub }

func (p Topics) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "pubsub.topics.list")
}

func (p Topics) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("pubsub: no API")
	}
	topics, err := p.api.ListTopics(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(topics))
	for _, t := range topics {
		out = append(out, topicResource(project, t))
	}
	return out, nil
}

// ListRelated lists a topic's attached subscriptions or IAM bindings.
func (p Topics) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServicePubSub || (facetID != model.FacetSubscriptions && facetID != model.FacetPermissions) {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("pubsub: no API")
	}
	if facetID == model.FacetPermissions {
		bindings, err := p.api.GetTopicIAMPolicy(ctx, n.Project, n.Name)
		if err != nil {
			return nil, false, err
		}
		return bindingResources(parent, bindings), false, nil
	}

	names, err := p.api.ListTopicSubscriptions(ctx, n.Project, n.Name)
	if err != nil {
		return nil, false, err
	}
	if len(names) == 0 {
		return nil, false, nil
	}

	// Best-effort enrichment from the project's subscriptions list so local
	// subscriptions show full details; cross-project ones fall back to a
	// minimal row with their full resource name.
	byID := map[string]Subscription{}
	if subs, err := p.api.ListSubscriptions(ctx, n.Project); err != nil {
		slog.Debug("pubsub: enrich topic subscriptions failed", "project", n.Project, "topic", n.Name, "err", err)
	} else {
		for _, s := range subs {
			byID["projects/"+n.Project+"/subscriptions/"+s.Name] = s
		}
	}

	out := make([]model.Resource, 0, len(names))
	for _, fullName := range names {
		var r model.Resource
		if s, ok := byID[fullName]; ok {
			r = subscriptionResource(n.Project, s)
		} else {
			r = fallbackSubscriptionResource(parent.ScopeID, fullName)
		}
		r.ParentID = parent.ID
		r.FacetID = model.FacetSubscriptions
		out = append(out, r)
	}
	return out, false, nil
}

// Subscriptions implements model.ResourceProvider and model.RelatedLister for Pub/Sub subscriptions.
type Subscriptions struct{ api API }

// NewSubscriptions builds a Pub/Sub subscriptions provider.
func NewSubscriptions(api API) Subscriptions { return Subscriptions{api: api} }

func (p Subscriptions) Service() model.ServiceType { return model.ServicePubSubSubscription }

func (p Subscriptions) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "pubsub.subscriptions.list")
}

func (p Subscriptions) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("pubsub: no API")
	}
	subs, err := p.api.ListSubscriptions(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(subs))
	for _, s := range subs {
		out = append(out, subscriptionResource(project, s))
	}
	return out, nil
}

// ListRelated lists a subscription's IAM bindings.
func (p Subscriptions) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServicePubSubSubscription || facetID != model.FacetPermissions {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("pubsub: no API")
	}
	bindings, err := p.api.GetSubscriptionIAMPolicy(ctx, n.Project, n.Name)
	if err != nil {
		return nil, false, err
	}
	return bindingResources(parent, bindings), false, nil
}

// Schemas implements model.ResourceProvider and model.RelatedLister for Pub/Sub schemas.
type Schemas struct{ api API }

// NewSchemas builds a Pub/Sub schemas provider.
func NewSchemas(api API) Schemas { return Schemas{api: api} }

func (p Schemas) Service() model.ServiceType { return model.ServicePubSubSchema }

func (p Schemas) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "pubsub.schemas.list")
}

func (p Schemas) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("pubsub: no API")
	}
	schemas, err := p.api.ListSchemas(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(schemas))
	for _, s := range schemas {
		out = append(out, schemaResource(project, s))
	}
	return out, nil
}

// ListRelated lists a schema's IAM bindings.
func (p Schemas) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServicePubSubSchema || facetID != model.FacetPermissions {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("pubsub: no API")
	}
	bindings, err := p.api.GetSchemaIAMPolicy(ctx, n.Project, n.Name)
	if err != nil {
		return nil, false, err
	}
	return bindingResources(parent, bindings), false, nil
}

// Snapshots implements model.ResourceProvider and model.RelatedLister for Pub/Sub snapshots.
type Snapshots struct{ api API }

// NewSnapshots builds a Pub/Sub snapshots provider.
func NewSnapshots(api API) Snapshots { return Snapshots{api: api} }

func (p Snapshots) Service() model.ServiceType { return model.ServicePubSubSnapshot }

func (p Snapshots) ListPermissions(scopeID string) []string {
	return model.ProjectPermissions(scopeID, "pubsub.snapshots.list")
}

func (p Snapshots) List(ctx context.Context, scopeID string) ([]model.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	project, ok := model.ProjectID(scopeID)
	if !ok {
		return nil, nil
	}
	if p.api == nil {
		return nil, errors.New("pubsub: no API")
	}
	snaps, err := p.api.ListSnapshots(ctx, project)
	if err != nil {
		return nil, err
	}
	out := make([]model.Resource, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, snapshotResource(project, s))
	}
	return out, nil
}

// ListRelated lists a snapshot's IAM bindings.
func (p Snapshots) ListRelated(ctx context.Context, parent model.Resource, facetID string) ([]model.Resource, bool, error) {
	if parent.Service != model.ServicePubSubSnapshot || facetID != model.FacetPermissions {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	n, ok := model.ParseName(parent.ID)
	if !ok || n.Project == "" || n.Name == "" {
		return nil, false, nil
	}
	if p.api == nil {
		return nil, false, errors.New("pubsub: no API")
	}
	bindings, err := p.api.GetSnapshotIAMPolicy(ctx, n.Project, n.Name)
	if err != nil {
		return nil, false, err
	}
	return bindingResources(parent, bindings), false, nil
}

func topicResource(project string, t Topic) model.Resource {
	md := map[string]string{}
	if d := formatDuration(t.Retention); d != "" {
		md["retention"] = d
	}
	if t.Schema != "" {
		s := shortTopicOrSchema(project, t.Schema)
		if t.SchemaEncoding != "" && t.SchemaEncoding != "ENCODING_UNSPECIFIED" {
			s += " (" + t.SchemaEncoding + ")"
		}
		md["schema"] = s
	}
	if len(t.StorageRegions) > 0 {
		v := strings.Join(t.StorageRegions, ", ")
		if t.EnforceInTransit {
			v += " (in-transit enforced)"
		}
		md["storageRegions"] = v
	}
	if t.IngestionSource != "" {
		md["ingestion"] = t.IngestionSource
	}
	if t.KMSKey != "" {
		md["kmsKey"] = t.KMSKey
	}
	return model.Resource{
		ID:       "projects/" + project + "/topics/" + t.Name,
		Name:     t.Name,
		Service:  model.ServicePubSub,
		ScopeID:  "projects/" + project,
		Location: "global",
		Status:   topicStatus(t.State),
		State:    cleanState(t.State),
		Labels:   maps.Clone(t.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "retention", "schema", "storageRegions", "ingestion", "kmsKey"),
		Facets: []model.Facet{
			{ID: model.FacetSubscriptions, Label: "Subscriptions"},
			{ID: model.FacetPermissions, Label: "Permissions", Optional: true},
		},
	}
}

func subscriptionResource(project string, s Subscription) model.Resource {
	md := map[string]string{}
	if s.Topic != "" {
		md["topic"] = shortTopicOrSchema(project, s.Topic)
	}
	if s.Delivery != "" {
		md["delivery"] = s.Delivery
	}
	if s.AckDeadlineSeconds > 0 {
		md["ackDeadline"] = fmt.Sprintf("%ds", s.AckDeadlineSeconds)
	}
	if d := formatDuration(s.Retention); d != "" {
		md["retention"] = d
	}
	if s.ExpirationSet {
		if d := formatDuration(s.ExpirationTTL); d != "" {
			md["expiration"] = d
		} else {
			md["expiration"] = "never"
		}
	}
	if s.Filter != "" {
		md["filter"] = s.Filter
	}
	if s.DeadLetterTopic != "" {
		dl := shortTopicOrSchema(project, s.DeadLetterTopic)
		if s.MaxDeliveryAttempts > 0 {
			dl += fmt.Sprintf(" (max %d)", s.MaxDeliveryAttempts)
		}
		md["deadLetterTopic"] = dl
	}
	if s.MinRetryBackoff != "" || s.MaxRetryBackoff != "" {
		minB := formatDuration(s.MinRetryBackoff)
		maxB := formatDuration(s.MaxRetryBackoff)
		md["retry"] = strings.TrimSpace(minB + " – " + maxB)
	}
	if s.Ordering {
		md["ordering"] = "on"
	}
	if s.ExactlyOnce {
		md["exactlyOnce"] = "on"
	}
	if s.RetainAcked {
		md["retainAcked"] = "on"
	}

	st, state, badge := subscriptionStatus(s)
	return model.Resource{
		ID:       "projects/" + project + "/subscriptions/" + s.Name,
		Name:     s.Name,
		Service:  model.ServicePubSubSubscription,
		ScopeID:  "projects/" + project,
		Location: "global",
		Status:   st,
		State:    state,
		Badge:    badge,
		Labels:   maps.Clone(s.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "topic", "delivery", "ackDeadline", "retention", "expiration", "filter", "deadLetterTopic", "retry", "ordering", "exactlyOnce", "retainAcked"),
		Facets:   []model.Facet{{ID: model.FacetPermissions, Label: "Permissions", Optional: true}},
	}
}

func fallbackSubscriptionResource(scopeID, fullName string) model.Resource {
	name := fullName
	md := map[string]string{}
	if n, ok := model.ParseName(fullName); ok && n.Name != "" {
		name = n.Name
		if n.Scope != "" && n.Scope != scopeID {
			md["project"] = n.Project
		}
	}
	return model.Resource{
		ID:       fullName,
		Name:     name,
		Service:  model.ServicePubSubSubscription,
		ScopeID:  scopeID,
		Location: "global",
		Status:   model.StatusUnknown,
		Metadata: md,
		Fields:   model.FieldsOf(md, "project"),
		Facets:   []model.Facet{{ID: model.FacetPermissions, Label: "Permissions", Optional: true}},
	}
}

func schemaResource(project string, s Schema) model.Resource {
	md := map[string]string{}
	if s.Type != "" && s.Type != "TYPE_UNSPECIFIED" {
		md["type"] = s.Type
	}
	if s.RevisionID != "" {
		md["revision"] = s.RevisionID
	}
	r := model.Resource{
		ID:       "projects/" + project + "/schemas/" + s.Name,
		Name:     s.Name,
		Service:  model.ServicePubSubSchema,
		ScopeID:  "projects/" + project,
		Location: "global",
		Status:   model.StatusUnknown,
		Created:  s.RevisionCreated,
		Metadata: md,
		Fields:   model.FieldsOf(md, "type", "revision"),
		Facets:   []model.Facet{{ID: model.FacetPermissions, Label: "Permissions", Optional: true}},
	}
	if s.Definition != "" {
		r.Copies = []model.Copy{{Title: "Schema definition", Label: "schema definition", Text: s.Definition}}
	}
	return r
}

func snapshotResource(project string, s Snapshot) model.Resource {
	md := map[string]string{}
	if s.Topic != "" {
		md["topic"] = shortTopicOrSchema(project, s.Topic)
	}
	if stamp := display.Stamp(s.Expires); stamp != "" {
		md["expires"] = stamp
	}
	return model.Resource{
		ID:       "projects/" + project + "/snapshots/" + s.Name,
		Name:     s.Name,
		Service:  model.ServicePubSubSnapshot,
		ScopeID:  "projects/" + project,
		Location: "global",
		Status:   model.StatusUnknown,
		Labels:   maps.Clone(s.Labels),
		Metadata: md,
		Fields:   model.FieldsOf(md, "topic", "expires"),
		Facets:   []model.Facet{{ID: model.FacetPermissions, Label: "Permissions", Optional: true}},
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

func topicStatus(state string) model.ResourceStatus {
	switch state {
	case "ACTIVE":
		return model.StatusHealthy
	case "INGESTION_RESOURCE_ERROR":
		return model.StatusError
	default:
		return model.StatusUnknown
	}
}

func subscriptionStatus(s Subscription) (model.ResourceStatus, string, string) {
	if s.State == "RESOURCE_ERROR" {
		return model.StatusError, "RESOURCE_ERROR", ""
	}
	if s.Detached {
		return model.StatusWarning, "DETACHED", "DETACHED"
	}
	if s.Topic == deletedTopic {
		return model.StatusWarning, cleanState(s.State), "DELETED TOPIC"
	}
	switch s.State {
	case "ACTIVE":
		return model.StatusHealthy, "ACTIVE", ""
	default:
		return model.StatusUnknown, cleanState(s.State), ""
	}
}

func cleanState(state string) string {
	if state == "STATE_UNSPECIFIED" {
		return ""
	}
	return state
}

func shortTopicOrSchema(project, full string) string {
	if full == deletedTopic {
		return deletedTopic
	}
	if n, ok := model.ParseName(full); ok && n.Project == project && n.Name != "" {
		return n.Name
	}
	return full
}

// formatDuration turns a protobuf duration string ("604800s") into a compact
// human form ("7d", "10m", "30s"). Unparseable values are returned as-is.
func formatDuration(raw string) string {
	if raw == "" {
		return ""
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return raw
	}
	switch {
	case d%(24*time.Hour) == 0:
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	case d%time.Hour == 0:
		return fmt.Sprintf("%dh", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%dm", d/time.Minute)
	default:
		return d.String()
	}
}

var (
	_ model.ResourceProvider   = Topics{}
	_ model.PermissionDeclarer = Topics{}
	_ model.RelatedLister      = Topics{}

	_ model.ResourceProvider   = Subscriptions{}
	_ model.PermissionDeclarer = Subscriptions{}
	_ model.RelatedLister      = Subscriptions{}

	_ model.ResourceProvider   = Schemas{}
	_ model.PermissionDeclarer = Schemas{}
	_ model.RelatedLister      = Schemas{}

	_ model.ResourceProvider   = Snapshots{}
	_ model.PermissionDeclarer = Snapshots{}
	_ model.RelatedLister      = Snapshots{}
)
