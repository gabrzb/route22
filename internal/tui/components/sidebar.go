package components

import (
	"image"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// Header is the app title, with the current session's name when there is one,
// above a rule across the width.
func Header(p theme.Palette, width int, app string) string {
	title := " " + theme.Style(p.LogoMark).Bold(true).Render(">_") + " " + lipgloss.NewStyle().Bold(true).Render(app)
	return Clip(title, width) + "\n" + headerRule(p, width)
}

// headerRule fades from the logo's color under it to the muted one, or stays
// muted for themes that keep the terminal's own colors.
func headerRule(p theme.Palette, width int) string {
	if p.LogoMark == nil || p.Muted == nil || width <= 0 {
		return theme.Style(p.Muted).Faint(true).Render(strings.Repeat("─", width))
	}
	var rule strings.Builder
	for _, c := range lipgloss.Blend1D(width, p.LogoMark, p.Muted, p.Muted) {
		rule.WriteString(lipgloss.NewStyle().Foreground(c).Faint(true).Render("─"))
	}
	return rule.String()
}

const NewSessionLabel = "+ New"

// NewSessionIndent is the column of NewSessionLabel inside the sidebar: the
// border, the padding and the indent of the session labels.
const NewSessionIndent = 4

// SidebarRows is how many sessions fit, leaving the row after the last one for NewSessionLabel.
func SidebarRows(sidebar image.Rectangle) int { return max(1, ListRows(sidebar, ShortListTop)-1) }

// SidebarWindow returns the range of sessions the sidebar shows.
func SidebarWindow(active, count, rows int) (start, end int) {
	start = WindowStart(active, rows)
	return start, min(count, start+rows)
}

// SessionState is a session's connection state, which colors its icon.
type SessionState int

const (
	Disconnected SessionState = iota
	Connecting
	Connected
)

func (s SessionState) String() string {
	return [...]string{"Disconnected", "Connecting", "Connected"}[s]
}

type SidebarItem struct {
	Icon   string // the connection state
	State  SessionState
	Name   string
	Tunnel bool
}

func stateColor(p theme.Palette, state SessionState) lipgloss.Style {
	switch state {
	case Connected:
		return theme.Style(p.Connected)
	case Connecting:
		return theme.Style(p.Connecting)
	}
	return theme.Style(p.Disconnected)
}

// Sidebar lists the sessions, followed by NewSessionLabel once there is one.
func Sidebar(p theme.Palette, rect image.Rectangle, items []SidebarItem, active int, focused bool) string {
	width, rows := rect.Dx()-4, SidebarRows(rect)
	lines := []string{Heading(p, "Sessions", focused), ""}
	if len(items) == 0 {
		lines = append(lines, Placeholder(p, "None"))
	}
	start, end := SidebarWindow(active, len(items), rows)
	for i := start; i < end; i++ {
		item := items[i]
		icon := item.Icon
		// The selected row of a focused list takes the selection color whole.
		if i != active || !focused {
			icon = stateColor(p, item.State).Render(icon)
		}
		if item.Tunnel {
			icon += " ⇢"
		}
		lines = append(lines, Row(p, icon+" "+SafeLine(item.Name), width, i == active, focused))
	}
	if len(items) > 0 {
		lines = append(lines, "  "+ActionStyle(p, false).Render(NewSessionLabel))
	}
	return Box(p, rect, lines, focused)
}
