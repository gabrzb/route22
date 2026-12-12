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

type ActionItem struct {
	Icon, Label string
	Danger      bool // drawn apart, in the danger color
}

// sessionActionLines maps each action line of the panel to its action, or -1
// for the gap before the first danger action, which shows only when every
// action fits.
func sessionActionLines(actions []ActionItem, selected, rows int) []int {
	var lines []int
	if len(actions) < rows {
		for i, action := range actions {
			if action.Danger && i > 0 && !actions[i-1].Danger {
				lines = append(lines, -1)
			}
			lines = append(lines, i)
		}
		return lines
	}
	start := WindowStart(selected, rows)
	for i := start; i < min(len(actions), start+rows); i++ {
		lines = append(lines, i)
	}
	return lines
}

// SessionActionAt is the index of the action drawn at row y of a
// SessionPanel at rect, or -1.
func SessionActionAt(rect image.Rectangle, actions []ActionItem, selected, y int) int {
	lines := sessionActionLines(actions, selected, SessionActionRows(rect))
	if row := y - rect.Min.Y - SessionActionRow; row >= 0 && row < len(lines) {
		return lines[row]
	}
	return -1
}

// SessionPanel shows a session's state and the actions available for it.
func SessionPanel(p theme.Palette, rect image.Rectangle, title, status, detail string, tunnel bool,
	actions []ActionItem, selected int, focused bool) string {
	muted := theme.Style(p.Muted)
	lines := []string{Heading(p, title, focused), muted.Render(status), muted.Render(SafeLine(detail)), ""}
	if tunnel {
		lines[1] += theme.Style(p.Success).Bold(true).Render(" · Tunnel active")
	}
	rows := SessionActionRows(rect)
	if len(actions) > rows {
		position := strconv.Itoa(selected+1) + "/" + strconv.Itoa(len(actions))
		lines[0] = Align(lines[0], muted.Render(position), rect.Dx()-4)
	}
	for _, i := range sessionActionLines(actions, selected, rows) {
		if i < 0 {
			lines = append(lines, "")
			continue
		}
		action := actions[i]
		label := action.Icon + " "
		if action.Icon != ">_" {
			label += " "
		}
		highlighted := focused && i == selected
		line := Row(p, label+action.Label, rect.Dx()-4, highlighted, focused)
		if action.Danger && !highlighted {
			line = theme.Style(p.ButtonDanger).Render(line)
		}
		lines = append(lines, line)
	}
	return Box(p, rect, lines, focused)
}

// TerminalPane shows the session's terminal tabs above the shown terminal, or an
// opening line until it is ready. The tabs take the place of the top border.
func TerminalPane(p theme.Palette, rect image.Rectangle, tabs []TerminalTab, active int, status string,
	screen string, ready bool, activity string, focused bool) string {
	// status shows at the end of the tab bar, such as how far the history is scrolled.
	bar, _ := TerminalTabBar(p, tabs, active, rect.Dx(), focused, status)
	lines := []string{activity + " Opening terminal…"}
	if ready {
		lines = strings.Split(screen, "\n")
	}
	body := rect
	body.Min.Y += TerminalTabBarHeight
	return bar + "\n" + box(p, body, lines, focused, false)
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

type ListItem struct {
	Name   string
	Detail string // shown muted beside the name, such as a server's address
}

// SearchList is a list below a search field, such as the saved servers.
// total is the number of items before filtering; empty and noMatch are the
// lines shown when there are none at all or none match.
func SearchList(p theme.Palette, rect image.Rectangle, title, search string, filtering bool,
	items []ListItem, total, selected int, empty, noMatch string) string {
	muted := theme.Style(p.Muted)
	width, rows := rect.Dx()-4, ListRows(rect, SearchListTop)
	heading := Heading(p, title, true)
	if filtering {
		heading = Align(heading, muted.Render(fmt.Sprintf("%d of %d", len(items), total)), width)
	}
	lines := []string{heading, "", search, ""}
	switch {
	case total == 0:
		lines = append(lines, Placeholder(p, empty))
	case len(items) == 0:
		lines = append(lines, Placeholder(p, noMatch))
	}
	start := WindowStart(selected, rows)
	for i := start; i < min(len(items), start+rows); i++ {
		item := items[i]
		label := SafeLine(item.Name)
		if item.Detail != "" {
			// Show the detail too, since the search also matches it.
			label += "  " + muted.Render(SafeLine(item.Detail))
		}
		lines = append(lines, Row(p, label, width, i == selected, true))
	}
	return Box(p, rect, lines, true)
}
