package tui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// themeManager is the open theme manager. While it is open, m.theme is the
// selected theme, which the whole screen previews.
type themeManager struct {
	// original is the theme in use when the manager opened, restored by Esc.
	original string
}

// currentTheme is the theme in use, or the default one before any is loaded.
func (m *Model) currentTheme() theme.Theme {
	if m.theme < len(m.themes) {
		return m.themes[m.theme]
	}
	return theme.BuiltIn()[0]
}

// loadThemes reads the built-in themes and the user's, keeping the problems
// with the files left out to show in the theme manager.
func (m *Model) loadThemes() {
	m.themes = theme.BuiltIn()
	if m.themesDir == "" {
		m.themeProblems = nil
		return
	}
	own, problems := theme.Load(m.themesDir)
	m.themes = append(m.themes, own...)
	m.themeProblems = problems
}

// themeIndex finds a theme by name, ignoring case, or returns 0, the default.
func (m *Model) themeIndex(name string) int {
	for i, t := range m.themes {
		if strings.EqualFold(t.Name, name) {
			return i
		}
	}
	return 0
}

// sortThemes keeps the built-in themes first, in their order, and sorts the
// user's by name.
func (m *Model) sortThemes() {
	slices.SortStableFunc(m.themes, func(a, b theme.Theme) int {
		switch {
		case a.BuiltIn && b.BuiltIn:
			return 0
		case a.BuiltIn:
			return -1
		case b.BuiltIn:
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

func (m *Model) openThemes() tea.Cmd {
	if len(m.themes) == 0 {
		m.loadThemes()
	}
	m.themeManager = &themeManager{original: m.currentTheme().Name}
	// The preview shows each theme's colors for the terminal's background.
	return tea.RequestBackgroundColor
}

// closeThemes closes the manager, keeping the selected theme when apply is
// set, or going back to the one in use when it opened.
func (m *Model) closeThemes(apply bool) {
	if apply {
		m.useTheme(m.currentTheme().Name)
	} else {
		m.theme = m.themeIndex(m.themeManager.original)
	}
	m.themeManager = nil
}

// useTheme saves name as the theme in use and says so.
func (m *Model) useTheme(name string) {
	if m.themeManager != nil {
		m.themeManager.original = name
	}
	if m.store == nil {
		return
	}
	err := m.store.SaveTheme(name)
	m.reportSettings(err)
	if err == nil {
		m.settingsNotice = newNotice("Theme: "+name, nil)
	}
}

func (m *Model) themeKey(key string) tea.Cmd {
	selected := m.currentTheme()
	rows := components.ThemeRows(m.layout().main, len(m.themeProblems))
	if cursor, ok := moveCursor(key, m.theme, len(m.themes), rows); ok {
		m.theme = cursor
		return nil
	}
	switch key {
	case "esc":
		m.closeThemes(false)
	case "enter":
		m.closeThemes(true)
	case "n":
		return m.themeNameForm("New theme", "Create", selected.Name+" copy", -1, func(name string) error {
			return m.addTheme(selected.Clone(name))
		})
	case "e":
		return m.editTheme()
	case "r":
		if selected.BuiltIn {
			m.settingsNotice = newNotice("", errors.New("built-in themes cannot be renamed; press n to copy it"))
			return nil
		}
		index := m.theme
		return m.themeNameForm("Rename theme", "Rename", selected.Name, index, func(name string) error {
			return m.renameTheme(index, name)
		})
	case "delete":
		if selected.BuiltIn {
			m.settingsNotice = newNotice("", errors.New("built-in themes cannot be deleted"))
			return nil
		}
		index := m.theme
		return m.start(&form.Form{Title: "Delete theme " + selected.Name,
			OnSubmit: func([]string) (tea.Cmd, error) { return nil, m.deleteTheme(index) }})
	}
	return nil
}

// themeNameForm asks for a theme name, which must be valid and not taken by
// another theme than the one at except.
func (m *Model) themeNameForm(title, submit, value string, except int, save func(string) error) tea.Cmd {
	return m.start(&form.Form{
		Title:       title,
		SubmitLabel: submit,
		Fields:      []form.Field{form.Input("Name", value, false)},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			name := strings.TrimSpace(values[0])
			if err := theme.ValidName(name); err != nil {
				return nil, err
			}
			for i, t := range m.themes {
				if i != except && strings.EqualFold(t.Name, name) {
					return nil, fmt.Errorf("a theme named %s already exists", t.Name)
				}
			}
			return nil, save(name)
		},
	})
}

// saveTheme writes the user's theme to its file, unless there is no folder
// for them, as in tests.
func (m *Model) saveTheme(t theme.Theme) (theme.Theme, error) {
	if m.themesDir == "" {
		return t, nil
	}
	return theme.Save(m.themesDir, t)
}

// addTheme saves a new theme of the user's and selects it.
func (m *Model) addTheme(t theme.Theme) error {
	t, err := m.saveTheme(t)
	if err != nil {
		return err
	}
	m.themes = append(m.themes, t)
	m.sortThemes()
	m.theme = m.themeIndex(t.Name)
	return nil
}

func (m *Model) renameTheme(index int, name string) error {
	t := m.themes[index]
	old := t.Name
	t.Name = name
	t, err := m.saveTheme(t)
	if err != nil {
		return err
	}
	m.themes[index] = t
	m.sortThemes()
	m.theme = m.themeIndex(name)
	if m.themeManager != nil && strings.EqualFold(m.themeManager.original, old) {
		m.useTheme(name)
	}
	return nil
}

// deleteTheme removes the user's theme. When it was the theme in use, the
// default takes its place.
func (m *Model) deleteTheme(index int) error {
	t := m.themes[index]
	if m.themesDir != "" {
		if err := theme.Remove(m.themesDir, t); err != nil {
			return err
		}
	}
	m.themes = slices.Delete(m.themes, index, index+1)
	m.theme = min(index, len(m.themes)-1)
	if m.themeManager != nil && strings.EqualFold(m.themeManager.original, t.Name) {
		m.useTheme(m.themes[0].Name)
		m.settingsNotice = newNotice("Deleted the theme in use; back to "+m.themes[0].Name, nil)
	}
	return nil
}

func (m *Model) themesView(rect image.Rectangle) string {
	items := make([]components.ThemeItem, len(m.themes))
	for i, t := range m.themes {
		var tags []string
		if !t.BuiltIn {
			tags = append(tags, "custom")
		}
		if strings.EqualFold(t.Name, m.themeManager.original) {
			tags = append(tags, "in use")
		}
		items[i] = components.ThemeItem{Name: t.Name, Description: t.Description, Tag: strings.Join(tags, " · "),
			Palette: t.Palette(m.lightTerminal)}
	}
	problems := make([]string, len(m.themeProblems))
	for i, err := range m.themeProblems {
		problems[i] = err.Error()
	}
	return components.ThemeList(m.colors(), rect, items, m.theme, problems)
}
