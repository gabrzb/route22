package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/tui/theme"
)

var (
	moveSelection = shortcut("↑ ↓", "Select")
	parentFolder  = shortcut("←", "Parent folder")
	nextPane      = shortcut("F6", "Switch pane")
	scrollContent = shortcut("↑ ↓", "Scroll")
	back          = shortcut("Esc", "Back")
)

func (m *Model) footerBindings() ([]key.Binding, string) {
	switch {
	case m.help != nil:
		return []key.Binding{scrollContent, back}, ""
	case m.form != nil && m.form.IsConfirmation():
		return []key.Binding{shortcut("← →", "Choose"), shortcut("Enter", "OK"), shortcut("Esc", "Cancel")}, "F1"
	case m.form != nil && m.form.CheckboxFocused():
		return []key.Binding{shortcut("Space", "Toggle"), shortcut("Tab", "Move focus"), shortcut("Enter", "OK"), shortcut("Esc", "Cancel")}, "F1"
	case m.form != nil:
		return []key.Binding{shortcut("Tab", "Move focus"), shortcut("Enter", "OK"), shortcut("Esc", "Cancel")}, "F1"
	case m.preview != nil:
		return []key.Binding{scrollContent, back}, "?"
	case m.showProfiles:
		return []key.Binding{moveSelection, shortcut("Enter", "Connect"), shortcut("Esc", "Clear/Back"), shortcut("Delete", "Forget")}, "?"
	case m.shellFocused():
		return []key.Binding{shortcut("Ctrl+]", "Back to session")}, ""
	}

	switch {
	case m.focus == sessionActionsFocus:
		return []key.Binding{moveSelection, shortcut("Enter", "Run"), shortcut("←", "Connections")}, "?"
	case m.browsing() && m.focus == localPane:
		return []key.Binding{moveSelection, shortcut("Enter", "Open"), shortcut("F5", "Upload"), parentFolder,
			nextPane, shortcut("r", "Refresh")}, "?"
	case m.browsing() && m.focus == remotePane:
		return []key.Binding{moveSelection, shortcut("Enter", "Open"), shortcut("F5", "Download"), parentFolder,
			nextPane, shortcut("F2", "Rename"), shortcut("Delete", "Delete")}, "?"
	}

	bindings := []key.Binding{shortcut("n", "New"), shortcut("p", "Saved")}
	if t := m.current(); t != nil {
		bindings = []key.Binding{moveSelection}
		switch {
		case m.browsing():
			bindings = append(bindings, nextPane)
		case t.showShell:
			bindings = append(bindings, shortcut("s", "SSH terminal"))
		default:
			bindings = append(bindings, shortcut("→", "Actions"))
		}
		bindings = append(bindings, shortcut("Tab", "Next"))
		if !t.busy {
			bindings = append(bindings, shortcut("Enter", "Open"))
		}
		bindings = append(bindings, shortcut("n", "New"), shortcut("p", "Saved"), shortcut("Delete", "Delete"))
	}
	return bindings, "?"
}

func (m *Model) footerShortcuts() (text string, helpStart, helpEnd int) {
	bindings, helpKey := m.footerBindings()
	p := m.colors()
	h := help.New()
	h.ShortSeparator = " · "
	h.Styles = help.Styles{
		ShortKey: theme.Style(p.Accent).Bold(true), ShortDesc: theme.Style(p.Muted), ShortSeparator: theme.Style(p.Muted),
	}
	button := ""
	if helpKey != "" {
		button = h.ShortHelpView([]key.Binding{shortcut(helpKey, "Help")})
	} else if m.shellFocused() {
		// The remote shell owns '?' and function keys while it has focus.
		button = theme.Style(p.Accent).Bold(true).Render("Help")
	}
	width := m.width
	if button != "" {
		width -= ansi.StringWidth(h.ShortSeparator + button)
	}
	h.SetWidth(max(1, width))
	text = h.ShortHelpView(bindings)
	if text != "" && button != "" {
		text += h.Styles.ShortSeparator.Render(h.ShortSeparator)
	}
	start := ansi.StringWidth(text)
	text += button
	left := max(0, (m.width-ansi.StringWidth(text))/2)
	if button != "" {
		helpStart, helpEnd = left+start, left+ansi.StringWidth(text)
	}
	return strings.Repeat(" ", left) + text, helpStart, helpEnd
}

func (m *Model) footerHelpClicked(mouse tea.Mouse) bool {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft || mouse.Y != m.height-1 {
		return false
	}
	_, start, end := m.footerShortcuts()
	return mouse.X >= start && mouse.X < end
}

// noticeLayer shows the current notice as a toast over the bottom right of the
// workspace, so no rows stay reserved for it while nothing is reported.
func (m *Model) noticeLayer(l layout) *lipgloss.Layer {
	n := m.footerNotice(time.Now())
	if n.text == "" {
		return nil
	}
	const maxLines = 2
	textWidth := max(1, l.main.Dx()-6) // inside the panel border, with the toast border and padding
	lines := strings.Split(ansi.Wrap(safeLine(n.text), textWidth, ""), "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = clip(lines[maxLines-1]+" …", textWidth)
	}
	p := m.colors()
	c := p.Accent
	if n.failed {
		c = p.Error
	}
	box := theme.Style(c).Border(lipgloss.RoundedBorder()).Padding(0, 1)
	if c != nil {
		box = box.BorderForeground(c)
	}
	toast := box.Render(strings.Join(lines, "\n"))
	return lipgloss.NewLayer(toast).X(l.main.Max.X - 1 - lipgloss.Width(toast)).Y(l.main.Max.Y - 1 - lipgloss.Height(toast)).Z(1)
}
