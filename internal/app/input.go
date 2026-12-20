package app

import (
	"fmt"
	"log/slog"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/actions"
	"github.com/tensleyconsulting/seiner/internal/ui/messages"
	"github.com/tensleyconsulting/seiner/internal/ui/resources"
)

// maxClipboardBytes caps raw OSC 52 clipboard payloads. Many terminals and
// tmux drop or stall on sequences past ~100 KiB (~75 KiB raw after base64).
const maxClipboardBytes = 64 << 10

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if !m.intro.Done() {
		// Any key skips the intro; ctrl+c still quits outright.
		if key.Matches(msg, m.keys.ForceQuit) {
			cmd := m.quit()
			return m, cmd
		}
		slog.Debug("intro skipped")
		m.intro.Skip()
		return m, nil
	}
	if m.showCopy {
		return m.handleCopyKey(msg)
	}
	if m.showFollow {
		return m.handleFollowKey(msg)
	}
	if m.showHelp {
		// Any key closes help; ctrl+c still quits outright.
		if key.Matches(msg, m.keys.ForceQuit) {
			cmd := m.quit()
			return m, cmd
		}
		m.showHelp = false
		return m, nil
	}

	if m.search.Active {
		prev := m.search.Query
		if m.search.Handle(msg) {
			changed := m.search.Query != prev
			if changed {
				m.outline.clearSearchOverrides()
			}
			m.rebuildOutline()
			if changed {
				m.selectFirstMatch()
			}
			m.syncLayout()
			return m, nil
		}
	}

	switch {
	case key.Matches(msg, m.keys.Quit), key.Matches(msg, m.keys.ForceQuit):
		cmd := m.quit()
		return m, cmd
	case key.Matches(msg, m.keys.Help):
		m.showHelp = true
		return m, nil
	case key.Matches(msg, m.keys.Search):
		m.search.Activate()
		m.syncLayout()
		return m, nil
	case key.Matches(msg, m.keys.Refresh):
		if m.needsReopen() {
			cmd := m.reopenCmd()
			return m, cmd
		}
		m.status.SetFlash("loading…")
		cmd := m.refresh()
		m.rebuildOutline()
		resend := m.scheduleResend(resendRefresh)
		return m, tea.Batch(cmd, resend)
	case key.Matches(msg, m.keys.Copy):
		return m.openCopy()
	case key.Matches(msg, m.keys.Open):
		return m.copyConsoleURL()
	case key.Matches(msg, m.keys.Follow):
		return m.openFollow()
	case key.Matches(msg, m.keys.JumpBack):
		return m.jumpBack()
	case key.Matches(msg, m.keys.View):
		if m.focus != PaneNav {
			return m, nil
		}
		return m.chooseView(-1)
	case key.Matches(msg, m.keys.Messages):
		m.showMessages = !m.showMessages
		m.syncLayout()
		if m.showMessages && m.paneLayout().msgH == 0 {
			m.status.SetFlash("window too short for messages")
		}
		return m, nil
	case key.Matches(msg, m.keys.Details):
		if _, ok := m.selectedResource(); !ok {
			m.status.SetFlash("select a resource")
			return m, nil
		}
		m.focus = PaneDetail
		m.syncLayout()
		return m, nil
	case key.Matches(msg, m.keys.Back):
		if m.search.Query != "" {
			m.search.Deactivate(true)
			m.outline.clearSearchOverrides()
			m.rebuildOutline()
			m.syncLayout()
			return m, nil
		}
		if m.focus != PaneNav {
			m.focus = PaneNav
			m.syncLayout()
			return m, nil
		}
		if row, ok := m.nav.SelectedRow(); ok {
			if row.Kind == resources.RowFacet || row.Depth > 0 || row.Expanded || m.outline.showFacets[row.Resource.ID] {
				return m.collapseOutline()
			}
		}
		return m, nil
	case key.Matches(msg, m.keys.Left):
		m.moveFocus(-1)
		m.syncLayout()
		m.syncDetails()
		return m, nil
	case key.Matches(msg, m.keys.Right):
		m.moveFocus(1)
		m.syncLayout()
		m.syncDetails()
		return m, nil
	case key.Matches(msg, m.keys.Select):
		if m.focus == PaneNav {
			return m.toggleOutline()
		}
		if m.focus == PaneDetail {
			return m.expandFromDetails()
		}
		return m, nil
	case key.Matches(msg, m.keys.Top):
		m.moveCursor(0, true, false)
		return m, nil
	case key.Matches(msg, m.keys.Bottom):
		m.moveCursor(0, false, true)
		return m, nil
	case key.Matches(msg, m.keys.PageUp):
		m.movePage(-1)
		return m, nil
	case key.Matches(msg, m.keys.PageDown):
		m.movePage(1)
		return m, nil
	case key.Matches(msg, m.keys.NextFacet):
		if m.focus == PaneDetail {
			m.details.CycleFacet()
		}
		return m, nil
	case key.Matches(msg, m.keys.Up):
		m.moveCursor(-1, false, false)
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.moveCursor(1, false, false)
		return m, nil
	}
	return m, nil
}

func (m Model) selectedResource() (model.Resource, bool) {
	return m.nav.Selected()
}

func (m Model) openCopy() (Model, tea.Cmd) {
	r, ok := m.selectedResource()
	if !ok {
		m.status.SetFlash("select a resource")
		return m, nil
	}
	m.copyRes = r
	m.copyMenu = actions.NewCopy(r, m.keys)
	m.showCopy = true
	return m, nil
}

func (m Model) copyConsoleURL() (Model, tea.Cmd) {
	r, ok := m.selectedResource()
	if !ok {
		m.status.SetFlash("select a resource")
		return m, nil
	}
	return m.copyToClipboard("console URL", r.ConsoleURL(), r.ID)
}

func (m Model) handleCopyKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.ForceQuit):
		cmd := m.quit()
		return m, cmd
	case key.Matches(msg, m.keys.Back), key.Matches(msg, m.keys.Quit), key.Matches(msg, m.keys.Copy):
		m.showCopy = false
		return m, nil
	case key.Matches(msg, m.keys.Select):
		return m.confirmCopy()
	case key.Matches(msg, m.keys.Top):
		m.copyMenu.GoTop()
		return m, nil
	case key.Matches(msg, m.keys.Bottom):
		m.copyMenu.GoBottom()
		return m, nil
	case key.Matches(msg, m.keys.Up):
		m.copyMenu.Move(-1)
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.copyMenu.Move(1)
		return m, nil
	case key.Matches(msg, m.keys.PageUp):
		m.copyMenu.Move(-8)
		return m, nil
	case key.Matches(msg, m.keys.PageDown):
		m.copyMenu.Move(8)
		return m, nil
	}
	return m, nil
}

func (m Model) handleFollowKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.ForceQuit):
		cmd := m.quit()
		return m, cmd
	case key.Matches(msg, m.keys.Back), key.Matches(msg, m.keys.Quit), key.Matches(msg, m.keys.Follow):
		m.showFollow = false
		return m, nil
	case key.Matches(msg, m.keys.Select):
		return m.confirmFollow()
	case key.Matches(msg, m.keys.Top):
		m.followMenu.GoTop()
		return m, nil
	case key.Matches(msg, m.keys.Bottom):
		m.followMenu.GoBottom()
		return m, nil
	case key.Matches(msg, m.keys.Up):
		m.followMenu.Move(-1)
		return m, nil
	case key.Matches(msg, m.keys.Down):
		m.followMenu.Move(1)
		return m, nil
	case key.Matches(msg, m.keys.PageUp):
		m.followMenu.Move(-8)
		return m, nil
	case key.Matches(msg, m.keys.PageDown):
		m.followMenu.Move(8)
		return m, nil
	}
	return m, nil
}

func (m Model) confirmCopy() (Model, tea.Cmd) {
	m.showCopy = false
	target := m.copyMenu.Selected()
	label := actions.Label(m.copyRes, target)
	text, err := actions.Payload(m.copyRes, target)
	if err != nil {
		m.status.SetFlash("copy failed")
		m.logf(messages.Error, "Copy %s failed: %v", label, err)
		slog.Warn("copy failed", "target", label, "err", err)
		return m, nil
	}
	return m.copyToClipboard(label, text, m.copyRes.ID)
}

func (m Model) copyToClipboard(label, text, resourceID string) (Model, tea.Cmd) {
	if len(text) > maxClipboardBytes {
		m.status.SetFlash(fmt.Sprintf("%s too large to copy (%d KiB > %d KiB limit)", label, (len(text)+1023)/1024, maxClipboardBytes/1024))
		slog.Warn("copy skipped: exceeds clipboard limit", "target", label, "bytes", len(text), "limit", maxClipboardBytes, "resource", resourceID)
		return m, nil
	}
	m.status.SetFlash("copied " + label)
	slog.Info("copied", "target", label, "bytes", len(text), "resource", resourceID)
	return m, tea.SetClipboard(text)
}

func (m *Model) moveFocus(delta int) {
	next := int(m.focus) + delta
	if next < int(PaneNav) {
		next = int(PaneNav)
	}
	last := PaneDetail
	if m.paneLayout().msgH > 0 {
		last = PaneMessages
	}
	if next > int(last) {
		next = int(last)
	}
	m.focus = Pane(next)
}

func (m *Model) moveCursor(delta int, top, bottom bool) {
	switch m.focus {
	case PaneNav:
		switch {
		case top:
			m.nav.GoTop()
		case bottom:
			m.nav.GoBottom()
		default:
			m.nav.Move(delta)
		}
		m.syncDetails()
	case PaneDetail:
		if m.details.CanScroll() {
			switch {
			case top:
				m.details.GoTop()
			case bottom:
				m.details.GoBottom()
			default:
				m.details.Scroll(delta)
			}
			return
		}
		switch {
		case top:
			m.details.GoFacetTop()
		case bottom:
			m.details.GoFacetBottom()
		default:
			m.details.MoveFacet(delta)
		}
	case PaneMessages:
		switch {
		case top:
			m.messages.GoTop()
		case bottom:
			m.messages.GoBottom()
		default:
			m.messages.Scroll(delta)
		}
	}
}

func (m *Model) movePage(delta int) {
	switch m.focus {
	case PaneNav:
		m.nav.MovePage(delta)
		m.syncDetails()
	case PaneDetail:
		m.details.ScrollPage(delta)
	case PaneMessages:
		m.messages.ScrollPage(delta)
	}
}
