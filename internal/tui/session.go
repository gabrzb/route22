package tui

import (
	"image"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/tui/theme"
)

// sessionActionRow is where actions start: border, heading, status, detail and a gap.
const sessionActionRow = 5

type sessionAction struct {
	label string
	key   string
	icon  string
}

func (m *Model) addSession(profile settings.Profile) (*tab, error) {
	savedID, err := m.store.AddSession(profile)
	if err != nil {
		return nil, err
	}
	t := &tab{savedID: savedID, profile: profile, name: profileName(profile)}
	m.tabs = append(m.tabs, t)
	m.active = len(m.tabs) - 1
	return t, nil
}

func connectionOptions(p settings.Profile) remote.Options {
	return remote.Options{Host: p.Host, Port: p.Port, User: p.User, KeyPath: p.KeyPath}
}

func (m *Model) resumeSession(t *tab) tea.Cmd {
	if t.conn != nil {
		if m.browsing() {
			m.focus = remotePane
			return nil
		}
		return m.openShell(t)
	}
	if t.busy {
		return nil
	}
	o := connectionOptions(t.profile)
	o.PromptForPassword = true
	return m.connect(o, t.profile, t, nil, false)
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
		if t.conn.Files != nil || !t.busy {
			actions = append(actions, sessionAction{"Abrir SFTP", "f", "⇄"})
		}
	case !t.busy:
		actions = append(actions, sessionAction{"Reconectar", "enter", "↻"})
	}
	if !t.busy {
		actions = append(actions, sessionAction{"Editar configuração", "e", "✎"})
	}
	if t.tunnel != nil {
		actions = append(actions, sessionAction{"Encerrar túnel TCP", "l", "⊘"})
	} else if !t.busy {
		actions = append(actions, sessionAction{"Abrir túnel TCP", "l", "⇢"})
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

func sessionActionRows(rect image.Rectangle) int { return rect.Dy() - sessionActionRow - 1 }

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
	title, status, detail := "Sessões SSH", "Nenhuma sessão aberta", ""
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
		detail = profileEndpoint(t.profile)
		if t.tunnel != nil {
			detail = t.tunnel.String()
		}
	}
	p := m.colors()
	focused := m.focus == sessionActionsFocus
	muted := theme.Style(p.Muted)
	lines := []string{m.heading(title, focused), muted.Render(status), muted.Render(safeLine(detail)), ""}
	if t != nil && t.tunnel != nil {
		lines[1] += theme.Style(p.Accent).Bold(true).Render(" · Túnel ativo")
	}
	actions := m.sessionActions()
	selected := m.selectedAction(actions)
	rows := sessionActionRows(rect)
	start := windowStart(selected, rows)
	if len(actions) > rows {
		position := strconv.Itoa(selected+1) + "/" + strconv.Itoa(len(actions))
		lines[0] = align(lines[0], theme.Style(p.Muted).Render(position), rect.Dx()-4)
	}
	for i := start; i < min(len(actions), start+rows); i++ {
		action := actions[i]
		label := action.icon + " "
		if action.icon != ">_" {
			label += " "
		}
		lines = append(lines, m.row(label+action.label, rect.Dx()-4, focused && i == selected, focused))
	}
	return m.box(rect, lines, focused)
}
