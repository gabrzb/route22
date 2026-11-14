package tui

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/components"
)

var (
	moveSelection = components.Shortcut("↑ ↓", "Select")
	parentFolder  = components.Shortcut("←", "Parent folder")
	nextPane      = components.Shortcut("F6", "Switch pane")
	scrollContent = components.Shortcut("↑ ↓", "Scroll")
	back          = components.Shortcut("Esc", "Back")
)

func (m *Model) footerBindings() ([]key.Binding, string) {
	switch m.topOverlay() {
	case helpOverlay:
		return []key.Binding{scrollContent, back}, ""
	case formOverlay:
		switch {
		case m.form.IsConfirmation():
			return []key.Binding{components.Shortcut("← →", "Choose"), components.Shortcut("Enter", "OK"), components.Shortcut("Esc", "Cancel")}, "F1"
		case m.form.CheckboxFocused():
			return []key.Binding{components.Shortcut("Space", "Toggle"), components.Shortcut("Tab", "Move focus"), components.Shortcut("Enter", "OK"), components.Shortcut("Esc", "Cancel")}, "F1"
		}
		return []key.Binding{components.Shortcut("Tab", "Move focus"), components.Shortcut("Enter", "OK"), components.Shortcut("Esc", "Cancel")}, "F1"
	case previewOverlay:
		return []key.Binding{scrollContent, back}, "?"
	case themeEditorOverlay:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Change"), components.Shortcut("Backspace", "Inherit"),
			components.Shortcut("s", "Save"), components.Shortcut("Esc", "Back")}, "?"
	case themesOverlay:
		return []key.Binding{components.Shortcut("↑ ↓", "Preview"), components.Shortcut("Enter", "Use"), components.Shortcut("n", "New"),
			components.Shortcut("e", "Edit"), components.Shortcut("r", "Rename"), components.Shortcut("Delete", "Delete"), components.Shortcut("Esc", "Cancel")}, "?"
	case profilesOverlay:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Connect"), components.Shortcut("Esc", "Clear/Back"), components.Shortcut("Delete", "Forget")}, "?"
	}
	if m.shellFocused() {
		if m.shellCommand {
			return []key.Binding{components.Shortcut("c", "New"), components.Shortcut("← →", "Switch"), components.Shortcut("1-9", "Go to"),
				components.Shortcut("x", "Close"), components.Shortcut("[", "Scroll"), components.Shortcut("Esc", "Session"),
				components.Shortcut("Ctrl+]", "Send Ctrl+]")}, ""
		}
		if m.shellScrolling {
			return []key.Binding{components.Shortcut("↑ ↓", "Scroll"), components.Shortcut("PgUp PgDn", "Page"),
				components.Shortcut("Home", "Oldest"), components.Shortcut("Esc", "Live screen")}, ""
		}
		return []key.Binding{components.Shortcut("Ctrl+]", "Terminal commands")}, ""
	}

	switch {
	case m.focus == sessionActionsFocus:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Run"), components.Shortcut("←", "Connections")}, "?"
	case m.browsing() && m.focus == localPane:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Open"), components.Shortcut("F5", "Upload"), parentFolder,
			nextPane, components.Shortcut("r", "Refresh")}, "?"
	case m.browsing() && m.focus == remotePane:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Open"), components.Shortcut("F5", "Download"), parentFolder,
			nextPane, components.Shortcut("F2", "Rename"), components.Shortcut("Delete", "Delete")}, "?"
	}

	bindings := []key.Binding{components.Shortcut("n", "New"), components.Shortcut("p", "Saved")}
	if t := m.current(); t != nil {
		bindings = []key.Binding{moveSelection}
		switch {
		case m.browsing():
			bindings = append(bindings, nextPane)
		case t.showShell:
			bindings = append(bindings, components.Shortcut("s", "SSH terminal"))
		default:
			bindings = append(bindings, components.Shortcut("→", "Actions"))
		}
		bindings = append(bindings, components.Shortcut("Tab", "Next"))
		if !t.busy {
			bindings = append(bindings, components.Shortcut("Enter", "Open"))
		}
		bindings = append(bindings, components.Shortcut("n", "New"), components.Shortcut("p", "Saved"), components.Shortcut("Delete", "Delete"))
	}
	return bindings, "?"
}

func (m *Model) footerShortcuts() (text string, helpStart, helpEnd int) {
	bindings, helpKey := m.footerBindings()
	// Without a help key, the remote shell owns ? and the function keys, so the
	// button only works with the mouse.
	return components.Footer(m.colors(), bindings, helpKey, m.shellFocused(), m.width)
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
	// The text fits inside the panel border, with the toast border and padding.
	toast := components.Toast(m.colors(), n.text, n.failed, l.main.Dx()-6)
	return lipgloss.NewLayer(toast).X(l.main.Max.X - 1 - lipgloss.Width(toast)).Y(l.main.Max.Y - 1 - lipgloss.Height(toast)).Z(1)
}
