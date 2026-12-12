package tui

import (
	"image"
	"slices"
	"strings"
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
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Connect"), components.Shortcut("Esc", "Clear/Back"), components.Shortcut("Delete", "Forget"),
			components.Shortcut("Ctrl+O", "Import ~/.ssh/config")}, "?"
	case knownHostsOverlay:
		return []key.Binding{moveSelection, components.Shortcut("Delete", "Forget"), components.Shortcut("Esc", "Clear/Back")}, "?"
	case tunnelsOverlay:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Open/Close"), components.Shortcut("Ctrl+N", "New"),
			components.Shortcut("Ctrl+E", "Edit/Save"), components.Shortcut("Ctrl+O", "Open once"), components.Shortcut("Delete", "Delete"),
			components.Shortcut("Esc", "Clear/Back")}, "?"
	case snippetsOverlay:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Run"), components.Shortcut("Tab", "Type"),
			components.Shortcut("Ctrl+N", "New"), components.Shortcut("Ctrl+E", "Edit"), components.Shortcut("Delete", "Delete"),
			components.Shortcut("Esc", "Clear/Back")}, "?"
	}
	if m.shellFocused() {
		if m.shellCommand {
			return []key.Binding{components.Shortcut("c", "New"), components.Shortcut("← →", "Switch"), components.Shortcut("1-9", "Go to"),
				components.Shortcut("x", "Close"), components.Shortcut("[", "Scroll"), components.Shortcut("/", "Search"),
				components.Shortcut("s", "Snippets"), components.Shortcut("l", "Log"), components.Shortcut("b", "Broadcast"),
				components.Shortcut("|", "Split"), components.Shortcut("o", "Other side"), components.Shortcut("Esc", "Session"),
				components.Shortcut("Ctrl+]", "Send Ctrl+]")}, ""
		}
		if m.shellScrolling {
			bindings := []key.Binding{components.Shortcut("↑ ↓", "Scroll"), components.Shortcut("PgUp PgDn", "Page"),
				components.Shortcut("Home", "Oldest"), components.Shortcut("Esc", "Live screen")}
			if m.current().shell().search != "" {
				bindings = append([]key.Binding{components.Shortcut("n N", "Older / newer match")}, bindings...)
			}
			return bindings, ""
		}
		return []key.Binding{components.Shortcut("Ctrl+]", "Terminal commands")}, ""
	}

	switch {
	case m.focus == sessionActionsFocus:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Run"), components.Shortcut("←", "Connections")}, "?"
	case m.browsing() && m.focus == localPane:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Open"), components.Shortcut("F5", "Upload"), parentFolder,
			nextPane, components.Shortcut("Space", "Mark"), components.Shortcut("r", "Refresh")}, "?"
	case m.browsing() && m.focus == remotePane:
		return []key.Binding{moveSelection, components.Shortcut("Enter", "Open"), components.Shortcut("F5", "Download"), parentFolder,
			nextPane, components.Shortcut("Space", "Mark"), components.Shortcut("F2", "Rename"), components.Shortcut("Delete", "Delete")}, "?"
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
	// Ctrl+X cancels a transfer anywhere but in overlays and terminals, where
	// it belongs to the remote program. It comes first, so a narrow footer
	// keeps it.
	if t := m.current(); t != nil && t.transfer != nil && !m.hasOverlay() && !m.shellFocused() {
		bindings = append([]key.Binding{components.Shortcut("Ctrl+X", "Cancel transfer")}, bindings...)
	}
	// Without a help key, the remote shell owns ? and the function keys, so the
	// button only works with the mouse.
	// A column of margin on each side keeps a full row off the window's edges.
	text, helpStart, helpEnd = components.Footer(m.colors(), bindings, helpKey, m.shellFocused(), max(1, m.width-2))
	if helpEnd > 0 {
		helpStart, helpEnd = helpStart+1, helpEnd+1
	}
	return " " + text, helpStart, helpEnd
}

func (m *Model) footerHelpClicked(mouse tea.Mouse) bool {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft || mouse.Y != m.height-1 {
		return false
	}
	_, start, end := m.footerShortcuts()
	return mouse.X >= start && mouse.X < end
}

// toastLayer stacks the notices and the transfer's progress over the bottom
// right of the workspace, the newest at the bottom, so no rows stay reserved
// for them while nothing is reported.
func (m *Model) toastLayer(l layout, now time.Time) *lipgloss.Layer {
	area := m.toastArea(l)
	width := toastTextWidth(area)
	type toast struct {
		shown time.Time
		view  string
	}
	var toasts []toast
	for _, n := range m.footerNotices(now) {
		toasts = append(toasts, toast{n.shown, components.Toast(m.colors(), n.text, n.failed, width)})
	}
	if view := m.transferToast(width, now); view != "" {
		toasts = append(toasts, toast{m.current().transfer.started, view})
	}
	slices.SortStableFunc(toasts, func(a, b toast) int { return a.shown.Compare(b.shown) })
	views := make([]string, len(toasts))
	for i, t := range toasts {
		views[i] = t.view
	}
	// The oldest give way when the stack outgrows the pane.
	for len(views) > 1 && lipgloss.Height(strings.Join(views, "\n")) > area.Dy()-3 {
		views = views[1:]
	}
	if len(views) == 0 {
		return nil
	}
	return placeToast(area, lipgloss.JoinVertical(lipgloss.Right, views...))
}

// toastArea is the pane toasts sit over: Remote while browsing files, so they
// stay off the Local pane, or else the whole main pane.
func (m *Model) toastArea(l layout) image.Rectangle {
	if m.browsing() {
		return l.remote
	}
	return l.main
}

// toastTextWidth is the widest text a toast over area can have: the panel's
// border, a column of margin on each side, and the toast's border and padding.
func toastTextWidth(area image.Rectangle) int { return area.Dx() - 8 }

// placeToast puts a toast in the bottom-right corner of area, a column and a
// row clear of its border.
func placeToast(area image.Rectangle, toast string) *lipgloss.Layer {
	return lipgloss.NewLayer(toast).X(area.Max.X - 2 - lipgloss.Width(toast)).Y(area.Max.Y - 2 - lipgloss.Height(toast)).Z(1)
}
