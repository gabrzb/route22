package components

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

type ThemeItem struct {
	Name        string
	Description string
	Tag         string        // shown at the end of the row, such as "custom · in use"
	Palette     theme.Palette // the theme's colors for the terminal's background
}

const (
	// themeProblemRows is the most problems the theme list shows below the themes.
	themeProblemRows = 3
	// themeCardWidth is the width of the preview card beside the list.
	themeCardWidth = 38
	// themeCardMinList is the narrowest list that leaves room for the card.
	themeCardMinList = 34
	// themeCardDescription is the most lines of description the card shows.
	themeCardDescription = 3
)

// themeLayout splits rect between the list and, when it fits, the preview card.
func themeLayout(rect image.Rectangle) (list, card image.Rectangle) {
	if rect.Dx() < themeCardMinList+themeCardWidth+1 {
		return rect, image.Rectangle{}
	}
	split := rect.Max.X - themeCardWidth
	return image.Rect(rect.Min.X, rect.Min.Y, split-1, rect.Max.Y), image.Rect(split, rect.Min.Y, rect.Max.X, rect.Max.Y)
}

// themeListTop is where the themes start: the border, the heading and a gap,
// plus the selected theme's description when there is no card to show it.
func themeListTop(card image.Rectangle) int {
	if card.Empty() {
		return ShortListTop + 1
	}
	return ShortListTop
}

// ThemeRows is how many themes fit in the theme manager at rect, given how
// many theme files had problems.
func ThemeRows(rect image.Rectangle, problems int) int {
	list, card := themeLayout(rect)
	rows := ListRows(list, themeListTop(card))
	if problems > 0 {
		rows -= min(problems, themeProblemRows) + 1
	}
	return max(1, rows)
}

// swatches shows a theme's main colors side by side: accent, success,
// pending, error, folders and special files.
func swatches(q theme.Palette) string {
	var b strings.Builder
	for _, c := range []color.Color{q.Accent, q.Success, q.Connecting, q.Error, q.FileDirectory, q.FileSpecial} {
		b.WriteString(theme.Style(c).Render("██"))
	}
	return b.String()
}

// ThemeList shows the themes with a strip of each one's colors, and below
// them the theme files that could not be loaded. When rect is wide enough, a
// card beside the list previews the selected theme.
func ThemeList(p theme.Palette, rect image.Rectangle, items []ThemeItem, selected int, problems []string) string {
	listRect, cardRect := themeLayout(rect)
	width, rows := listRect.Dx()-4, ThemeRows(rect, len(problems))
	muted := theme.Style(p.Muted)
	lines := []string{WithCount(p, Heading(p, "Themes", true), len(items), width)}
	if cardRect.Empty() && selected < len(items) {
		lines = append(lines, muted.Render(Clip(SafeLine(items[selected].Description), width)))
	}
	lines = append(lines, "")
	top := len(lines)
	start := WindowStart(selected, rows)
	strip := width >= 30
	for i := start; i < min(len(items), start+rows); i++ {
		item := items[i]
		tag := item.Tag
		// The selected row takes the selection color whole, up to the swatches.
		if tag != "" && i != selected {
			tag = muted.Render(tag)
		}
		right := tag
		if strip {
			if right != "" {
				right += "  "
			}
			right += swatches(item.Palette)
		}
		label := SafeLine(item.Name)
		if right != "" {
			label = Align(label, right, width-2)
		}
		lines = append(lines, Row(p, label, width, i == selected, true))
	}
	if len(problems) > 0 {
		for len(lines) < top+rows {
			lines = append(lines, "")
		}
		lines = append(lines, "")
		warning := theme.Style(p.Error)
		for i, problem := range problems[:min(len(problems), themeProblemRows)] {
			if i == themeProblemRows-1 && len(problems) > themeProblemRows {
				problem = fmt.Sprintf("%d more theme files left out", len(problems)-i)
			}
			lines = append(lines, warning.Render(Clip("⚠ "+SafeLine(problem), width)))
		}
	}
	list := Box(p, listRect, lines, true)
	if cardRect.Empty() || selected >= len(items) {
		return list
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, list, " ", themeCard(p, cardRect, items[selected]))
}

// themeCard previews a theme on a sample of the interface: terminal tabs,
// session states, a selected row, files, notices and buttons.
func themeCard(p theme.Palette, rect image.Rectangle, item ThemeItem) string {
	q, width := item.Palette, rect.Dx()-4
	muted := theme.Style(q.Muted)
	lines := []string{Heading(q, SafeLine(item.Name), true)}
	description := strings.Split(ansi.Wrap(SafeLine(item.Description), width, ""), "\n")
	if len(description) > themeCardDescription {
		description = description[:themeCardDescription]
		last := &description[themeCardDescription-1]
		*last = Clip(*last+" …", width)
	}
	for _, line := range description {
		lines = append(lines, muted.Render(line))
	}
	lines = append(lines, "")

	// A small terminal pane, with two tabs, the second with unread output.
	bar, _ := TerminalTabBar(q, []TerminalTab{{Label: "web"}, {Label: "logs", Unread: true}}, 0, width, true, "")
	edge := theme.Style(q.BorderFocused)
	prompt := theme.Style(q.Connected).Render("deploy@web") + ":~$ ls"
	files := theme.Style(q.FileDirectory).Render("src/") + "  " + theme.Style(q.FileSpecial).Render("current") + "  " +
		theme.Style(q.Text).Render("app.log")
	lines = append(lines, strings.Split(bar, "\n")...)
	for _, content := range []string{prompt, files} {
		// The borders and a space of padding take three columns.
		pad := strings.Repeat(" ", max(0, width-3-ansi.StringWidth(content)))
		lines = append(lines, edge.Render("│")+" "+content+pad+edge.Render("│"))
	}
	lines = append(lines, edge.Render("╰"+strings.Repeat("─", max(0, width-2))+"╯"), "")

	states := theme.Style(q.Connected).Render("●") + " web  " + theme.Style(q.Connecting).Render("◌") + " db  " +
		theme.Style(q.Disconnected).Render("○") + " old"
	lines = append(lines, states, Row(q, ">_  Open SSH terminal", width, true, true), "")
	notices := theme.Style(q.Success).Bold(true).Render("✓ Saved") + "  " + theme.Style(q.Error).Bold(true).Render("✗ Refused")
	buttons := theme.Style(q.Button).Bold(true).Render("[ Use ]") + "  " + theme.Style(q.ButtonDanger).Bold(true).Render("[ Cancel ]")
	lines = append(lines, notices, buttons)
	return Box(p, rect, lines, false)
}
