package tui

import "image"

const sessionActionRow = 4

type sessionAction struct {
	label string
	key   string
}

func (m *Model) sessionActions() []sessionAction {
	t := m.current()
	if t == nil {
		return []sessionAction{{"Nova conexão", "n"}, {"Servidores salvos", "p"}}
	}

	var actions []sessionAction
	switch {
	case t.conn != nil:
		if t.shell != nil {
			actions = append(actions, sessionAction{"Retomar terminal SSH", "s"})
		} else if !t.busy {
			actions = append(actions, sessionAction{"Abrir terminal SSH", "s"})
		}
		if t.conn.Files != nil {
			actions = append(actions, sessionAction{"Abrir SFTP", "f"})
		}
	case !t.busy:
		actions = append(actions, sessionAction{"Reconectar", "enter"})
	}
	if !t.busy {
		actions = append(actions, sessionAction{"Editar configuração", "e"})
	}
	if t.conn != nil || t.busy {
		actions = append(actions, sessionAction{"Desconectar", "x"})
	}
	return append(actions, sessionAction{"Excluir sessão", "delete"})
}

func (m *Model) sessionView(rect image.Rectangle) string {
	t := m.current()
	title, status := "Sessões SSH", "Nenhuma sessão selecionada"
	if t != nil {
		title = "Sessão SSH"
		switch {
		case t.conn != nil:
			status = "● Conectada"
		case t.busy:
			status = "◌ Conectando"
		default:
			status = "○ Desconectada"
		}
	}
	p := themes[m.theme]
	lines := []string{m.heading(title, true), colorStyle(p.muted).Render(status), ""}
	if t != nil && t.profile.Alias != "" {
		lines[2] = colorStyle(p.muted).Render(safeLine(profileEndpoint(t.profile)))
	}
	for _, action := range m.sessionActions() {
		lines = append(lines, colorStyle(p.accent).Bold(true).Render("› "+action.label))
	}
	return m.box(rect, lines, true)
}
