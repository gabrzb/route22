package tui

import (
	"image"
	"slices"

	tea "charm.land/bubbletea/v2"
)

const sessionActionRow = 4

type sessionAction struct {
	label string
	key   string
	icon  string
}

func (m *Model) sessionActions() []sessionAction {
	t := m.current()
	if t == nil {
		return []sessionAction{{"Nova conexão", "n", "+"}, {"Servidores salvos", "p", "≡"}}
	}

	var actions []sessionAction
	switch {
	case t.conn != nil:
		if t.shell != nil {
			actions = append(actions, sessionAction{"Retomar terminal SSH", "s", ">_"})
		} else if !t.busy {
			actions = append(actions, sessionAction{"Abrir terminal SSH", "s", ">_"})
		}
		if t.conn.Files != nil {
			actions = append(actions, sessionAction{"Abrir SFTP", "f", "⇄"})
		}
	case !t.busy:
		actions = append(actions, sessionAction{"Reconectar", "enter", "↻"})
	}
	if !t.busy {
		actions = append(actions, sessionAction{"Editar configuração", "e", "✎"})
	}
	if t.conn != nil || t.busy {
		actions = append(actions, sessionAction{"Desconectar", "x", "−"})
	}
	return append(actions, sessionAction{"Excluir sessão", "delete", "×"})
}

func (m *Model) selectedAction(actions []sessionAction) int {
	return max(0, slices.IndexFunc(actions, func(action sessionAction) bool {
		return action.key == m.actionKey
	}))
}

func (m *Model) sessionScreenKey(t *tab, key string) tea.Cmd {
	if t != nil && t.showShell {
		return m.sessionKey(t, key)
	}
	if m.focus != sessionActionsFocus {
		if key == "right" {
			m.focus, m.actionKey = sessionActionsFocus, ""
			return nil
		}
		return m.sessionKey(t, key)
	}
	switch key {
	case "left":
		m.focus = sessionPane
	case "enter":
		actions := m.sessionActions()
		return m.activateSessionAction(actions[m.selectedAction(actions)])
	default:
		actions := m.sessionActions()
		if cursor, ok := moveCursor(key, m.selectedAction(actions), len(actions), len(actions)); ok {
			m.actionKey = actions[cursor].key
		}
	}
	return nil
}

func (m *Model) activateSessionAction(action sessionAction) tea.Cmd {
	m.focus, m.actionKey = sessionActionsFocus, action.key
	switch action.key {
	case "enter", "delete":
		return m.sessionKey(m.current(), action.key)
	default:
		return m.key(action.key)
	}
}

func (m *Model) sessionView(rect image.Rectangle) string {
	t := m.current()
	title, status := "Sessões SSH", "Nenhuma sessão selecionada"
	if t != nil {
		title = "Sessão SSH"
		switch {
		case t.conn != nil:
			status = "Conectada"
		case t.busy:
			status = "Conectando"
		default:
			status = "Desconectada"
		}
		status = m.sessionIcon(t) + " " + status
	}
	p := themes[m.theme]
	focused := m.focus == sessionActionsFocus
	lines := []string{m.heading(title, focused), colorStyle(p.muted).Render(status), ""}
	if t != nil && t.profile.Alias != "" {
		lines[2] = colorStyle(p.muted).Render(safeLine(profileEndpoint(t.profile)))
	}
	actions := m.sessionActions()
	selected := m.selectedAction(actions)
	for i, action := range actions {
		label := action.icon + " "
		if action.icon != ">_" {
			label += " "
		}
		lines = append(lines, m.row(label+action.label, rect.Dx()-4, focused && i == selected, focused))
	}
	return m.box(rect, lines, focused)
}
