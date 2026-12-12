package actions

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/keys"
	"github.com/tensleyconsulting/seiner/internal/ui/styles"
	"github.com/tensleyconsulting/seiner/internal/ui/text"
)

// FollowModel is the centered overlay listing jumpable resource references
// extracted from the selected resource.
type FollowModel struct {
	refs   []model.Ref
	cursor int
	keys   keys.Map
}

// NewFollow opens the overlay on refs.
func NewFollow(refs []model.Ref, km keys.Map) FollowModel {
	return FollowModel{
		refs: refs,
		keys: km,
	}
}

func (m FollowModel) Selected() (model.Ref, bool) {
	if m.cursor < 0 || m.cursor >= len(m.refs) {
		return model.Ref{}, false
	}
	return m.refs[m.cursor], true
}

func (m *FollowModel) Move(delta int) {
	if len(m.refs) == 0 {
		return
	}
	m.cursor = min(max(m.cursor+delta, 0), len(m.refs)-1)
}

func (m *FollowModel) GoTop()    { m.cursor = 0 }
func (m *FollowModel) GoBottom() { m.cursor = max(0, len(m.refs)-1) }

// View renders a centered overlay listing jumpable references.
func (m FollowModel) View(width, height int) string {
	innerW := min(68, max(36, width-8))
	fieldW := 0
	for _, ref := range m.refs {
		fieldW = max(fieldW, lipgloss.Width(ref.Field))
	}
	fieldW = min(fieldW, max(8, innerW/3))
	// Box width includes border (2) and padding (4); row has cursor (2),
	// field label, and "  → " (4).
	targetW := max(8, innerW-6-2-fieldW-4)

	var b strings.Builder
	b.WriteString(styles.TitleStyle().Render("Follow reference"))
	b.WriteString("\n")
	hint := m.keys.Select.Help().Key + " jump   " + m.keys.Back.Help().Key + " cancel"
	b.WriteString(styles.MutedStyle().Render(hint))
	b.WriteString("\n\n")

	// Show a sliding window when there are more references than fit vertically.
	maxRows := max(3, height-10)
	start := 0
	if len(m.refs) > maxRows {
		start = min(max(0, m.cursor-maxRows/2), len(m.refs)-maxRows)
	}
	end := min(len(m.refs), start+maxRows)

	for i := start; i < end; i++ {
		ref := m.refs[i]
		label := text.Truncate(ref.Field, fieldW)
		pad := strings.Repeat(" ", max(0, fieldW-lipgloss.Width(label)))
		target := ref.Name
		if ref.Service != "" {
			target += " (" + ref.Service.Label() + ")"
		}
		line := fmt.Sprintf("%s%s  → %s", label, pad, text.Truncate(target, targetW))
		cursor := "  "
		if i == m.cursor {
			cursor = styles.Cursor().Render("> ")
			line = styles.SelectedRow().Render(line)
		}
		b.WriteString(cursor)
		b.WriteString(line)
		b.WriteString("\n")
	}

	box := styles.HelpBox().Width(innerW).Render(strings.TrimRight(b.String(), "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
