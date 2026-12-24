package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"

	"github.com/gabrzb/route22/internal/tui/components"
)

var shortcutGroups = []components.ShortcutGroup{
	{Title: "Sessions", Bindings: []key.Binding{
		components.Shortcut("Tab / Shift+Tab", "Next / previous session"),
		components.Shortcut("[ / ]", "Previous / next session"),
		components.Shortcut("← / → / F6", "Move focus between connections and actions"),
		components.Shortcut("↑ ↓ / Enter", "Select / run action"),
		components.Shortcut("n / p", "New connection / saved servers"),
		components.Shortcut("s / f", "Open SSH terminal / open SFTP"),
		components.Shortcut("c", "Open another terminal"),
		components.Shortcut("l", "Tunnels: Enter opens or closes, Ctrl+N new, Ctrl+E edit or save, Ctrl+O open once, Delete"),
		components.Shortcut("Ctrl+] Esc", "Back to the session, keeping the terminals open"),
		components.Shortcut("e / x", "Edit settings / disconnect"),
		components.Shortcut("Enter / Delete", "Open session / delete in the sidebar"),
	}},
	{Title: "Terminals", Bindings: []key.Binding{
		components.Shortcut("Ctrl+] c", "Open another terminal on the session"),
		components.Shortcut("Ctrl+] n / p", "Next / previous terminal (also ← →)"),
		components.Shortcut("Ctrl+] 1-9", "Go to a terminal by its number"),
		components.Shortcut("Ctrl+] x", "Close the terminal, after confirming"),
		components.Shortcut("Ctrl+] [", "Scroll back with ↑ ↓ PgUp PgDn Home; End or Esc returns"),
		components.Shortcut("Ctrl+] /", "Search the history; n / N go to older / newer matches"),
		components.Shortcut("Ctrl+] s", "Snippets: Enter runs a saved command, Tab types it; Ctrl+N new, Ctrl+E edit, Delete"),
		components.Shortcut("Ctrl+] l", "Start or stop logging the terminal to a file"),
		components.Shortcut("Ctrl+] b", "Broadcast: type into every open terminal at once"),
		components.Shortcut("Ctrl+] Ctrl+L", "Lock the app, once a lock password is set in the preferences"),
		components.Shortcut("Ctrl+] | / o", "Show two terminals side by side / type into the other one"),
		components.Shortcut("Shift+drag", "Select text in programs that use the mouse"),
		components.Shortcut("Wheel", "Scroll back through the terminal's history"),
		components.Shortcut("Drag / double click", "Copy the selected text / a word"),
		components.Shortcut("Ctrl+] Ctrl+]", "Send Ctrl+] to the remote program"),
		components.Shortcut("Click", "Switch tabs, or open a terminal with +"),
	}},
	{Title: "SFTP", Bindings: []key.Binding{
		components.Shortcut("F6", "Switch focus"),
		components.Shortcut("1 / 2 / 3", "Connections / Local / Remote"),
		components.Shortcut("↑ ↓ / Enter", "Select / open"),
		components.Shortcut("← Backspace / g / r", "Parent folder / go to folder / refresh"),
		components.Shortcut("F5 / u / d", "Transfer / upload / download; while one runs, up to 5 wait in line"),
		components.Shortcut("Ctrl+X", "Cancel the transfer running, after confirming"),
		components.Shortcut("m / F2 / Delete", "Create folder / rename / delete, folders with what is in them"),
		components.Shortcut("Space", "Mark items to download, upload or delete them together"),
		components.Shortcut("a", "Change the permissions of a remote item"),
		components.Shortcut("E", "Edit a remote file locally; changes upload when the editor closes"),
		components.Shortcut("/ / S / .", "Filter by name / sort by name, size or date / hide dotfiles"),
		components.Shortcut("Esc", "Back to the session"),
	}},
	{Title: "Forms and lists", Bindings: []key.Binding{
		components.Shortcut("↑ ↓", "Change field; ↓ on the last one goes to the buttons"),
		components.Shortcut("PgUp PgDn / Home End", "Move a page / to the first or last item of a list"),
		components.Shortcut("j / k", "Same as ↓ / ↑ in the sidebar, the actions and the file panes"),
		components.Shortcut("Tab / Shift+Tab", "Move focus between fields and buttons"),
		components.Shortcut("← →", "Switch between buttons when one is focused"),
		components.Shortcut("Enter / Esc", "Submit / cancel the form"),
		components.Shortcut("Enter / Delete", "Connect / forget saved server"),
		components.Shortcut("Type / Esc", "Search saved servers / clear the search"),
		components.Shortcut("Ctrl+O", "Saved servers: import the hosts of ~/.ssh/config"),
		components.Shortcut("↑ ↓ / Esc q", "Scroll the preview or help / close"),
		components.Shortcut("Space", "Check or uncheck Save password"),
		components.Shortcut("F1", "Open help while editing"),
		components.Shortcut("t / o / q", "Themes / preferences / quit, after confirming"),
		components.Shortcut("Ctrl+C", "Quit at once, without confirming"),
		components.Shortcut("K", "Known hosts: search and forget saved server keys"),
		components.Shortcut("Ctrl+L", "Lock the app, once a lock password is set in the preferences"),
	}},
	{Title: "Themes", Bindings: []key.Binding{
		components.Shortcut("↑ ↓", "Preview the theme on the whole screen"),
		components.Shortcut("Enter / Esc", "Use the theme / go back to the one in use"),
		components.Shortcut("n", "New theme, copying the selected one"),
		components.Shortcut("e", "Edit the theme, or a copy of a built-in one"),
		components.Shortcut("r / Delete", "Rename / delete one of your themes"),
		components.Shortcut("Enter / Backspace Delete", "Editor: change a color / inherit it again"),
		components.Shortcut("s / Esc", "Editor: save / back, after confirming changes"),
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
