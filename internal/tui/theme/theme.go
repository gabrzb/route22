// Package theme holds the color themes and the styles built from them.
package theme

import (
	"image/color"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Palette colors text, borders and indicators. A nil color keeps the
// terminal's own.
type Palette struct {
	Accent, Muted, Error color.Color
}

type Theme struct {
	Name            string
	onDark, onLight string
}

// all lists the themes in the order the theme key cycles through them. It is
// unexported so no other package can change the list.
var all = []Theme{
	{Name: "No theme"},
	{"Ocean", "#70DFDC", "#09615D"},
	{"Amber", "#FFD184", "#805000"},
	{"Light", "#8BCCFF", "#074775"},
}

// legacyNames maps the Portuguese names that earlier versions saved.
var legacyNames = map[string]string{"Sem tema": "No theme", "Oceano": "Ocean", "Âmbar": "Amber", "Claro": "Light"}

// Index returns the position of the named theme, or 0 when none matches.
func Index(name string) int {
	if current, ok := legacyNames[name]; ok {
		name = current
	}
	for i, t := range all {
		if t.Name == name {
			return i
		}
	}
	return 0
}

// Count is the number of themes. Theme indexes go from 0 to Count()-1.
func Count() int { return len(all) }

// Get returns the theme at index i, which must be below Count.
func Get(i int) Theme { return all[i] }

// Colored reports whether the theme sets its own colors, which depend on
// whether the terminal background is light.
func (t Theme) Colored() bool { return t.onDark != "" }

func (t Theme) Palette(lightTerminal bool) Palette {
	if !t.Colored() {
		// Without a theme the terminal palette decides; only errors and Cancel use ANSI red.
		return Palette{Error: lipgloss.Red}
	}
	if lightTerminal {
		return Palette{lipgloss.Color(t.onLight), lipgloss.Color("#525D66"), lipgloss.Color("#991F30")}
	}
	return Palette{lipgloss.Color(t.onDark), lipgloss.Color("#7F8E96"), lipgloss.Color("#FFA6A6")}
}

// Style returns a style with the color as foreground, or a plain style for nil.
func Style(c color.Color) lipgloss.Style {
	style := lipgloss.NewStyle()
	if c != nil {
		style = style.Foreground(c)
	}
	return style
}

func InputStyles(p Palette) textinput.Styles {
	text := Style(nil)
	placeholder := Style(p.Muted).Faint(true)
	prompt := Style(p.Accent).Bold(true)
	return textinput.Styles{
		Focused: textinput.StyleState{Text: text, Placeholder: placeholder, Prompt: prompt},
		Blurred: textinput.StyleState{Text: text, Placeholder: placeholder, Prompt: prompt},
		Cursor:  textinput.CursorStyle{Shape: tea.CursorBlock},
	}
}
