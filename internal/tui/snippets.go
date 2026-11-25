package tui

import (
	"errors"
	"image"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// snippetPicker is the open list of saved commands, opened from a terminal.
type snippetPicker struct {
	items  []settings.Snippet
	index  int // in visible
	search textinput.Model
}

func (m *Model) openSnippets() tea.Cmd {
	if m.store == nil {
		return nil
	}
	items, err := m.store.Snippets()
	m.reportSettings(err)
	if err != nil {
		return nil
	}
	search := textinput.New()
	search.Prompt = "/ "
	search.Placeholder = "Search by name or command"
	search.CharLimit = 256
	search.SetStyles(theme.InputStyles(m.colors()))
	search.SetWidth(max(1, m.layout().main.Dx()-4-ansi.StringWidth(search.Prompt)-1))
	m.snippets = &snippetPicker{items: items, search: search}
	return m.snippets.search.Focus()
}

// visible keeps the snippets whose name or command has every word searched.
func (s *snippetPicker) visible() []settings.Snippet {
	terms := strings.Fields(fold(s.search.Value()))
	return slices.DeleteFunc(slices.Clone(s.items), func(sn settings.Snippet) bool {
		text := fold(sn.Name + " " + sn.Command)
		return slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) })
	})
}

// snippetKey sends text to the search field; the list takes the rest.
// Enter runs the snippet in the terminal and Tab types it without running it.
func (m *Model) snippetKey(msg tea.KeyPressMsg) tea.Cmd {
	s := m.snippets
	matches := s.visible()
	switch key := msg.String(); key {
	case "esc":
		if s.search.Value() != "" {
			s.search.SetValue("")
			s.index = 0
			return nil
		}
		m.snippets = nil
	case "up", "down", "pgup", "pgdown":
		s.index, _ = moveCursor(key, s.index, len(matches), components.ListRows(m.layout().main, components.SearchListTop))
	case "enter", "tab":
		if len(matches) == 0 {
			return nil
		}
		text := matches[s.index].Command
		if key == "enter" {
			text += "\r"
		}
		m.snippets = nil
		if t := m.current(); t != nil && t.shell() != nil && t.shell().stream != nil {
			m.focus = shellFocus
			m.sendShell(text)
		}
	case "ctrl+n":
		return m.snippetForm(settings.Snippet{})
	case "ctrl+e":
		if len(matches) > 0 {
			return m.snippetForm(matches[s.index])
		}
	case "delete":
		if len(matches) == 0 {
			return nil
		}
		sn := matches[s.index]
		return m.start(&form.Form{Title: "Delete the snippet " + sn.Name,
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := m.store.DeleteSnippet(sn.ID); err != nil {
					return nil, err
				}
				return nil, m.reloadSnippets()
			}})
	default:
		before := s.search.Value()
		var cmd tea.Cmd
		s.search, cmd = s.search.Update(msg)
		if s.search.Value() != before {
			s.index = 0
		}
		return cmd
	}
	return nil
}

func (m *Model) snippetForm(sn settings.Snippet) tea.Cmd {
	title := "New snippet"
	if sn.ID != 0 {
		title = "Edit snippet"
	}
	return m.start(&form.Form{
		Title:       title,
		SubmitLabel: "Save",
		Fields: []form.Field{
			form.Input("Name", sn.Name, false),
			form.Input("Command", sn.Command, false).WithPlaceholder("Typed into the terminal, such as tail -f /var/log/syslog"),
		},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			sn.Name, sn.Command = strings.TrimSpace(values[0]), values[1]
			if sn.Name == "" || strings.TrimSpace(sn.Command) == "" {
				return nil, errors.New("fill in the name and the command")
			}
			if err := m.store.SaveSnippet(sn); err != nil {
				return nil, err
			}
			return nil, m.reloadSnippets()
		},
	})
}

func (m *Model) reloadSnippets() error {
	items, err := m.store.Snippets()
	if err != nil {
		return err
	}
	if m.snippets != nil {
		m.snippets.items = items
		m.snippets.index = min(m.snippets.index, max(0, len(m.snippets.visible())-1))
	}
	return nil
}

func (m *Model) snippetsView(rect image.Rectangle) string {
	s := m.snippets
	matches := s.visible()
	items := make([]components.ListItem, len(matches))
	for i, sn := range matches {
		items[i] = components.ListItem{Name: sn.Name, Detail: sn.Command}
	}
	return components.SearchList(m.colors(), rect, "Snippets", s.search.View(), s.search.Value() != "",
		items, len(s.items), s.index, "No snippets yet: press Ctrl+N to save one", "No snippets found")
}
