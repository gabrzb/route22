package tui

import (
	"errors"
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// themeEditor edits a copy of one of the user's themes, which the whole
// screen previews until it is saved or discarded.
type themeEditor struct {
	draft    theme.Theme
	index    int // of the theme in m.themes
	cursor   int // in theme.Tokens
	modified bool
}

// editTheme opens the editor on the selected theme. A built-in theme is
// copied first, under a name the user picks.
func (m *Model) editTheme() tea.Cmd {
	selected := m.currentTheme()
	if !selected.BuiltIn {
		m.themeEditor = &themeEditor{draft: selected.Clone(selected.Name), index: m.theme}
		m.themeEditor.draft.File = selected.File
		return nil
	}
	return m.themeNameForm("Edit a copy of "+selected.Name, "Create", selected.Name+" copy", -1, func(name string) error {
		if err := m.addTheme(selected.Clone(name)); err != nil {
			return err
		}
		m.editTheme()
		return nil
	})
}

// closeThemeEditor leaves the editor, back to the theme manager.
func (m *Model) closeThemeEditor() { m.themeEditor = nil }

func (m *Model) themeEditorKey(key string) tea.Cmd {
	e := m.themeEditor
	if cursor, ok := moveCursor(key, e.cursor, len(theme.Tokens), components.ListRows(m.layout().main, components.ShortListTop)); ok {
		e.cursor = cursor
		return nil
	}
	token := theme.Tokens[e.cursor]
	switch key {
	case "enter":
		return m.tokenForm(token)
	case "backspace", "delete":
		if e.draft.Colors[token.Name].IsSet() {
			delete(e.draft.Colors, token.Name)
			e.modified = true
		}
	case "s":
		saved, err := m.saveTheme(e.draft)
		if err != nil {
			m.settingsNotice = newNotice("", err)
			return nil
		}
		// The list keeps its own copy, so later edits to the draft stay out of it.
		stored := saved.Clone(saved.Name)
		stored.File = saved.File
		m.themes[e.index] = stored
		e.draft.File, e.modified = saved.File, false
		m.settingsNotice = newNotice("Saved "+saved.Name, nil)
	case "esc":
		if !e.modified {
			m.closeThemeEditor()
			return nil
		}
		return m.start(&form.Form{Title: "Discard the changes to " + e.draft.Name,
			OnSubmit: func([]string) (tea.Cmd, error) {
				m.closeThemeEditor()
				return nil, nil
			}})
	}
	return nil
}

// tokenForm asks for a token's value on dark and light terminals.
func (m *Model) tokenForm(token theme.Token) tea.Cmd {
	e := m.themeEditor
	own := e.draft.Colors[token.Name]
	dark, light := own.Dark, own.Light
	if light == dark {
		light = ""
	}
	inherits := "its default"
	if token.Parent != "" {
		inherits = token.Parent
	}
	return m.start(&form.Form{
		Title:       token.Name,
		SubmitLabel: "Set",
		Details: []string{"Use #RRGGBB, #RGB, an ANSI index from 0 to 255 or default for the terminal's color. " +
			"Leave Light empty to use Dark on both, or both empty to inherit from " + inherits + "."},
		Fields: []form.Field{
			form.Input("Dark", dark, false).WithPlaceholder("inherit"),
			form.Input("Light", light, false).WithPlaceholder("same as Dark"),
		},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			dark, light := strings.TrimSpace(values[0]), strings.TrimSpace(values[1])
			if dark == "" && light != "" {
				return nil, errors.New("set Dark too, or leave both empty")
			}
			for _, v := range []string{dark, light} {
				if v != "" {
					if err := theme.ValidValue(v); err != nil {
						return nil, err
					}
				}
			}
			if dark == "" {
				delete(e.draft.Colors, token.Name)
			} else {
				if light == "" {
					light = dark
				}
				e.draft.Colors[token.Name] = theme.Color{Dark: dark, Light: light}
			}
			e.modified = e.modified || e.draft.Colors[token.Name] != own
			return nil, nil
		},
	})
}

// editorValue describes a token's value: its own, with the dark and light
// ones when they differ, or where it inherits from.
func editorValue(t theme.Theme, token theme.Token) string {
	own := t.Colors[token.Name]
	switch {
	case own.Dark == own.Light && own.IsSet():
		return own.Dark
	case own.IsSet():
		return own.Value(false) + " / " + own.Value(true) + "  (dark / light)"
	}
	if token.Parent != "" {
		return "← " + token.Parent
	}
	if token.Fallback.IsSet() {
		return "← default"
	}
	return "← terminal"
}

// themeEditorRows lists the editor's lines and the line of the selected token.
func (m *Model) themeEditorRows() (rows []components.EditorRow, selected int) {
	e := m.themeEditor
	p := m.colors()
	group := ""
	for i, token := range theme.Tokens {
		if token.Group != group {
			group = token.Group
			rows = append(rows, components.EditorRow{Heading: group})
		}
		if i == e.cursor {
			selected = len(rows)
		}
		rows = append(rows, components.EditorRow{Token: token.Name, Value: editorValue(e.draft, token),
			Swatch: p.Get(token.Name), Warning: m.contrastWarning(p, token.Name)})
	}
	return rows, selected
}

// contrastWarning warns when a token's color is hard to read on the
// background it is drawn on: the selection's, for the selected text, or the
// terminal's. Colors the app cannot measure get no warning.
func (m *Model) contrastWarning(p theme.Palette, token string) string {
	if token == "selection.background" {
		return ""
	}
	bg := m.background
	if token == "selection.text" && p.SelectionBackground != nil {
		bg = p.SelectionBackground
	}
	if ratio, ok := theme.Contrast(p.Get(token), bg); ok && ratio < theme.MinContrast {
		return fmt.Sprintf("contrast %.1f:1", ratio)
	}
	return ""
}

func (m *Model) themeEditorView(rect image.Rectangle) string {
	rows, selected := m.themeEditorRows()
	return components.ThemeEditor(m.colors(), rect, "Edit "+m.themeEditor.draft.Name, rows, selected, m.themeEditor.modified)
}
