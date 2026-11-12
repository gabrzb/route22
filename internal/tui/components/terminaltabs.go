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
	newTabButton = " + "
	moreTabs     = "… "
	tabChrome    = 4 // two borders and a space of padding on each side
	closeLabel   = " ×"
	unreadMark   = " •"
	labelLimit   = 24 // columns of a tab's label, beyond which it ends in "…"
)

func tabLabel(i int, tab TerminalTab) string {
	return strconv.Itoa(i+1) + " " + ansi.Truncate(tab.Label, labelLimit, "…")
}

// tabWidth is how many columns tab i takes. Only the active tab has a close
// button.
func tabWidth(i int, tab TerminalTab, active bool) int {
	w := ansi.StringWidth(tabLabel(i, tab)) + tabChrome
	if tab.Unread {
		w += ansi.StringWidth(unreadMark)
	}
	if active {
		w += ansi.StringWidth(closeLabel)
	}
	return w
}

// TerminalTabBar draws the terminal tabs, numbered from 1, followed by the
// button that opens another, and status at the right end. Only the active tab
// is drawn in the panel's border color and has a × that closes it; the others
// are dimmed, except for the mark of unread output. The bar is
// TerminalTabBarHeight rows tall and width columns wide: the whole top of the
// terminal panel, whose side borders start on its base line. Tabs that do not
// fit give way to "…", keeping the active tab and the button visible.
func TerminalTabBar(p theme.Palette, tabs []TerminalTab, active, width int, focused bool, status string) (string, []TabHit) {
	widthOf := func(i int) int { return tabWidth(i, tabs[i], i == active) }
	reserved := ansi.StringWidth(newTabButton) + 1 // and the panel's top right corner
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
			used += widthOf(i)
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

	borderColor, activeFrame := p.Border, p.Border
	if focused {
		borderColor, activeFrame = p.BorderFocused, p.TabActive
	}
	edge := theme.Style(borderColor)
	accent := theme.Style(p.Accent).Bold(true)
	// dim is for what is in the background: other tabs, their borders and "…".
	// Without a color for it, where the terminal's colors are kept, it is faint.
	dim := theme.Style(p.TabInactive)
	if p.TabInactive == nil {
		dim = dim.Faint(true)
	}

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
	// tab draws a rounded box whose bottom joins the bar's base line. The
	// active tab leaves its bottom open, so it reads as in front of the
	// others. A tab on the left edge stands on the panel's left border, which
	// runs down from its side.
	tab := func(i int) {
		selected := i == active
		w := widthOf(i)
		label, frame := dim, dim
		if selected {
			label, frame = lipgloss.NewStyle().Bold(true), theme.Style(activeFrame)
			if focused {
				label = theme.Style(p.TabActive).Bold(true)
			}
		}
		content := label.Render(tabLabel(i, tabs[i]))
		if tabs[i].Unread {
			content += theme.Style(p.TabUnread).Bold(true).Render(unreadMark)
		}
		if selected {
			content += dim.Render(closeLabel)
		}
		inner := w - 2
		rows[0] += frame.Render("╭" + strings.Repeat("─", inner) + "╮")
		rows[1] += frame.Render("│") + " " + content + " " + frame.Render("│")
		left, fill, right := "┴", "─", "┴"
		if selected {
			left, fill, right = "┘", " ", "└"
		}
		// The tab's sides end on the base line, so the joints take the tab's
		// color, while the line itself stays the panel's. On the left edge the
		// joint is also the panel's border, so it stays the panel's color.
		leftFrame := frame
		if column == 0 {
			left, leftFrame = "├", edge
			if selected {
				left = "│"
			}
		}
		rows[2] += leftFrame.Render(left) + edge.Render(strings.Repeat(fill, inner)) + frame.Render(right)
		if selected {
			// The × and the space on each side of it, so it is easier to hit.
			hits = append(hits, TabHit{Start: column + w - 4, End: column + w - 1, Index: i, Close: true})
		}
		hits = append(hits, TabHit{Start: column, End: column + w, Index: i})
		column += w
	}

	if first > 0 {
		text(moreTabs, dim)
	}
	for i := first; i <= last; i++ {
		tab(i)
	}
	if last < len(tabs)-1 {
		text(moreTabs, dim)
	}
	hits = append(hits, TabHit{Start: column, End: column + ansi.StringWidth(newTabButton), Index: NewTerminalTab})
	text(newTabButton, accent)
	// The base line runs under the status to the panel's right border.
	text(strings.Repeat(" ", max(0, width-1-column-ansi.StringWidth(status))), dim)
	if status != "" {
		text(status, accent)
	}
	rows[0] += " "
	rows[1] += " "
	rows[2] += edge.Render("╮")
	return strings.Join(rows[:], "\n"), hits
}
