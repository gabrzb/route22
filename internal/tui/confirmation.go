package tui

import tea "charm.land/bubbletea/v2"

func (m *Model) confirmationKey(key string) tea.Cmd {
	f := m.form
	switch key {
	case "left":
		f.confirmYes = false
	case "right":
		f.confirmYes = true
	case "tab", "shift+tab":
		f.confirmYes = !f.confirmYes
	case "enter", "space":
		if f.confirmYes {
			return m.submit(f)
		}
		m.form = nil
	case "esc":
		m.form = nil
	}
	return nil
}
