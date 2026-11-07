package components

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// SessionActionRow is where actions start: border, heading, status, detail and a gap.
const SessionActionRow = 5

// SessionActionRows is how many actions fit in the session panel.
func SessionActionRows(rect image.Rectangle) int { return rect.Dy() - SessionActionRow - 1 }

type ActionItem struct{ Icon, Label string }

// SessionPanel shows a session's state and the actions available for it.
func SessionPanel(p theme.Palette, rect image.Rectangle, title, status, detail string, tunnel bool,
	actions []ActionItem, selected int, focused bool) string {
	muted := theme.Style(p.Muted)
	lines := []string{Heading(p, title, focused), muted.Render(status), muted.Render(SafeLine(detail)), ""}
	if tunnel {
		lines[1] += theme.Style(p.Accent).Bold(true).Render(" · Tunnel active")
	}
	rows := SessionActionRows(rect)
	start := WindowStart(selected, rows)
	if len(actions) > rows {
		position := strconv.Itoa(selected+1) + "/" + strconv.Itoa(len(actions))
		lines[0] = Align(lines[0], muted.Render(position), rect.Dx()-4)
	}
	for i := start; i < min(len(actions), start+rows); i++ {
		action := actions[i]
		label := action.Icon + " "
		if action.Icon != ">_" {
			label += " "
		}
		lines = append(lines, Row(p, label+action.Label, rect.Dx()-4, focused && i == selected, focused))
	}
	return Box(p, rect, lines, focused)
}

// TerminalPane shows the session's terminal tabs above the shown terminal, or an
// opening line until it is ready.
func TerminalPane(p theme.Palette, rect image.Rectangle, tabs []TerminalTab, active int, status string,
	screen string, ready bool, activity string, focused bool) string {
	bar, _ := TerminalTabBar(p, tabs, active, rect.Dx()-4, focused)
	if status != "" {
		// Shown at the end of the tab bar, such as how far the history is scrolled.
		bar = Align(bar, theme.Style(p.Accent).Bold(true).Render(status), rect.Dx()-4)
	}
	lines := []string{bar}
	if ready {
		lines = append(lines, strings.Split(screen, "\n")...)
	} else {
		lines = append(lines, activity+" Opening terminal…")
	}
	return Box(p, rect, lines, focused)
}

// ScrollPane shows a viewport, with the scroll position when it overflows.
func ScrollPane(p theme.Palette, rect image.Rectangle, title string, v *viewport.Model, titleWidth int) string {
	title = Heading(p, title, true)
	if v.TotalLineCount() > v.VisibleLineCount() {
		position := fmt.Sprintf("%.0f%%", 100*v.ScrollPercent())
		title = Align(title, theme.Style(p.Muted).Render(position), titleWidth)
	}
	lines := append([]string{title, ""}, strings.Split(v.View(), "\n")...)
	return Box(p, rect, lines, true)
}

type ProfileItem struct {
	Name     string
	Endpoint string // shown beside the name when it is an alias
}

// ProfileList shows the saved servers below the search field. total is the
// number of saved servers before filtering.
func ProfileList(p theme.Palette, rect image.Rectangle, search string, filtering bool,
	items []ProfileItem, total, selected int) string {
	muted := theme.Style(p.Muted)
	width, rows := rect.Dx()-4, ListRows(rect, ShortListTop)
	heading := Heading(p, "Saved servers", true)
	if filtering {
		heading = Align(heading, muted.Render(fmt.Sprintf("%d of %d", len(items), total)), width)
	}
	lines := []string{heading, search}
	switch {
	case total == 0:
		lines = append(lines, Placeholder(p, "No saved servers"))
	case len(items) == 0:
		lines = append(lines, Placeholder(p, "No servers found"))
	}
	start := WindowStart(selected, rows)
	for i := start; i < min(len(items), start+rows); i++ {
		item := items[i]
		label := SafeLine(item.Name)
		if item.Endpoint != "" {
			// Show the endpoint too, since the search also matches it.
			label += "  " + muted.Render(SafeLine(item.Endpoint))
		}
		lines = append(lines, Row(p, label, width, i == selected, true))
	}
	return Box(p, rect, lines, true)
}
