package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/tui/theme"
)

var shortcutGroups = []struct {
	title    string
	bindings []key.Binding
}{
	{"SSH sessions", []key.Binding{
		shortcut("Tab / Shift+Tab", "Next / previous session"),
		shortcut("[ / ]", "Previous / next session"),
		shortcut("← / → / F6", "Move focus between connections and actions"),
		shortcut("↑ ↓ / Enter", "Select / run action"),
		shortcut("n / p", "New connection / saved servers"),
		shortcut("s / f", "Open SSH terminal / open SFTP"),
		shortcut("l", "Open or close TCP tunnel"),
		shortcut("Ctrl+]", "Back to the session, keeping the shell open"),
		shortcut("e / x", "Edit settings / disconnect"),
		shortcut("Enter / Delete", "Open session / delete in the sidebar"),
	}},
	{"SFTP", []key.Binding{
		shortcut("F6", "Switch focus"),
		shortcut("1 / 2 / 3", "Connections / Local / Remote"),
		shortcut("↑ ↓ / Enter", "Select / open"),
		shortcut("← / g / r", "Parent folder / go to folder / refresh"),
		shortcut("F5 / u / d", "Transfer / upload / download"),
		shortcut("m / F2 / Delete", "Create folder / rename / delete"),
		shortcut("Esc", "Back to the SSH session"),
	}},
	{"Forms and lists", []key.Binding{
		shortcut("↑ ↓", "Change field; ↓ on the last one goes to the buttons"),
		shortcut("Tab / Shift+Tab", "Move focus between fields and buttons"),
		shortcut("← →", "Switch between buttons when one is focused"),
		shortcut("Enter / Esc", "Submit / cancel the form"),
		shortcut("Enter / Delete", "Connect / forget saved server"),
		shortcut("Type / Esc", "Search saved servers / clear the search"),
		shortcut("↑ ↓ / Esc", "Scroll the preview or help / close"),
		shortcut("Space", "Check or uncheck Save password"),
		shortcut("F1", "Open help while editing"),
		shortcut("t / q", "Change theme / quit"),
	}},
}

var shortcutKeys = strings.NewReplacer(" / ", " ", "←", "left", "→", "right", "↑", "up", "↓", "down")

func shortcut(label, description string) key.Binding {
	keys := strings.Fields(shortcutKeys.Replace(strings.ToLower(label)))
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(label, description))
}

func helpText(p theme.Palette, width int) string {
	h := help.New()
	keyStyle := theme.Style(p.Accent).Bold(true)
	descStyle := theme.Style(p.Muted)
	h.Styles = help.Styles{FullKey: keyStyle, FullDesc: descStyle, ShortKey: keyStyle, ShortDesc: descStyle}

	var sections []string
	for _, group := range shortcutGroups {
		content := h.FullHelpView([][]key.Binding{group.bindings})
		if ansi.StringWidth(strings.SplitN(content, "\n", 2)[0]) > width {
			rows := make([]string, 0, len(group.bindings))
			for _, binding := range group.bindings {
				rows = append(rows, ansi.Wrap(h.ShortHelpView([]key.Binding{binding}), width, ""))
			}
			content = strings.Join(rows, "\n")
		}
		sections = append(sections, keyStyle.Render(group.title)+"\n"+content)
	}
	return strings.Join(sections, "\n\n") + "\n\n" +
		descStyle.Render("● Connected   ⠋ Connecting   ○ Disconnected   ⇢ Tunnel active")
}

func (m *Model) openHelp() {
	v := viewport.New()
	v.SoftWrap = true
	m.help = &v
	m.resizeHelp()
}

func (m *Model) resizeHelp() {
	m.resizeViewport(m.help)
	m.help.SetContent(helpText(m.colors(), m.dialogWidth()))
}
