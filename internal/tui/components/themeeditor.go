package components

import (
	"image"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// EditorRow is a line of the theme editor: a group heading, or a token with
// a swatch of its color and its value.
type EditorRow struct {
	Heading string // set for a group heading, which has no token
	Token   string
	Value   string // the token's own value, or where it inherits from
	Swatch  color.Color
	Warning string // shown at the end, such as low contrast
}

// editorLabelWidth is the column where swatches start.
const editorLabelWidth = 24

// ThemeEditor lists the tokens of the theme being edited, by group, keeping
// the selected row in view.
func ThemeEditor(p theme.Palette, rect image.Rectangle, title string, rows []EditorRow, selected int, modified bool) string {
	width, visible := rect.Dx()-4, ListRows(rect, ShortListTop)
	muted := theme.Style(p.Muted)
	heading := Heading(p, title, true)
	if modified {
		heading = Align(heading, muted.Render("modified"), width)
	}
	lines := []string{heading, ""}
	start := WindowStart(selected, visible)
	// Show a token's group heading even when the window starts below it.
	if start > 0 && start == selected && rows[start-1].Heading != "" {
		start--
	}
	for i := start; i < min(len(rows), start+visible); i++ {
		row := rows[i]
		if row.Heading != "" {
			lines = append(lines, lipgloss.NewStyle().Bold(true).Render(row.Heading))
			continue
		}
		swatch := theme.Style(row.Swatch).Render("██")
		label := row.Token + strings.Repeat(" ", max(1, editorLabelWidth-len(row.Token)))
		value := row.Value
		if strings.HasPrefix(value, "←") {
			value = muted.Render(value)
		}
		line := label + swatch + " " + value
		if row.Warning != "" {
			line = Align(line, theme.Style(p.Error).Render("⚠ "+row.Warning), width-2)
		}
		lines = append(lines, Row(p, line, width, i == selected, true))
	}
	return Box(p, rect, lines, true)
}
