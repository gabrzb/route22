package components

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

var shortcutKeys = strings.NewReplacer(" / ", " ", "←", "left", "→", "right", "↑", "up", "↓", "down")

// Shortcut describes keys for the footer and the help. The keys come from the
// label, so "← / Backspace" matches left and backspace.
func Shortcut(label, description string) key.Binding {
	keys := strings.Fields(shortcutKeys.Replace(strings.ToLower(label)))
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(label, description))
}

// Footer centers the shortcuts in width, ending with a Help button for
// helpKey. With no helpKey, shellHelp shows the button without a key, for when
// the remote shell owns the keyboard. helpStart and helpEnd are the button's
// columns, both 0 without a button.
func Footer(p theme.Palette, bindings []key.Binding, helpKey string, shellHelp bool, width int) (text string, helpStart, helpEnd int) {
	h := help.New()
	h.ShortSeparator = " · "
	h.Styles = help.Styles{
		ShortKey: theme.Style(p.Accent).Bold(true), ShortDesc: theme.Style(p.Muted), ShortSeparator: theme.Style(p.Muted),
	}
	button := ""
	if helpKey != "" {
		button = h.ShortHelpView([]key.Binding{Shortcut(helpKey, "Help")})
	} else if shellHelp {
		button = theme.Style(p.Accent).Bold(true).Render("Help")
	}
	available := width
	if button != "" {
		available -= ansi.StringWidth(h.ShortSeparator + button)
	}
	h.SetWidth(max(1, available))
	text = h.ShortHelpView(bindings)
	if text != "" && button != "" {
		text += h.Styles.ShortSeparator.Render(h.ShortSeparator)
	}
	start := ansi.StringWidth(text)
	text += button
	left := max(0, (width-ansi.StringWidth(text))/2)
	if button != "" {
		helpStart, helpEnd = left+start, left+ansi.StringWidth(text)
	}
	return strings.Repeat(" ", left) + text, helpStart, helpEnd
}

type ShortcutGroup struct {
	Title    string
	Bindings []key.Binding
}

// HelpText lists the groups of shortcuts in width, then the legend.
func HelpText(p theme.Palette, groups []ShortcutGroup, legend string, width int) string {
	h := help.New()
	keyStyle := theme.Style(p.Accent).Bold(true)
	descStyle := theme.Style(p.Muted)
	h.Styles = help.Styles{FullKey: keyStyle, FullDesc: descStyle, ShortKey: keyStyle, ShortDesc: descStyle}

	var sections []string
	for _, group := range groups {
		content := h.FullHelpView([][]key.Binding{group.Bindings})
		if ansi.StringWidth(strings.SplitN(content, "\n", 2)[0]) > width {
			rows := make([]string, 0, len(group.Bindings))
			for _, binding := range group.Bindings {
				rows = append(rows, ansi.Wrap(h.ShortHelpView([]key.Binding{binding}), width, ""))
			}
			content = strings.Join(rows, "\n")
		}
		sections = append(sections, keyStyle.Render(group.Title)+"\n"+content)
	}
	return strings.Join(sections, "\n\n") + "\n\n" + descStyle.Render(legend)
}

// Toast draws a notice in at most two lines of textWidth, in the error color
// when it reports a failure.
func Toast(p theme.Palette, text string, failed bool, textWidth int) string {
	const maxLines = 2
	textWidth = max(1, textWidth)
	lines := strings.Split(ansi.Wrap(SafeLine(text), textWidth, ""), "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = Clip(lines[maxLines-1]+" …", textWidth)
	}
	c := p.Success
	if failed {
		c = p.Error
	}
	box := theme.Style(c).Border(lipgloss.RoundedBorder()).Padding(0, 1)
	if c != nil {
		box = box.BorderForeground(c)
	}
	return box.Render(strings.Join(lines, "\n"))
}
