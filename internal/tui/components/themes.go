package components

import (
	"fmt"
	"image"

	"github.com/gabrzb/route22/internal/tui/theme"
)

type ThemeItem struct {
	Name string
	Tag  string // shown at the end of the row, such as "custom · in use"
}

// themeProblemRows is the most problems the theme list shows below the themes.
const themeProblemRows = 3

// ThemeRows is how many themes fit in the theme list at rect, given how many
// theme files had problems.
func ThemeRows(rect image.Rectangle, problems int) int {
	rows := ListRows(rect, ShortListTop)
	if problems > 0 {
		rows -= min(problems, themeProblemRows) + 1
	}
	return max(1, rows)
}

// ThemeList shows the themes, the selected one previewed by the whole screen,
// and below them the theme files that could not be loaded.
func ThemeList(p theme.Palette, rect image.Rectangle, items []ThemeItem, selected int, problems []string) string {
	width, rows := rect.Dx()-4, ThemeRows(rect, len(problems))
	muted := theme.Style(p.Muted)
	lines := []string{WithCount(p, Heading(p, "Themes", true), len(items), width), ""}
	start := WindowStart(selected, rows)
	for i := start; i < min(len(items), start+rows); i++ {
		item := items[i]
		label := SafeLine(item.Name)
		if item.Tag != "" {
			label = Align(label, muted.Render(item.Tag), width-2)
		}
		lines = append(lines, Row(p, label, width, i == selected, true))
	}
	if len(problems) > 0 {
		for len(lines) < rows+2 {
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
	return Box(p, rect, lines, true)
}
