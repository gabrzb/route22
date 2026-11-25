package tui

import (
	"errors"
	"image"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/components"
)

// minSplitWidth is the narrowest main pane that shows two terminals side by side.
const minSplitWidth = 60

// splitShown reports whether the session shows two terminals: the active one
// and t.other, on the side t.otherLeft says.
func (m *Model) splitShown(t *tab) bool {
	return t != nil && t.split && t.other < len(t.shells) && t.other != t.activeShell &&
		m.layout().main.Dx() >= minSplitWidth
}

// splitRects divides the main pane into a left and a right half.
func (m *Model) splitRects() (left, right image.Rectangle) {
	main := m.layout().main
	middle := main.Min.X + (main.Dx()-1)/2
	left, right = main, main
	left.Max.X, right.Min.X = middle, middle+1
	return left, right
}

// activeRect is where the terminal being typed into is drawn.
func (m *Model) activeRect(t *tab) image.Rectangle {
	if !m.splitShown(t) {
		return m.layout().main
	}
	left, right := m.splitRects()
	if t.otherLeft {
		return right
	}
	return left
}

// otherRect is where the other terminal of a split is drawn.
func (m *Model) otherRect(t *tab) image.Rectangle {
	left, right := m.splitRects()
	if t.otherLeft {
		return left
	}
	return right
}

func terminalSize(rect image.Rectangle) (width, height int) {
	return rect.Dx() - 4, rect.Dy() - 1 - components.TerminalTabBarHeight
}

// sizeFor is the size of pane's PTY: half the pane while it shows in a split.
func (m *Model) sizeFor(t *tab, pane *shellPane) (width, height int) {
	if m.splitShown(t) && (pane == t.shell() || pane == t.shells[t.other]) {
		return terminalSize(m.otherRect(t))
	}
	return terminalSize(m.layout().main)
}

// toggleSplit shows the next terminal beside the active one, opening one when
// there is no other, or goes back to a single terminal.
func (m *Model) toggleSplit(t *tab) tea.Cmd {
	if t.split {
		t.split = false
		m.resizeShells()
		return nil
	}
	if m.layout().main.Dx() < minSplitWidth {
		t.report("", errors.New("the window is too narrow for two terminals"))
		return nil
	}
	var cmd tea.Cmd
	if len(t.shells) < 2 {
		if len(t.shells) >= maxShells {
			return nil
		}
		cmd = m.addShell(t)
	}
	t.split, t.otherLeft = true, false
	t.other = (t.activeShell + 1) % len(t.shells)
	m.resizeShells()
	return cmd
}

// swapSplit types into the other terminal of the split.
func (m *Model) swapSplit(t *tab) {
	if m.splitShown(t) {
		t.activeShell, t.other = t.other, t.activeShell
		t.otherLeft = !t.otherLeft
		t.shell().unread = false
	}
}

// splitView draws both terminals of a split, each with the tab bar.
func (m *Model) splitView(t *tab) string {
	active := m.terminalView(t, t.shell(), m.activeRect(t), t.activeShell, m.shellFocused())
	other := m.terminalView(t, t.shells[t.other], m.otherRect(t), t.other, false)
	if t.otherLeft {
		return lipgloss.JoinHorizontal(lipgloss.Top, other, " ", active)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, active, " ", other)
}
