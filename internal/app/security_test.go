package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tensleyconsulting/seiner/internal/config"
	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/actions"
	"github.com/tensleyconsulting/seiner/internal/ui/icons"
	"github.com/tensleyconsulting/seiner/internal/ui/resources"
	"github.com/tensleyconsulting/seiner/internal/ui/splash"
)

func TestSanitizedCRMAndErrors(t *testing.T) {
	t.Parallel()
	ident := model.Identity{
		Account: "test@example.com",
		Source:  model.IdentityADC,
		Notice:  "notice \x1b[31mred\x1b[0m\u202e\nline2",
	}
	m := New(config.Config{Project: "demo\x1b[31m-proj", IconMode: config.IconText}, "test", nil, ident)
	m.width = 100
	m.height = 30
	m.syncLayout()

	if m.status.Project != "demo-proj" {
		t.Fatalf("status.Project = %q, want demo-proj", m.status.Project)
	}
	for _, b := range m.banners() {
		if strings.Contains(b, "\u202e") || strings.Contains(b, "\n") {
			t.Fatalf("banner contains unsanitized control/bidi: %q", b)
		}
	}

	m.applyHierarchy(model.HierarchyNode{
		ID:   "projects/p1",
		Name: "proj\x1b]52;c;Zm9v\x07\u202eone",
		Kind: model.KindProject,
	})
	if m.status.Project != "projone" {
		t.Fatalf("status.Project after hierarchy = %q, want projone", m.status.Project)
	}
	if got := m.scopeName("projects/p1"); got != "projone" {
		t.Fatalf("scopeName = %q, want projone", got)
	}

	next, _ := m.Update(hierarchyLoadedMsg{
		root: model.HierarchyNode{ID: "projects/p1", Name: "p1", Kind: model.KindProject},
		err: model.ProviderError{
			Service: model.ServiceProject,
			Kind:    model.ErrKindPermissionDenied,
			Message: "denied \x1b[31mbad\x1b[0m",
			Partial: true,
		},
	})
	m = next.(Model)
	next, _ = m.Update(hierarchyLoadedMsg{
		root: model.HierarchyNode{ID: "projects/p1", Name: "p1", Kind: model.KindProject},
		err: model.ProviderError{
			Service: model.ServiceProject,
			Kind:    model.ErrKindPermissionDenied,
			Partial: true,
		},
	})
	m = next.(Model)
	if entries := m.messages.Entries(); len(entries) == 0 || !strings.Contains(entries[len(entries)-1].Text, "permission denied") {
		t.Fatalf("empty partial pe.Message did not fall back via Summary(): %+v", entries)
	}
	next, _ = m.Update(hierarchyLoadedMsg{err: errors.New("raw \x1b[31merr\x1b[0m\nboom")})
	m = next.(Model)
	m.noteQuotaProject(model.ProviderError{
		Service:      model.ServiceGKE,
		Kind:         model.ErrKindAPIDisabled,
		API:          "container\x1b[31m.googleapis.com",
		Project:      "quota\u202e-proj",
		QuotaProject: true,
	})

	for _, e := range m.messages.Entries() {
		if strings.ContainsAny(e.Text, "\x1b\n\r") || strings.ContainsRune(e.Text, '\u202e') {
			t.Fatalf("message entry contains unsanitized sequence: %q", e.Text)
		}
	}

	sp := splash.New(icons.TextRenderer{}, "proj\x1b[31mname\u202e", time.Now())
	sp.SetSize(80, 30)
	if v := sp.View(""); strings.ContainsRune(v, '\u202e') {
		t.Fatalf("splash view contains BiDi override")
	}
}

func TestConfirmCopyClipboardLimit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		size      int
		wantCmd   bool
		wantFlash string
	}{
		{"within limit", maxClipboardBytes, true, "copied payload"},
		{"over limit", maxClipboardBytes + 1, false, "too large to copy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := New(config.Config{Project: "demo-project", IconMode: config.IconText}, "test", nil, testIdent())
			r := model.Resource{
				ID:      "projects/demo-project/buckets/b",
				Name:    "b",
				Service: model.ServiceCloudStorage,
				Copies:  []model.Copy{{Title: "Payload", Label: "payload", Text: strings.Repeat("a", tc.size)}},
			}
			m.copyRes = r
			m.copyMenu = actions.NewCopy(r, m.keys)
			m.copyMenu.Move(3) // Name, ID, JSON, then first Copy
			m.showCopy = true

			got, cmd := m.confirmCopy()
			if (cmd != nil) != tc.wantCmd {
				t.Fatalf("cmd != nil is %v, want %v (flash=%q)", cmd != nil, tc.wantCmd, got.status.Flash)
			}
			if !strings.Contains(got.status.Flash, tc.wantFlash) {
				t.Fatalf("flash = %q, want substring %q", got.status.Flash, tc.wantFlash)
			}
		})
	}
}

func TestCopyConsoleURLClipboardLimit(t *testing.T) {
	t.Parallel()
	base := model.Resource{
		ID:      "projects/demo-project/buckets/b",
		Service: model.ServiceCloudStorage,
	}
	baseLen := len(base.ConsoleURL())
	cases := []struct {
		name      string
		urlLen    int
		wantCmd   bool
		wantFlash string
	}{
		{"within limit", maxClipboardBytes, true, "copied console URL"},
		{"over limit", maxClipboardBytes + 1, false, "too large to copy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := New(config.Config{Project: "demo-project", IconMode: config.IconText}, "test", nil, testIdent())
			r := base
			r.Name = strings.Repeat("a", tc.urlLen-baseLen)
			if got := len(r.ConsoleURL()); got != tc.urlLen {
				t.Fatalf("len(ConsoleURL()) = %d, want %d", got, tc.urlLen)
			}
			m.nav.SetRows([]resources.Row{{Resource: r}})

			got, cmd := m.copyConsoleURL()
			if (cmd != nil) != tc.wantCmd {
				t.Fatalf("cmd != nil is %v, want %v (flash=%q)", cmd != nil, tc.wantCmd, got.status.Flash)
			}
			if !strings.Contains(got.status.Flash, tc.wantFlash) {
				t.Fatalf("flash = %q, want substring %q", got.status.Flash, tc.wantFlash)
			}
		})
	}
}
