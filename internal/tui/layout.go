package tui

import (
	"image"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/components"
)

const minWidth, minHeight = 44, 16

func (m *Model) fitsTerminal() bool { return m.width >= minWidth && m.height >= minHeight }

type focusArea int

const (
	sessionPane focusArea = iota
	localPane
	remotePane
	shellFocus
	sessionActionsFocus
)

// sftpPanes are the areas F6 cycles through while SFTP is open.
var sftpPanes = []focusArea{sessionPane, localPane, remotePane}

type layout struct {
	sidebar, main, local, remote image.Rectangle
}

func (m *Model) layout() layout {
	const top = 2
	const bottom = 1 // the shortcut line
	height := max(12, m.height)
	width := max(36, m.width)
	side := min(30, max(15, width/4))
	l := layout{
		sidebar: image.Rect(0, top, side, height-bottom),
		main:    image.Rect(side+1, top, width, height-bottom),
	}
	if width >= 76 || l.main.Dy() < 12 {
		middle := l.main.Min.X + (l.main.Dx()-1)/2
		l.local = image.Rect(l.main.Min.X, top, middle, height-bottom)
		l.remote = image.Rect(middle+1, top, width, height-bottom)
	} else {
		middle := top + (l.main.Dy()-1)/2
		l.local = image.Rect(l.main.Min.X, top, width, middle)
		l.remote = image.Rect(l.main.Min.X, middle+1, width, height-bottom)
	}
	return l
}

func (m *Model) dialogWidth() int { return max(1, m.layout().main.Dx()-4) }

func moveCursor(key string, cursor, count, page int) (int, bool) {
	last := max(0, count-1)
	step := max(1, page)
	switch key {
	case "up", "k":
		return max(0, cursor-1), true
	case "down", "j":
		return min(last, cursor+1), true
	case "pgup":
		return max(0, cursor-step), true
	case "pgdown":
		return min(last, cursor+step), true
	case "home":
		return 0, true
	case "end":
		return last, true
	}
	return cursor, false
}

func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	if !m.fitsTerminal() {
		return nil
	}
	if m.remoteMouse(msg) {
		return nil
	}
	mouse := msg.Mouse()
	if _, click := msg.(tea.MouseClickMsg); click && mouse.Button != tea.MouseLeft {
		return nil
	}
	point := image.Pt(mouse.X, mouse.Y)
	l := m.layout()
	switch msg.(type) {
	case tea.MouseMotionMsg:
		m.extendSelection(point)
		return nil
	case tea.MouseReleaseMsg:
		return m.finishSelection()
	}
	var panel image.Rectangle
	var cursor *int
	count, first := 0, components.FileListTop
	switch {
	case point.In(l.sidebar):
		// "+ New" follows the last visible session, indented like the session labels.
		start, end := components.SidebarWindow(m.active, len(m.tabs), components.SidebarRows(l.sidebar))
		labelX := l.sidebar.Min.X + components.NewSessionIndent
		if _, click := msg.(tea.MouseClickMsg); click && len(m.tabs) > 0 &&
			point.Y == l.sidebar.Min.Y+components.ShortListTop+end-start &&
			point.X >= labelX && point.X < labelX+len(components.NewSessionLabel) {
			return m.key("n")
		}
		m.focus, panel, cursor, count, first = sessionPane, l.sidebar, &m.active, len(m.tabs), components.ShortListTop
	case m.current() != nil && m.current().showShell:
		if _, click := msg.(tea.MouseClickMsg); click && point.In(l.main) {
			shown := m.shellFocused() // the bar as drawn before this click
			m.focus = shellFocus
			if t := m.current(); m.splitShown(t) && point.In(m.otherRect(t)) {
				m.swapSplit(t) // a click on the other terminal types into it
				shown = false
			}
			if cell, ok := m.terminalCell(point); ok {
				return m.startSelection(cell)
			}
			return m.shellTabClick(m.activeRect(m.current()), point, shown)
		}
		if wheel, ok := msg.(tea.MouseWheelMsg); ok && point.In(l.main) {
			if pane := m.current().shell(); pane != nil {
				pane.clearSelection()
			}
			m.scrollWheel(wheel.Button == tea.MouseWheelUp)
		}
	case !m.browsing() && point.In(l.main):
		actions := m.sessionActions()
		rows := components.SessionActionRows(l.main)
		selected := m.selectedAction(actions)
		if _, ok := msg.(tea.MouseWheelMsg); ok {
			switch mouse.Button {
			case tea.MouseWheelUp:
				selected = max(0, selected-1)
			case tea.MouseWheelDown:
				selected = min(len(actions)-1, selected+1)
			}
			m.focus, m.actionKey = sessionActionsFocus, actions[selected].key
		}
		if _, ok := msg.(tea.MouseClickMsg); ok && point.X > l.main.Min.X && point.X < l.main.Max.X-1 {
			row := point.Y - l.main.Min.Y - components.SessionActionRow
			index := components.WindowStart(selected, rows) + row
			if row >= 0 && row < rows && index < len(actions) {
				return m.activateSessionAction(actions[index])
			}
		}
	case m.browsing() && point.In(l.local):
		m.focus, panel, cursor, count = localPane, l.local, &m.local.cursor, len(m.local.entries)
	case m.browsing() && point.In(l.remote):
		m.focus = remotePane
		if t := m.current(); t != nil {
			panel, cursor, count = l.remote, &t.browser.cursor, len(t.browser.entries)
		}
	}
	if count == 0 {
		return nil
	}
	rows := components.ListRows(panel, first)
	if panel == l.sidebar {
		rows = components.SidebarRows(panel)
	}
	line := point.Y - panel.Min.Y - first
	if _, ok := msg.(tea.MouseClickMsg); ok && line >= 0 && line < rows {
		index := components.WindowStart(*cursor, rows) + line
		if index < count {
			*cursor = index
		}
	}
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		switch mouse.Button {
		case tea.MouseWheelUp:
			*cursor = max(0, *cursor-3)
		case tea.MouseWheelDown:
			*cursor = min(count-1, *cursor+3)
		}
	}
	return nil
}
