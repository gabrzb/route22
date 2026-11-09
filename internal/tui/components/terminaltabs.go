package components

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

type TerminalTab struct {
	Label  string
	Unread bool // output arrived while it was in the background
}

// NewTerminalTab is the Index of the button that opens a terminal.
const NewTerminalTab = -1

// TerminalTabBarHeight is how many rows the tab bar takes: the tabs' top
// border, their labels and the base line the tabs stand on.
const TerminalTabBarHeight = 3

// TabHit is where a tab, or the button with Index NewTerminalTab, sits in the
// bar: columns Start to End, counted from the start of the bar. A Close hit is
// the tab's close button, on the label row only; it comes before its tab's hit,
// so the first hit that holds a point is the one clicked.
type TabHit struct {
	Start, End, Index int
	Close             bool
}

const (
	newTabLabel = "+"
	moreTabs    = "… "
	tabChrome   = 4 // two borders and a space of padding on each side
	closeLabel  = " ×"
)

func tabText(i int, tab TerminalTab) string {
	text := strconv.Itoa(i+1) + " " + tab.Label
	if tab.Unread {
		text += " •"
	}
	return text
}

// tabBorder is a rounded box whose bottom joins the bar's base line. The
// active tab leaves its bottom open, so it reads as in front of the others.
// A tab on the left edge stands on the panel's left border, which runs down
// from its side.
func tabBorder(active, leftEdge bool) lipgloss.Border {
	b := lipgloss.RoundedBorder()
	if active {
		b.Bottom, b.BottomLeft, b.BottomRight = " ", "┘", "└"
		if leftEdge {
			b.BottomLeft = "│"
		}
		return b
	}
	b.BottomLeft, b.BottomRight = "┴", "┴"
	if leftEdge {
		b.BottomLeft = "├"
	}
	return b
}

// TerminalTabBar draws the terminal tabs, numbered from 1 and each with a ×
// that closes it, followed by the button that opens another, and status at the
// right end. It is TerminalTabBarHeight rows tall and width columns wide: the
// whole top of the terminal panel, whose side borders start on its base line.
// Tabs that do not fit give way to "…", keeping the active tab and the button
// visible.
func TerminalTabBar(p theme.Palette, tabs []TerminalTab, active, width int, focused bool, status string) (string, []TabHit) {
	tabWidth := func(i int) int { return ansi.StringWidth(tabText(i, tabs[i])+closeLabel) + tabChrome }
	reserved := len(newTabLabel) + tabChrome + 1 // and the panel's top right corner
	if status != "" {
		reserved += ansi.StringWidth(status) + 1
	}
	room := func(first, last int) int {
		used := reserved
		if first > 0 {
			used += ansi.StringWidth(moreTabs)
		}
		if last < len(tabs)-1 {
			used += ansi.StringWidth(moreTabs)
		}
		for i := first; i <= last; i++ {
			used += tabWidth(i)
		}
		return width - used
	}
	// Show from the active tab, then add neighbors on the right and the left while they fit.
	first, last := active, active
	if len(tabs) == 0 {
		first, last = 0, -1
	}
	for grown := true; grown; {
		grown = false
		if last+1 < len(tabs) && room(first, last+1) >= 0 {
			last, grown = last+1, true
		}
		if first > 0 && room(first-1, last) >= 0 {
			first, grown = first-1, true
		}
	}

	borderColor := p.Muted
	if focused {
		borderColor = p.Accent
	}
	edge := theme.Style(borderColor)
	accent := theme.Style(p.Accent).Bold(true)
	muted := theme.Style(p.Muted)

	var rows [TerminalTabBarHeight]string
	var hits []TabHit
	column := 0
	// text writes on the label row, above the base line.
	text := func(s string, style lipgloss.Style) {
		w := ansi.StringWidth(s)
		rows[0] += strings.Repeat(" ", w)
		rows[1] += style.Render(s)
		base := strings.Repeat("─", w)
		if column == 0 && w > 0 {
			base = "╭" + base[len("─"):] // the panel's top left corner
		}
		rows[2] += edge.Render(base)
		column += w
	}
	tab := func(label string, style lipgloss.Style, index int, selected, closable bool) {
		content := style.Render(label)
		if closable {
			label += closeLabel
			content += muted.Render(closeLabel)
		}
		w := ansi.StringWidth(label) + tabChrome
		box := lipgloss.NewStyle().Padding(0, 1).
			Border(tabBorder(selected, column == 0))
		if borderColor != nil {
			box = box.BorderForeground(borderColor)
		}
		for r, line := range strings.SplitN(box.Render(content), "\n", TerminalTabBarHeight) {
			rows[r] += line
		}
		if closable {
			// The × and the space on each side of it, so it is easier to hit.
			hits = append(hits, TabHit{Start: column + w - 4, End: column + w - 1, Index: index, Close: true})
		}
		hits = append(hits, TabHit{Start: column, End: column + w, Index: index})
		column += w
	}

	if first > 0 {
		text(moreTabs, muted)
	}
	for i := first; i <= last; i++ {
		style := muted
		if i == active {
			style = lipgloss.NewStyle().Bold(true)
			if focused {
				style = accent
			}
		}
		tab(tabText(i, tabs[i]), style, i, i == active, true)
	}
	if last < len(tabs)-1 {
		text(moreTabs, muted)
	}
	tab(newTabLabel, accent, NewTerminalTab, false, false)
	// The base line runs under the status to the panel's right border.
	text(strings.Repeat(" ", max(0, width-1-column-ansi.StringWidth(status))), muted)
	if status != "" {
		text(status, accent)
	}
	rows[0] += " "
	rows[1] += " "
	rows[2] += edge.Render("╮")
	return strings.Join(rows[:], "\n"), hits
}
