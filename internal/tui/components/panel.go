package components

import (
	"fmt"
	"image"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// Lists begin below the top border and their header rows, and end above the bottom border.
const (
	ShortListTop   = 3 // border, heading and one line
	FileListTop    = 4 // border, heading, folder and column names
	ProfileListTop = 5 // border, heading and the search field with a blank line on each side
)

// ListRows is how many list rows fit in a panel whose list starts at top.
func ListRows(rect image.Rectangle, top int) int { return rect.Dy() - top - 1 }

// WindowStart is the first visible row of a list that keeps cursor in view.
func WindowStart(cursor, rows int) int { return max(0, cursor-max(1, rows)+1) }

// Box draws a bordered panel filling rect, with the lines clipped inside it.
// A focused panel gets the accent border, or a thick one without a theme.
func Box(p theme.Palette, rect image.Rectangle, lines []string, focused bool) string {
	return box(p, rect, lines, focused, true)
}

// box is Box, optionally without its top border, for a panel whose first rows
// draw their own top edge.
func box(p theme.Palette, rect image.Rectangle, lines []string, focused, top bool) string {
	width, height := rect.Dx()-4, rect.Dy()-2
	if !top {
		height++
	}
	border, borderColor := lipgloss.RoundedBorder(), p.Border
	if focused {
		borderColor = p.BorderFocused
		if p.BorderFocused == nil {
			border = lipgloss.ThickBorder()
		}
	}
	style := lipgloss.NewStyle().Border(border).BorderTop(top).Width(rect.Dx()).Height(rect.Dy())
	if borderColor != nil {
		style = style.BorderForeground(borderColor)
	}
	for i := range lines {
		lines[i] = " " + Clip(lines[i], width)
	}
	return style.Render(strings.Join(lines[:min(len(lines), height)], "\n"))
}

func Heading(p theme.Palette, title string, focused bool) string {
	if focused {
		return theme.Style(p.Accent).Bold(true).Render(title)
	}
	return lipgloss.NewStyle().Bold(true).Render(title)
}

// ActionStyle highlights an action, in the error color when it is destructive.
func ActionStyle(p theme.Palette, danger bool) lipgloss.Style {
	if danger {
		return theme.Style(p.Error).Bold(true)
	}
	return theme.Style(p.Accent).Bold(true)
}

// WithCount shows count at the end of the title line when both fit.
func WithCount(p theme.Palette, title string, count, width int) string {
	total := fmt.Sprint(count)
	if ansi.StringWidth(title)+len(total)+2 > width {
		return title
	}
	return Align(title, theme.Style(p.Muted).Render(total), width)
}

// Row draws a list row, marking the selected one and coloring it while the list has focus.
func Row(p theme.Palette, label string, width int, selected, focused bool) string {
	if !selected {
		return Clip("  "+label, width)
	}
	label = Clip("› "+label, width)
	if focused {
		style := theme.Style(p.Selection)
		if p.SelectionBackground != nil {
			// The background spans the row, not only the label.
			style = style.Background(p.SelectionBackground)
			label += strings.Repeat(" ", max(0, width-ansi.StringWidth(label)))
		}
		return style.Render(label)
	}
	return label
}

// Placeholder is the muted line a list shows instead of entries.
func Placeholder(p theme.Palette, text string) string {
	return theme.Style(p.Muted).Render("  " + text)
}

// Loading is the line a list shows while its entries load.
func Loading(activity string) string { return "  " + activity + " Loading…" }
