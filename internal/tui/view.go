package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/theme"
)

func (m *Model) colors() theme.Palette { return m.currentTheme().Palette(m.lightTerminal) }

// currentTheme is the theme in use, or the default one before any is loaded.
func (m *Model) currentTheme() theme.Theme {
	if m.theme < len(m.themes) {
		return m.themes[m.theme]
	}
	return theme.BuiltIn()[0]
}

// loadThemes reads the built-in themes and the user's, keeping the problems
// with the files left out to show in the theme manager.
func (m *Model) loadThemes() {
	m.themes = theme.BuiltIn()
	if m.themesDir == "" {
		m.themeProblems = nil
		return
	}
	own, problems := theme.Load(m.themesDir)
	m.themes = append(m.themes, own...)
	m.themeProblems = problems
}

// themeIndex finds a theme by name, ignoring case, or returns 0, the default.
func (m *Model) themeIndex(name string) int {
	for i, t := range m.themes {
		if strings.EqualFold(t.Name, name) {
			return i
		}
	}
	return 0
}

func (m *Model) View() tea.View {
	if m.launchFrame != 0 {
		return terminalView(components.Launch(m.colors(), m.launchFrame, m.width, m.height, AppName), false)
	}
	p := m.colors()
	if !m.fitsTerminal() {
		message := components.Clip(fmt.Sprintf("Enlarge the terminal to %d × %d.", minWidth, minHeight), m.width)
		return terminalView(message, false)
	}
	l := m.layout()
	session := ""
	if t := m.current(); t != nil {
		session = t.name
	}
	header := components.Header(p, m.width, AppName, session)
	content := lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(l.sidebar), " ", m.mainView(l))
	shortcuts, _, _ := m.footerShortcuts()
	screen := header + "\n" + content + "\n" + shortcuts
	toast := m.noticeLayer(l)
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
		// The cursor belongs to the live screen, so it hides while scrolled back.
		if pane := m.current().shell(); pane.screen != nil && pane.scroll == 0 {
			if cursor, visible := pane.screen.Cursor(); visible {
				v.Cursor = tea.NewCursor(l.main.Min.X+2+cursor.X, l.main.Min.Y+components.TerminalTabBarHeight+cursor.Y)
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

func (m *Model) sessionIcon(t *tab) string {
	switch {
	case t.conn != nil:
		return "●"
	case t.busy:
		return m.activityIcon()
	default:
		return "○"
	}
}

func (m *Model) sidebarView(rect image.Rectangle) string {
	items := make([]components.SidebarItem, len(m.tabs))
	for i, t := range m.tabs {
		items[i] = components.SidebarItem{Icon: m.sessionIcon(t), Name: t.name, Tunnel: t.tunnel != nil}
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
	case profilesOverlay:
		return m.profilesView(l.main)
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
		return components.FileEntry{Name: e.Name(), Dir: e.IsDir(), Regular: e.Type().IsRegular(), Metadata: l.metadata[i]}
	}
	return components.FilePane(p, rect, "Local", l.dir, len(l.entries), l.cursor, entry, status, m.focus == localPane)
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
		return components.FileEntry{Name: e.Name, Dir: e.IsDir(), Regular: e.IsFile(), Metadata: filelist.Remote(e)}
	}
	return components.FilePane(p, rect, "Remote", t.browser.dir, len(t.browser.entries), t.browser.cursor, entry, status, m.focus == remotePane)
}
