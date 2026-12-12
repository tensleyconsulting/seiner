package actions

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/keys"
)

func TestFollowModelSelectionAndView(t *testing.T) {
	t.Parallel()
	refs := []model.Ref{
		{Field: "network", Target: "projects/p/global/networks/default", ScopeID: "projects/p", Service: model.ServiceVPC, Name: "default"},
		{Field: "kmsKey", Target: "projects/p/locations/us/keyRings/r/cryptoKeys/k", ScopeID: "projects/p", Service: model.ServiceKMSKey, Name: "k"},
	}
	m := NewFollow(refs, keys.Default())
	got, ok := m.Selected()
	if !ok || got.Field != "network" {
		t.Fatalf("initial Selected = %+v, %v", got, ok)
	}
	m.Move(1)
	if got, _ = m.Selected(); got.Field != "kmsKey" {
		t.Fatalf("after Move(1) = %+v", got)
	}
	m.GoTop()
	if got, _ = m.Selected(); got.Field != "network" {
		t.Fatalf("after GoTop = %+v", got)
	}
	m.GoBottom()
	if got, _ = m.Selected(); got.Field != "kmsKey" {
		t.Fatalf("after GoBottom = %+v", got)
	}

	view := ansi.Strip(m.View(80, 24))
	for _, want := range []string{"Follow reference", "network", "default", "kmsKey", "Crypto Key"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
}

func TestFollowModelRendersUsedBySection(t *testing.T) {
	t.Parallel()
	refs := []model.Ref{
		{Field: "network", Target: "projects/p/global/networks/default", ScopeID: "projects/p", Service: model.ServiceVPC, Name: "default"},
		{Field: "kmsKey", Target: "projects/p/secrets/api-key", ScopeID: "projects/p", Service: model.ServiceSecretManager, Name: "api-key", Inbound: true},
	}
	m := NewFollow(refs, keys.Default())
	view := ansi.Strip(m.View(80, 24))
	for _, want := range []string{"network", "→ default", "Used by (1)", "api-key (Secret Manager)", "← kmsKey"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q:\n%s", want, view)
		}
	}
}
