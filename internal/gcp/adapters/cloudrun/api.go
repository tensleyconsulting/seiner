package cloudrun

import (
	"context"
	"time"
)

// Service is the Google-free slice of a Cloud Run service the adapter needs.
type Service struct {
	Name                 string
	Location             string
	Description          string
	URI                  string
	Ingress              string
	LatestReadyRevision  string
	Traffic              string
	Image                string
	CPU                  string
	Memory               string
	MinInstances         int64
	MaxInstances         int64
	Concurrency          int64
	Timeout              string
	ServiceAccount       string
	VPCAccess            string
	ExecutionEnvironment string
	IAPEnabled           bool
	InvokerIAMDisabled   bool
	State                string
	Created              time.Time
	Labels               map[string]string
}

// Revision is the Google-free slice of a Cloud Run service revision.
type Revision struct {
	Name                 string
	Location             string
	Image                string
	CPU                  string
	Memory               string
	MinInstances         int64
	MaxInstances         int64
	Concurrency          int64
	Timeout              string
	ServiceAccount       string
	ExecutionEnvironment string
	State                string
	Created              time.Time
	Labels               map[string]string
}

// Job is the Google-free slice of a Cloud Run job.
type Job struct {
	Name                  string
	Location              string
	Image                 string
	CPU                   string
	Memory                string
	TaskCount             int64
	Parallelism           int64
	MaxRetries            int64
	Timeout               string
	ServiceAccount        string
	ExecutionCount        int64
	LatestExecution       string
	LatestExecutionStatus string
	State                 string
	Created               time.Time
	Labels                map[string]string
}

// Execution is the Google-free slice of a Cloud Run job execution.
type Execution struct {
	Name           string
	Location       string
	TaskCount      int64
	Parallelism    int64
	SucceededCount int64
	FailedCount    int64
	RunningCount   int64
	CancelledCount int64
	RetriedCount   int64
	State          string
	Created        time.Time
	Started        time.Time
	Completed      time.Time
	Labels         map[string]string
}

// Binding is one role binding on a Cloud Run resource's IAM policy.
type Binding struct {
	Role      string
	Members   []string
	Condition string
}

// API is the Cloud Run ↔ Resource boundary. Tests inject a fake; live wraps
// the Google client.
type API interface {
	Locations(ctx context.Context, project string) ([]string, error)
	ListServices(ctx context.Context, project string) ([]Service, error)
	ListRevisions(ctx context.Context, project, location, service string, limit int) ([]Revision, bool, error)
	ListJobs(ctx context.Context, project, location string) ([]Job, error)
	ListExecutions(ctx context.Context, project, location, job string, limit int) ([]Execution, bool, error)
	GetServiceIAMPolicy(ctx context.Context, project, location, service string) ([]Binding, error)
	GetJobIAMPolicy(ctx context.Context, project, location, job string) ([]Binding, error)
}
