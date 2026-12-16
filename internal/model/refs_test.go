package model

import "testing"

func TestRefsExtractsFullAndShortReferences(t *testing.T) {
	t.Parallel()
	r := Resource{
		ID:      "projects/demo/zones/us-central1-a/instances/web-1",
		Name:    "web-1",
		Service: ServiceComputeEngine,
		ScopeID: "projects/demo",
		Fields: []Field{
			{Key: "network", Value: "default"},
			{Key: "serviceAccount", Value: "deployer@other-proj.iam.gserviceaccount.com"},
			{Key: "kmsKey", Value: "projects/demo/locations/us-east1/keyRings/audit/cryptoKeys/logs"},
			{Key: "destination", Value: "storage.googleapis.com/audit-logs"},
			{Key: "self", Value: "projects/demo/zones/us-central1-a/instances/web-1"},
		},
		Lists: []List{
			{ID: ListMembers, Label: "Members", Items: []string{
				"user:alice@example.com",
				"serviceAccount:runner@demo.iam.gserviceaccount.com",
			}},
		},
	}

	got := Refs(r)
	want := []struct {
		field, target, scope, name string
		svc                        ServiceType
	}{
		{"network", "projects/demo/global/networks/default", "projects/demo", "default", ServiceVPC},
		{"serviceAccount", "projects/other-proj/serviceAccounts/deployer@other-proj.iam.gserviceaccount.com", "projects/other-proj", "deployer@other-proj.iam.gserviceaccount.com", ServiceServiceAccount},
		{"kmsKey", "projects/demo/locations/us-east1/keyRings/audit/cryptoKeys/logs", "projects/demo", "logs", ServiceKMSKey},
		{"destination", "projects/demo/buckets/audit-logs", "projects/demo", "audit-logs", ServiceCloudStorage},
		{"Members", "projects/demo/serviceAccounts/runner@demo.iam.gserviceaccount.com", "projects/demo", "runner@demo.iam.gserviceaccount.com", ServiceServiceAccount},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d refs %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Field != w.field || g.Target != w.target || g.ScopeID != w.scope || g.Name != w.name || g.Service != w.svc {
			t.Errorf("ref[%d] = %+v, want %+v", i, g, w)
		}
	}
}

func TestRefsDeduplicatesAndParsesDestinations(t *testing.T) {
	t.Parallel()
	r := Resource{
		ID:      "projects/demo/sinks/bq-sink",
		Name:    "bq-sink",
		Service: ServiceLogSink,
		ScopeID: "projects/demo",
		Fields: []Field{
			{Key: "destination", Value: "bigquery.googleapis.com/projects/analytics/datasets/events"},
			{Key: "duplicate", Value: "projects/analytics/datasets/events"},
		},
	}
	got := Refs(r)
	if len(got) != 1 {
		t.Fatalf("got %+v, want 1 deduplicated ref", got)
	}
	if got[0].Target != "projects/analytics/datasets/events" || got[0].ScopeID != "projects/analytics" || got[0].Service != ServiceBigQueryDataset {
		t.Fatalf("unexpected ref: %+v", got[0])
	}
}

func TestUsedByFindsDirectAndParentReferences(t *testing.T) {
	t.Parallel()
	vpc := Resource{ID: "projects/demo/global/networks/default", Name: "default", Service: ServiceVPC, ScopeID: "projects/demo"}
	ring := Resource{ID: "projects/demo/locations/us-central1/keyRings/app-keys", Name: "app-keys", Service: ServiceKMS, ScopeID: "projects/demo"}
	key := Resource{ID: "projects/demo/locations/us-central1/keyRings/app-keys/cryptoKeys/secrets", Name: "secrets", Service: ServiceKMSKey, ScopeID: "projects/demo"}

	vm := Resource{
		ID: "projects/demo/zones/us-central1-a/instances/web-1", Name: "web-1", Service: ServiceComputeEngine, ScopeID: "projects/demo",
		Fields: []Field{{Key: "network", Value: "default"}},
	}
	secret := Resource{
		ID: "projects/demo/secrets/stripe-api-key", Name: "stripe-api-key", Service: ServiceSecretManager, ScopeID: "projects/demo",
		Fields: []Field{{Key: "kmsKey", Value: key.ID}},
	}
	pool := []Resource{vpc, ring, key, vm, secret}

	gotVPC := UsedBy(vpc, pool)
	if len(gotVPC) != 1 || !gotVPC[0].Inbound || gotVPC[0].Target != vm.ID || gotVPC[0].Field != "network" {
		t.Fatalf("UsedBy(vpc) = %+v", gotVPC)
	}
	gotKey := UsedBy(key, pool)
	if len(gotKey) != 1 || !gotKey[0].Inbound || gotKey[0].Target != secret.ID || gotKey[0].Field != "kmsKey" {
		t.Fatalf("UsedBy(key) = %+v", gotKey)
	}
	gotRing := UsedBy(ring, pool)
	if len(gotRing) != 1 || gotRing[0].Target != secret.ID {
		t.Fatalf("UsedBy(ring) = %+v, want secret using key inside ring", gotRing)
	}
}
