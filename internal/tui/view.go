package tui

import (
	"fmt"
	"image"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// colors is the palette of the theme in use, or of the one being edited,
// which the whole screen previews.
func (m *Model) colors() theme.Palette {
	if m.themeEditor != nil {
		return m.themeEditor.draft.Palette(m.lightTerminal)
	}
	return m.currentTheme().Palette(m.lightTerminal)
}

func (m *Model) View() tea.View {
	v := m.screen()
	v.WindowTitle = m.windowTitle()
	v.ProgressBar = m.terminalProgress(time.Now())
	return v
}

// windowTitle names the current session for the terminal's tab, except while
// locked, when the screen hides which servers are open.
func (m *Model) windowTitle() string {
	t := m.current()
	if m.locked || t == nil {
		return AppName
	}
	return components.SafeLine(t.name) + " · " + AppName
}

func (m *Model) screen() tea.View {
	if m.locked {
		return terminalView(m.lockView(), false)
	}
	if m.launchFrame != 0 {
		return terminalView(components.Launch(m.colors(), m.lightTerminal, m.launchFrame, m.width, m.height, AppName), false)
	}
	p := m.colors()
	if !m.fitsTerminal() {
		message := components.Clip(fmt.Sprintf("Enlarge the terminal to %d × %d.", minWidth, minHeight), m.width)
		return terminalView(message, false)
	}
	l := m.layout()
	header := components.Header(p, m.width, AppName)
	content := lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(l.sidebar), " ", m.mainView(l))
	shortcuts, _, _ := m.footerShortcuts()
	screen := header + "\n" + content + "\n" + shortcuts
	toast := m.toastLayer(l, time.Now())
	modal := m.topOverlay() == formOverlay
	if toast != nil || modal {
		canvas := lipgloss.NewCanvas(m.width, m.height).Compose(lipgloss.NewLayer(screen))
		if toast != nil {
			canvas.Compose(lipgloss.NewCompositor(toast))
		}
		if modal {
			canvas.Compose(m.modal(l))
		}
		screen = canvas.Render()
	}
	v := terminalView(screen, true)
	if m.shellFocused() {
		// A program that tracks every motion, such as a mouse-driven menu, needs all of it.
		if pane := m.current().shell(); pane.screen != nil && pane.screen.Mouse() == terminal.MouseMotion {
			v.MouseMode = tea.MouseModeAllMotion
		}
		// The cursor belongs to the live screen, so it hides while scrolled back.
		if pane := m.current().shell(); pane.screen != nil && pane.scroll == 0 {
			if cursor, visible := pane.screen.Cursor(); visible {
				rect := m.activeRect(m.current())
				v.Cursor = tea.NewCursor(rect.Min.X+2+cursor.X, rect.Min.Y+components.TerminalTabBarHeight+cursor.Y)
			}
		}
	}
	return v
}

func terminalView(content string, mouse bool) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	if mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func (m *Model) activityIcon() string {
	if m.activity != nil {
		return m.activity.View()
	}
	return "◌"
}

func (t *tab) state() components.SessionState {
	switch {
	case t.conn != nil:
		return components.Connected
	case t.busy:
		return components.Connecting
	}
	return components.Disconnected
}

func (m *Model) sessionIcon(t *tab) string {
	switch t.state() {
	case components.Connected:
		return "●"
	case components.Connecting:
		return m.activityIcon()
	}
	return "○"
}

func (m *Model) sidebarView(rect image.Rectangle) string {
	items := make([]components.SidebarItem, len(m.tabs))
	for i, t := range m.tabs {
		items[i] = components.SidebarItem{Icon: m.sessionIcon(t), State: t.state(), Name: t.name, Tunnel: len(t.tunnels) > 0}
	}
	return components.Sidebar(m.colors(), rect, items, m.active, m.focus == sessionPane && !m.hasOverlay())
}

func (m *Model) mainView(l layout) string {
	p := m.colors()
	switch m.paneOverlay() {
	case helpOverlay:
		return components.ScrollPane(p, l.main, "Shortcuts", m.help, m.dialogWidth())
	case previewOverlay:
		return components.ScrollPane(p, l.main, components.SafeLine(m.title), m.preview, m.dialogWidth())
	case themeEditorOverlay:
		return m.themeEditorView(l.main)
	case themesOverlay:
		return m.themesView(l.main)
	case profilesOverlay:
		return m.profilesView(l.main)
	case snippetsOverlay:
		return m.snippetsView(l.main)
	case tunnelsOverlay:
		return m.tunnelListView(l.main)
	case knownHostsOverlay:
		return m.knownHostsView(l.main)
	}
	if t := m.current(); t != nil && t.showShell {
		return m.shellView(t, l.main)
	}
	if !m.browsing() {
		return m.sessionView(l.main)
	}
	local := m.localView(l.local)
	remote := m.remoteView(l.remote)
	if l.local.Min.Y == l.remote.Min.Y {
		return lipgloss.JoinHorizontal(lipgloss.Top, local, " ", remote)
	}
	return lipgloss.JoinVertical(lipgloss.Left, local, "", remote)
}

func (m *Model) localView(rect image.Rectangle) string {
	p := m.colors()
	l := m.local
	status := ""
	if len(l.entries) == 0 {
		switch {
		case l.busy:
			status = components.Loading(m.activityIcon())
		case l.dir != "":
			status = components.Placeholder(p, "Empty folder")
		case l.notice.failed:
			status = components.Placeholder(p, "Folder unavailable")
		}
	}
	entry := func(i int) components.FileEntry {
		e := l.entries[i]
		return components.FileEntry{Name: e.Name(), Dir: e.IsDir(), Regular: e.Type().IsRegular(), Metadata: l.metadata[i], Marked: l.marked[e.Name()]}
	}
	return components.FilePane(p, rect, "Local"+l.view.Describe(), l.dir, len(l.entries), l.cursor, entry, status, m.focus == localPane)
}

func (m *Model) remoteView(rect image.Rectangle) string {
	p := m.colors()
	t := m.current()
	status := ""
	switch {
	case t.busy && t.browser.dir == "":
		status = components.Loading(m.activityIcon())
	case t.browser.dir == "":
		status = components.Placeholder(p, "Folder unavailable")
	case len(t.browser.entries) == 0:
		status = components.Placeholder(p, "Empty folder")
	}
	entry := func(i int) components.FileEntry {
		e := t.browser.entries[i]
		return components.FileEntry{Name: e.Name, Dir: e.IsDir(), Regular: e.IsFile(), Metadata: filelist.Remote(e), Marked: t.browser.marked[e.Name]}
	}
	return components.FilePane(p, rect, "Remote"+t.browser.view.Describe(), t.browser.dir, len(t.browser.entries), t.browser.cursor, entry, status, m.focus == remotePane)
}
