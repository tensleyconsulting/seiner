package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tensleyconsulting/seiner/internal/model"
)

func TestFollowReferenceToTopLevelAndJumpBack(t *testing.T) {
	t.Parallel()
	m := sized(newTestModel())
	m = expandNamed(m, "Compute Engine")
	m = expandNamed(m, "GCE Instances")
	m = jumpTo(m, "web-1")

	// Open the Follow overlay with f.
	m = press(m, keyText("f"))
	if !m.showFollow {
		t.Fatal("f should open the follow overlay on web-1")
	}
	view := ansi.Strip(m.followMenu.View(100, 30))
	if !strings.Contains(view, "network") || !strings.Contains(view, "default") {
		t.Fatalf("follow overlay missing network reference:\n%s", view)
	}

	// Select the first reference (network -> default) and jump.
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = drain(next.(Model), cmd)
	if m.showFollow {
		t.Fatal("enter should close follow overlay")
	}
	row, ok := m.nav.SelectedRow()
	if !ok || row.Resource.Service != model.ServiceVPC || row.Resource.Name != "default" {
		t.Fatalf("jumped to %+v, want VPC default", row)
	}

	// b jumps back to web-1.
	m = press(m, keyText("b"))
	row, ok = m.nav.SelectedRow()
	if !ok || row.Resource.Name != "web-1" {
		t.Fatalf("jump back landed on %+v, want web-1", row)
	}
}

func TestFollowReferenceToNestedKMSKeyAndBack(t *testing.T) {
	t.Parallel()
	m := sized(newTestModel())
	m = expandNamed(m, "Secrets")
	m = jumpTo(m, "stripe-api-key")

	// stripe-api-key references kmsKey projects/demo-project/locations/us-central1/keyRings/app-keys/cryptoKeys/secrets.
	m = press(m, keyText("f"))
	if !m.showFollow {
		t.Fatal("f should open follow overlay on stripe-api-key")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = drain(next.(Model), cmd)
	row, ok := m.nav.SelectedRow()
	if !ok || row.Resource.Service != model.ServiceKMSKey || row.Resource.Name != "secrets" {
		t.Fatalf("jumped to %+v, want KMS key secrets", row)
	}

	// Jump back returns to stripe-api-key.
	m = press(m, keyText("b"))
	row, ok = m.nav.SelectedRow()
	if !ok || row.Resource.Name != "stripe-api-key" {
		t.Fatalf("jump back landed on %+v, want stripe-api-key", row)
	}
}

func TestFollowReferenceOpensGoogleServiceAccount(t *testing.T) {
	t.Parallel()
	m := sized(newTestModel())
	m = expandNamed(m, "Compute Engine")
	m = expandNamed(m, "GCE Instances")
	m = jumpTo(m, "web-1")

	m = press(m, keyText("f"))
	// Advance to the serviceAccount reference.
	for range 10 {
		ref, ok := m.followMenu.Selected()
		if ok && ref.Field == "serviceAccount" {
			break
		}
		m = press(m, keyText("j"))
	}
	ref, ok := m.followMenu.Selected()
	if !ok || ref.Field != "serviceAccount" {
		t.Fatalf("could not find serviceAccount ref on web-1, got %+v", ref)
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = drain(next.(Model), cmd)
	row, ok := m.nav.SelectedRow()
	if !ok || row.Resource.Service != model.ServiceServiceAccount || !strings.Contains(row.Resource.Name, "compute@developer.gserviceaccount.com") {
		t.Fatalf("jumped to %+v, want default compute service account", row)
	}
}
