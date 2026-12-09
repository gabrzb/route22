package tui

import (
	"fmt"
	"image"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
)

// doubleClick is the longest gap between the clicks of a double click.
const doubleClick = 400 * time.Millisecond

// terminalCell maps a screen point to a cell of the terminal shown, reporting
// false outside it, such as on the tab bar or the border.
func (m *Model) terminalCell(point image.Point) (image.Point, bool) {
	pane := m.current().shell()
	if pane == nil || pane.screen == nil {
		return image.Point{}, false
	}
	rect := m.activeRect(m.current())
	width, height := m.shellSize()
	cell := point.Sub(image.Pt(rect.Min.X+2, rect.Min.Y+components.TerminalTabBarHeight))
	return cell, cell.X >= 0 && cell.Y >= 0 && cell.X < width && cell.Y < height
}

// startSelection begins selecting at cell. A second click on the same cell
// soon after selects and copies the word under it.
func (m *Model) startSelection(cell image.Point) tea.Cmd {
	pane := m.current().shell()
	now := time.Now()
	double := now.Sub(m.lastClick) < doubleClick && cell == m.lastClickCell
	m.lastClick, m.lastClickCell = now, cell
	if double {
		word := pane.screen.WordAt(pane.scroll, cell)
		pane.selection, pane.selecting = &word, false
		m.lastClick = time.Time{} // a third click starts over
		return m.copySelection(pane)
	}
	pane.selection, pane.selecting = &terminal.Selection{Start: cell, End: cell}, true
	return nil
}

// extendSelection follows the mouse while its button is down, holding the
// end inside the terminal.
func (m *Model) extendSelection(point image.Point) {
	t := m.current()
	if t == nil || !t.showShell || !t.shell().dragging() {
		return
	}
	cell, _ := m.terminalCell(point)
	width, height := m.shellSize()
	t.shell().selection.End = image.Pt(max(0, min(cell.X, width-1)), max(0, min(cell.Y, height-1)))
}

// finishSelection copies what was selected when the button is released. A
// click without dragging selects nothing.
func (m *Model) finishSelection() tea.Cmd {
	t := m.current()
	if t == nil || !t.showShell || !t.shell().dragging() {
		return nil
	}
	pane := t.shell()
	pane.selecting = false
	if pane.selection.Start == pane.selection.End {
		pane.clearSelection()
		return nil
	}
	return m.copySelection(pane)
}

// dragging reports whether the mouse button is down on a selection being made.
func (p *shellPane) dragging() bool {
	return p != nil && p.selecting && p.selection != nil
}

// clearSelection drops the selection and ends a drag still under way, whose
// next motion would otherwise extend a selection that is gone.
func (p *shellPane) clearSelection() {
	p.selection, p.selecting = nil, false
}

// copySelection sends the selected text to the local clipboard with OSC 52,
// which also works through tmux and nested SSH sessions.
func (m *Model) copySelection(pane *shellPane) tea.Cmd {
	text := pane.screen.Text(pane.scroll, *pane.selection)
	if text == "" {
		return nil
	}
	m.settingsNotice = newNotice(fmt.Sprintf("Copied %d characters", utf8.RuneCountInString(text)), nil)
	return tea.SetClipboard(text)
}
