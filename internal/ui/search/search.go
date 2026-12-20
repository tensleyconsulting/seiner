package search

import (
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/keys"
	"github.com/tensleyconsulting/seiner/internal/ui/styles"
)

// maxQueryRunes caps the search query length so pasting a huge buffer cannot
// stall rendering or repeated catalog filtering.
const maxQueryRunes = 512

// Model is a local filter prompt. It never triggers network I/O.
type Model struct {
	Query  string
	Active bool
	keys   keys.Map
}

func New(km keys.Map) Model {
	return Model{keys: km}
}

func (m *Model) Activate() {
	m.Active = true
}

func (m *Model) Deactivate(clear bool) {
	m.Active = false
	if clear {
		m.Query = ""
	}
}

func (m *Model) Handle(msg tea.KeyPressMsg) (consumed bool) {
	if !m.Active {
		return false
	}
	switch {
	case key.Matches(msg, m.keys.ForceQuit):
		return false
	case msg.Text == "" && (msg.Code == tea.KeyUp || msg.Code == tea.KeyDown || msg.Code == tea.KeyPgUp || msg.Code == tea.KeyPgDown):
		return false
	case key.Matches(msg, m.keys.Back):
		m.Deactivate(true)
	case key.Matches(msg, m.keys.Select):
		m.Deactivate(false)
	case key.Matches(msg, m.keys.Erase):
		if m.Query != "" {
			_, size := utf8.DecodeLastRuneInString(m.Query)
			m.Query = m.Query[:len(m.Query)-size]
		}
	case key.Matches(msg, m.keys.ClearLine):
		m.Query = ""
	case msg.Code == tea.KeySpace:
		m.appendQuery(" ")
	default:
		m.appendQuery(msg.Text)
	}
	return true
}

// Paste appends sanitized pasted text to an active query, collapsing line
// breaks and tabs to spaces and capping total length. It reports whether it
// consumed the paste.
func (m *Model) Paste(s string) bool {
	if !m.Active {
		return false
	}
	m.appendQuery(s)
	return true
}

func (m *Model) appendQuery(s string) {
	s = model.CleanLine(s)
	if s == "" {
		return
	}
	rem := maxQueryRunes - utf8.RuneCountInString(m.Query)
	if rem <= 0 {
		return
	}
	if utf8.RuneCountInString(s) > rem {
		s = takeRunes(s, rem)
	}
	m.Query += s
}

func takeRunes(s string, n int) string {
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}

// View renders the prompt on one row. A query wider than width shows its
// end, where typing happens, behind a leading "…".
func (m Model) View(width int) string {
	if !m.Active && m.Query == "" {
		return ""
	}
	label := "/" + m.Query
	if m.Active {
		label += "█"
	}
	if width > 1 && ansi.StringWidth(label) > width {
		label = "…" + ansi.TruncateLeft(label, ansi.StringWidth(label)-width+1, "")
	}
	return styles.Search().Width(width).Render(label)
}
