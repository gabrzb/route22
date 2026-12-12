package tui

import (
	"image"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/tui/components"
)

// modalWidth leaves fields about 50 columns beside their labels, enough for a
// tunnel with a bind address and a long host name.
func (m *Model) modalWidth() int { return min(80, m.width-4) }

// modalLayout centers the dialog. fieldAt maps each body line to its field, or -1.
func (m *Model) modalLayout(l layout) (rect image.Rectangle, lines []string, fieldAt []int) {
	workspace := l.sidebar.Union(l.main)
	width := m.modalWidth()
	lines, fieldAt = components.FormBody(m.colors(), m.form, width-4, workspace.Dy()-components.DialogPadding)
	height := len(lines) + components.DialogPadding
	x := workspace.Min.X + (workspace.Dx()-width)/2
	y := workspace.Min.Y + (workspace.Dy()-height)/2
	return image.Rect(x, y, x+width, y+height), lines, fieldAt
}

func (m *Model) modal(l layout) *lipgloss.Compositor {
	rect, lines, _ := m.modalLayout(l)
	return components.Dialog(m.colors(), m.form, rect, lines)
}

func (m *Model) dialogClick(mouse tea.Mouse) tea.Cmd {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft {
		return nil
	}
	switch m.modal(m.layout()).Hit(mouse.X, mouse.Y).ID() {
	case components.ButtonSubmit:
		return m.submit(m.form)
	case components.ButtonCancel:
		m.closeForm(m.form, true)
	default:
		f := m.form
		rect, _, fieldAt := m.modalLayout(m.layout())
		line := mouse.Y - rect.Min.Y - 1
		if mouse.X <= rect.Min.X || mouse.X >= rect.Max.X-1 || line < 0 || line >= len(fieldAt) || fieldAt[line] < 0 {
			return nil
		}
		return f.Click(fieldAt[line])
	}
	return nil
}

func (m *Model) profilesView(rect image.Rectangle) string {
	matches := m.visibleProfiles()
	items := make([]components.ListItem, len(matches))
	for i, p := range matches {
		items[i].Name = profileName(p)
		if p.Group != "" {
			items[i].Name = "[" + p.Group + "] " + items[i].Name
		}
		if p.Alias != "" {
			items[i].Detail = profile.Endpoint(p)
		}
	}
	return components.SearchList(m.colors(), rect, "Saved servers", m.profileSearch.View(), m.profileSearch.Value() != "",
		items, len(m.profiles), m.profileIndex, "No saved servers", "No servers found")
}
