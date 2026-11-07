package components

import (
	"strconv"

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

// TabHit is where a tab, or the button with Index NewTerminalTab, sits in the
// bar: columns Start to End, counted from the start of the bar.
type TabHit struct{ Start, End, Index int }

const (
	tabSeparator = " │ "
	newTabLabel  = "+"
	moreTabs     = "…"
)

func tabText(i int, tab TerminalTab) string {
	text := strconv.Itoa(i+1) + " " + tab.Label
	if tab.Unread {
		text += " •"
	}
	return text
}

// TerminalTabBar draws the terminal tabs, numbered from 1, followed by the
// button that opens another. Tabs that do not fit in width give way to "…",
// keeping the active tab and the button visible.
func TerminalTabBar(p theme.Palette, tabs []TerminalTab, active, width int, focused bool) (string, []TabHit) {
	prefix := ""
	if focused {
		prefix = "▸ "
	}
	tabWidth := func(i int) int { return ansi.StringWidth(tabText(i, tabs[i])) + len(tabSeparator) }
	room := func(first, last int) int {
		used := ansi.StringWidth(prefix) + len(newTabLabel)
		if first > 0 {
			used += len(moreTabs + tabSeparator)
		}
		if last < len(tabs)-1 {
			used += len(moreTabs + tabSeparator)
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

	accent := theme.Style(p.Accent).Bold(true)
	muted := theme.Style(p.Muted)
	var hits []TabHit
	line, column := "", 0
	add := func(text string, style lipgloss.Style, index int, hit bool) {
		if hit {
			hits = append(hits, TabHit{Start: column, End: column + ansi.StringWidth(text), Index: index})
		}
		line += style.Render(text)
		column += ansi.StringWidth(text)
	}
	if focused {
		add(prefix, accent, 0, false)
	}
	if first > 0 {
		add(moreTabs+tabSeparator, muted, 0, false)
	}
	for i := first; i <= last; i++ {
		style := muted
		if i == active {
			style = lipgloss.NewStyle().Bold(true)
			if focused {
				style = accent
			}
		}
		add(tabText(i, tabs[i]), style, i, true)
		add(tabSeparator, muted, 0, false)
	}
	if last < len(tabs)-1 {
		add(moreTabs+tabSeparator, muted, 0, false)
	}
	add(newTabLabel, accent, NewTerminalTab, true)
	return line, hits
}
