package pubsub

import (
	"context"
	"time"
)

// Topic is the Google-free slice of a Pub/Sub topic the adapter needs.
type Topic struct {
	Name             string
	State            string
	KMSKey           string
	Retention        string
	Schema           string
	SchemaEncoding   string
	StorageRegions   []string
	EnforceInTransit bool
	IngestionSource  string
	Labels           map[string]string
}

// Subscription is the Google-free slice of a Pub/Sub subscription.
type Subscription struct {
	Name                string
	Topic               string
	State               string
	Detached            bool
	Delivery            string
	AckDeadlineSeconds  int64
	Retention           string
	RetainAcked         bool
	ExpirationSet       bool
	ExpirationTTL       string
	Filter              string
	DeadLetterTopic     string
	MaxDeliveryAttempts int64
	MinRetryBackoff     string
	MaxRetryBackoff     string
	Ordering            bool
	ExactlyOnce         bool
	Labels              map[string]string
}

// Schema is the Google-free slice of a Pub/Sub schema.
type Schema struct {
	Name            string
	Type            string
	RevisionID      string
	RevisionCreated time.Time
	Definition      string
}

// Snapshot is the Google-free slice of a Pub/Sub snapshot.
type Snapshot struct {
	Name    string
	Topic   string
	Expires time.Time
	Labels  map[string]string
}

// Binding is one role binding on a Pub/Sub resource's IAM policy.
type Binding struct {
	Role      string
	Members   []string
	Condition string
}

// API is the Pub/Sub ↔ Resource boundary. Tests inject a fake; live wraps
// the Google client.
type API interface {
	ListTopics(ctx context.Context, project string) ([]Topic, error)
	ListTopicSubscriptions(ctx context.Context, project, topic string) ([]string, error)
	ListSubscriptions(ctx context.Context, project string) ([]Subscription, error)
	ListSchemas(ctx context.Context, project string) ([]Schema, error)
	ListSnapshots(ctx context.Context, project string) ([]Snapshot, error)
	GetTopicIAMPolicy(ctx context.Context, project, topic string) ([]Binding, error)
	GetSubscriptionIAMPolicy(ctx context.Context, project, sub string) ([]Binding, error)
	GetSchemaIAMPolicy(ctx context.Context, project, schema string) ([]Binding, error)
	GetSnapshotIAMPolicy(ctx context.Context, project, snapshot string) ([]Binding, error)
}
