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

// Target is a copy-able field of the selected resource. Targets from
// targetCopies on are the resource's own Copies, in order.
type Target int

const (
	TargetName Target = iota
	TargetID
	TargetJSON
	targetCopies
)

// Targets lists r's copy targets: name, ID, JSON, r.Copies, then r.Fields.
func Targets(r model.Resource) []Target {
	out := []Target{TargetName, TargetID, TargetJSON}
	for i := range r.Copies {
		out = append(out, targetCopies+Target(i))
	}
	base := targetCopies + Target(len(r.Copies))
	for i := range copyFields(r) {
		out = append(out, base+Target(i))
	}
	return out
}

func copyFields(r model.Resource) []model.Field {
	var out []model.Field
	for _, f := range r.Fields {
		if f.Key != "" && f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

// extra returns r's Copy for t, if t is one of r.Copies.
func extra(r model.Resource, t Target) (model.Copy, bool) {
	i := int(t - targetCopies)
	if i < 0 || i >= len(r.Copies) {
		return model.Copy{}, false
	}
	return r.Copies[i], true
}

// field returns r's Field for t, if t is one of r.Fields.
func field(r model.Resource, t Target) (model.Field, bool) {
	fields := copyFields(r)
	i := int(t - targetCopies - Target(len(r.Copies)))
	if i < 0 || i >= len(fields) {
		return model.Field{}, false
	}
	return fields[i], true
}

// Label is the short name the status flash uses ("copied id").
func Label(r model.Resource, t Target) string {
	switch t {
	case TargetName:
		return "name"
	case TargetID:
		return "id"
	case TargetJSON:
		return "json"
	}
	if c, ok := extra(r, t); ok {
		return c.Label
	}
	if f, ok := field(r, t); ok {
		return f.Key
	}
	return "value"
}

// Title is the overlay's row label.
func Title(r model.Resource, t Target) string {
	switch t {
	case TargetName:
		return "Name"
	case TargetID:
		return "ID"
	case TargetJSON:
		return "JSON"
	}
	if c, ok := extra(r, t); ok {
		return c.Title
	}
	if f, ok := field(r, t); ok {
		return f.Key
	}
	return Label(r, t)
}

// Payload returns clipboard text for the target.
func Payload(r model.Resource, t Target) (string, error) {
	switch t {
	case TargetName:
		return r.Name, nil
	case TargetID:
		return r.ID, nil
	case TargetJSON:
		return r.JSON()
	}
	if c, ok := extra(r, t); ok {
		return c.Text, nil
	}
	if f, ok := field(r, t); ok {
		return f.Value, nil
	}
	return r.Name, nil
}

type copyRow struct {
	target  Target
	title   string
	preview string
	isField bool
}

// CopyModel is the centered copy-target overlay.
type CopyModel struct {
	targets []Target
	rows    []copyRow
	cursor  int
	keys    keys.Map
}

// NewCopy opens the overlay on r's targets.
func NewCopy(r model.Resource, km keys.Map) CopyModel {
	targets := Targets(r)
	return CopyModel{
		targets: targets,
		rows:    buildCopyRows(r, targets),
		keys:    km,
	}
}

func buildCopyRows(r model.Resource, targets []Target) []copyRow {
	rows := make([]copyRow, len(targets))
	fieldStart := targetCopies + Target(len(r.Copies))
	for i, t := range targets {
		preview, err := Payload(r, t)
		if err != nil {
			preview = "(error)"
		} else {
			preview = firstLine(preview)
		}
		rows[i] = copyRow{
			target:  t,
			title:   Title(r, t),
			preview: preview,
			isField: t >= fieldStart,
		}
	}
	return rows
}

func (m CopyModel) Selected() Target {
	if m.cursor < 0 || m.cursor >= len(m.targets) {
		return TargetName
	}
	return m.targets[m.cursor]
}

func (m *CopyModel) Move(delta int) {
	m.cursor += delta
	if m.cursor >= len(m.targets) {
		m.cursor = len(m.targets) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m *CopyModel) GoTop()    { m.cursor = 0 }
func (m *CopyModel) GoBottom() { m.cursor = max(0, len(m.targets)-1) }

// View renders a centered overlay listing copy targets.
func (m CopyModel) View(width, height int, r model.Resource) string {
	rows := m.rows
	if len(rows) != len(m.targets) {
		rows = buildCopyRows(r, m.targets)
	}
	innerW := min(64, max(36, width-8))
	contentW := max(16, innerW-6) // box border (2) and padding (4)
	titleW := 0
	for _, row := range rows {
		titleW = max(titleW, lipgloss.Width(row.title))
	}
	titleW = min(titleW, max(12, contentW/3))
	// A row is the cursor (2), the title, and two spaces before the preview.
	previewW := max(8, contentW-2-titleW-2)

	var b strings.Builder
	b.WriteString(styles.TitleStyle().Render("Copy"))
	b.WriteString("\n")
	hint := m.keys.Select.Help().Key + " copy   " + m.keys.Back.Help().Key + " cancel"
	b.WriteString(styles.MutedStyle().Render(hint))
	b.WriteString("\n\n")

	maxRows := max(3, height-12)
	start := 0
	if len(rows) > maxRows {
		start = min(max(0, m.cursor-maxRows/2), len(rows)-maxRows)
	}
	end := min(len(rows), start+maxRows)

	shownFields := false
	for i := start; i < end; i++ {
		row := rows[i]
		if row.isField && !shownFields {
			shownFields = true
			if i > start {
				b.WriteString("\n")
			}
			label := "Fields"
			rule := strings.Repeat("─", max(0, contentW-lipgloss.Width(label)-1))
			b.WriteString(styles.MutedStyle().Render(label + " " + rule))
			b.WriteString("\n")
		}
		title := text.Truncate(row.title, titleW)
		pad := strings.Repeat(" ", max(0, titleW-lipgloss.Width(title)))
		line := fmt.Sprintf("%s%s  %s", title, pad, text.Truncate(row.preview, previewW))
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

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
