package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"

	"ssh-client/internal/tui/components"
)

var shortcutGroups = []components.ShortcutGroup{
	{Title: "SSH sessions", Bindings: []key.Binding{
		components.Shortcut("Tab / Shift+Tab", "Next / previous session"),
		components.Shortcut("[ / ]", "Previous / next session"),
		components.Shortcut("← / → / F6", "Move focus between connections and actions"),
		components.Shortcut("↑ ↓ / Enter", "Select / run action"),
		components.Shortcut("n / p", "New connection / saved servers"),
		components.Shortcut("s / f", "Open SSH terminal / open SFTP"),
		components.Shortcut("l", "Open or close TCP tunnel"),
		components.Shortcut("Ctrl+]", "Back to the session, keeping the shell open"),
		components.Shortcut("e / x", "Edit settings / disconnect"),
		components.Shortcut("Enter / Delete", "Open session / delete in the sidebar"),
	}},
	{Title: "SFTP", Bindings: []key.Binding{
		components.Shortcut("F6", "Switch focus"),
		components.Shortcut("1 / 2 / 3", "Connections / Local / Remote"),
		components.Shortcut("↑ ↓ / Enter", "Select / open"),
		components.Shortcut("← / g / r", "Parent folder / go to folder / refresh"),
		components.Shortcut("F5 / u / d", "Transfer / upload / download"),
		components.Shortcut("m / F2 / Delete", "Create folder / rename / delete"),
		components.Shortcut("Esc", "Back to the SSH session"),
	}},
	{Title: "Forms and lists", Bindings: []key.Binding{
		components.Shortcut("↑ ↓", "Change field; ↓ on the last one goes to the buttons"),
		components.Shortcut("Tab / Shift+Tab", "Move focus between fields and buttons"),
		components.Shortcut("← →", "Switch between buttons when one is focused"),
		components.Shortcut("Enter / Esc", "Submit / cancel the form"),
		components.Shortcut("Enter / Delete", "Connect / forget saved server"),
		components.Shortcut("Type / Esc", "Search saved servers / clear the search"),
		components.Shortcut("↑ ↓ / Esc", "Scroll the preview or help / close"),
		components.Shortcut("Space", "Check or uncheck Save password"),
		components.Shortcut("F1", "Open help while editing"),
		components.Shortcut("t / q", "Change theme / quit"),
	}},
}

// helpLegend explains the session icons of the sidebar.
const helpLegend = "● Connected   ⠋ Connecting   ○ Disconnected   ⇢ Tunnel active"

func (m *Model) openHelp() {
	v := viewport.New()
	v.SoftWrap = true
	m.help = &v
	m.resizeHelp()
}

func (m *Model) resizeHelp() {
	m.resizeViewport(m.help)
	m.help.SetContent(components.HelpText(m.colors(), shortcutGroups, helpLegend, m.dialogWidth()))
}
