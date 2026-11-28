package firestore

import (
	"context"
	"time"
)

// Database is the Google-free slice of a Firestore database the adapter needs.
type Database struct {
	Name             string
	Location         string
	Type             string
	Edition          string
	ConcurrencyMode  string
	PITR             string
	VersionRetention string
	DeleteProtection string
	FreeTier         bool
	KMSKey           string
	Created          time.Time
	DeleteTime       time.Time
}

// Index is one composite index under a Firestore database.
type Index struct {
	ID              string
	CollectionGroup string
	IndexID         string
	QueryScope      string
	APIScope        string
	State           string
	Fields          []string
}

// BackupSchedule is one backup schedule under a Firestore database.
type BackupSchedule struct {
	ID         string
	Name       string
	Recurrence string
	Retention  string
	Created    time.Time
}

// Backup is one Firestore database backup.
type Backup struct {
	ID            string
	Name          string
	Location      string
	Database      string
	State         string
	SnapshotTime  time.Time
	ExpireTime    time.Time
	SizeBytes     int64
	DocumentCount int64
	IndexCount    int64
}

// API is the Firestore ↔ Resource boundary. Tests inject a fake; live wraps
// the Google client.
type API interface {
	ListDatabases(ctx context.Context, project string) ([]Database, error)
	ListIndexes(ctx context.Context, project, database string) ([]Index, error)
	ListBackupSchedules(ctx context.Context, project, database string) ([]BackupSchedule, error)
	ListBackups(ctx context.Context, project, location string) ([]Backup, error)
}
