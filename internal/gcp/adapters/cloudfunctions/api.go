package cloudfunctions

import (
	"context"
	"time"
)

// Function is the Google-free slice of a Cloud Function (Gen 1 or Gen 2).
type Function struct {
	Name           string
	Location       string
	Description    string
	Environment    string
	State          string
	Runtime        string
	EntryPoint     string
	Trigger        string
	URL            string
	Service        string
	Memory         string
	CPU            string
	TimeoutSeconds int64
	MinInstances   int64
	MaxInstances   int64
	Concurrency    int64
	Ingress        string
	VPCConnector   string
	ServiceAccount string
	KMSKey         string
	Created        time.Time
	Labels         map[string]string
}

// Binding is one role binding on a Cloud Function's IAM policy.
type Binding struct {
	Role      string
	Members   []string
	Condition string
}

// API is the Cloud Functions ↔ Resource boundary. Tests inject a fake; live
// wraps the Google client.
type API interface {
	ListFunctions(ctx context.Context, project string) ([]Function, error)
	GetIAMPolicy(ctx context.Context, project, location, function string) ([]Binding, error)
}
