package tui

import (
	"fmt"
	"image"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
)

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

// connectionOptions reconnects a saved profile, asking for a password if one is needed.
func connectionOptions(p settings.Profile) remote.Options {
	return remote.Options{Host: p.Host, Port: p.Port, User: p.User, KeyPath: p.KeyPath, ForwardAgent: p.ForwardAgent, Env: envList(p.Env), PromptForPassword: true}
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
	return m.connect(connectionOptions(t.profile), t.profile, t, nil, false)
}

func (m *Model) sessionActions() []sessionAction {
	t := m.current()
	if t == nil {
		return []sessionAction{{"New connection", "n", "+"}, {"Saved servers", "p", "≡"}}
	}

	var actions []sessionAction
	switch {
	case t.conn != nil:
		switch n := len(t.shells); {
		case n == 1:
			actions = append(actions, sessionAction{"Resume SSH terminal", "s", ">_"})
		case n > 1:
			actions = append(actions, sessionAction{fmt.Sprintf("Resume SSH terminals (%d)", n), "s", ">_"})
		case !t.busy:
			actions = append(actions, sessionAction{"Open SSH terminal", "s", ">_"})
		}
		if n := len(t.shells); n > 0 && n < maxShells {
			actions = append(actions, sessionAction{"New terminal", "c", "+"})
		}
		if t.conn.Files != nil || !t.busy {
			actions = append(actions, sessionAction{"Open SFTP", "f", "⇄"})
		}
	case !t.busy:
		actions = append(actions, sessionAction{"Reconnect", "enter", "↻"})
	}
	if !t.busy {
		actions = append(actions, sessionAction{"Edit settings", "e", "✎"})
	}
	if !t.busy {
		actions = append(actions, sessionAction{"Tunnels", "l", "⇢"})
	}
	for i, tunnel := range t.tunnels {
		actions = append(actions, sessionAction{"Close tunnel " + tunnel.String(), tunnelAction(i), "⊘"})
	}
	switch {
	case t.reconnect.waiting != 0:
		actions = append(actions, sessionAction{"Stop reconnecting", "x", "−"})
	case t.conn != nil || t.busy:
		actions = append(actions, sessionAction{"Disconnect", "x", "−"})
	}
	return append(actions, sessionAction{"Delete session", "delete", "×"})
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
	if m.closeTunnelAction(action.key) {
		m.actionKey = ""
		return nil
	}
	switch action.key {
	case "enter", "delete":
		return m.sessionKey(m.current(), action.key)
	default:
		return m.key(action.key)
	}
}

func (m *Model) sessionView(rect image.Rectangle) string {
	t := m.current()
	title, status, detail := "Session", "No open sessions", ""
	if t != nil {
		status = m.sessionIcon(t) + " " + t.state().String()
		if up := uptime(t.uptime.Elapsed()); t.conn != nil && up != "" {
			status += " for " + up
		}
		detail = profile.Endpoint(t.profile)
		switch len(t.tunnels) {
		case 0:
		case 1:
			detail = t.tunnels[0].String()
		default:
			detail = fmt.Sprintf("%d tunnels open", len(t.tunnels))
		}
	}
	actions := m.sessionActions()
	return components.SessionPanel(m.colors(), rect, title, status, detail, t != nil && len(t.tunnels) > 0,
		actionItems(actions), m.selectedAction(actions), m.focus == sessionActionsFocus)
}

func actionItems(actions []sessionAction) []components.ActionItem {
	items := make([]components.ActionItem, len(actions))
	for i, action := range actions {
		items[i] = components.ActionItem{Icon: action.icon, Label: action.label, Danger: action.key == "delete"}
	}
	return items
}
