package tui

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

func TestKeyboardCanReachSessionActionsAndReturnToTabs(t *testing.T) {
	first := &tab{profile: settings.Profile{Host: "first.test", Port: "22", User: "deploy"}}
	second := &tab{profile: settings.Profile{Host: "second.test", Port: "22", User: "deploy"}}
	m := &Model{ctx: context.Background(), width: 80, height: 24, tabs: []*tab{first, second}}
	press := func(code rune) { m.Update(tea.KeyPressMsg(tea.Key{Code: code})) }

	press(tea.KeyRight)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	if m.form == nil || m.form.Title != "Edit session settings" ||
		m.form.Fields[hostField].Value() != first.profile.Host {
		t.Fatal("the keyboard should open the selected action on the current session")
	}

	press(tea.KeyEscape)
	press(tea.KeyLeft)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	if m.form != nil || m.current() != second || !second.busy {
		t.Fatal("returning to the sidebar should let the keyboard select another session")
	}
}

func TestSFTPCanBeRetriedWhileConnected(t *testing.T) {
	m := &Model{tabs: []*tab{{conn: &remote.Connection{}}}}
	if !slices.ContainsFunc(m.sessionActions(), func(a sessionAction) bool { return a.key == "f" }) {
		t.Fatal("a connection without SFTP should still offer to open it")
	}
}

func TestFormActsOnTheTabThatOpenedIt(t *testing.T) {
	first, second := &tab{busy: true}, &tab{busy: true}
	m := &Model{width: 80, height: 24, tabs: []*tab{first, second}}
	press := func(code rune, text string) { m.Update(tea.KeyPressMsg(tea.Key{Code: code, Text: text})) }

	press('x', "x")
	m.active = 1
	press(tea.KeyRight, "")
	press(tea.KeyEnter, "")
	if first.busy || !second.busy {
		t.Fatal("the disconnect confirmation should apply to the tab it was opened for")
	}
}

func TestSessionScreenCountsTerminalsAndOpensAnother(t *testing.T) {
	session := &tab{conn: new(remote.Connection), generation: 1, profile: settings.Profile{Host: "h.test", Port: "22", User: "u"}}
	m := &Model{ctx: context.Background(), width: 80, height: 24, tabs: []*tab{session}}
	session.shells = []*shellPane{{}, {}}
	labels := func() []string {
		var out []string
		for _, action := range m.sessionActions() {
			out = append(out, action.label)
		}
		return out
	}
	if got := labels(); !slices.Contains(got, "Resume SSH terminals (2)") || !slices.Contains(got, "New terminal") {
		t.Fatalf("actions = %q", got)
	}
	if cmd := m.key("c"); cmd == nil || len(session.shells) != 3 || !session.showShell {
		t.Fatal("c should open another terminal from the session screen")
	}
	for len(session.shells) < maxShells {
		session.shells = append(session.shells, &shellPane{})
	}
	if slices.Contains(labels(), "New terminal") {
		t.Fatal("New terminal should disappear at the limit")
	}
}

func TestReconnectingKeepsTheFocusOnTheSessionScreen(t *testing.T) {
	newModel := func() (*Model, *tab) {
		session := &tab{profile: settings.Profile{Host: "h.test", Port: "22", User: "u"}}
		return &Model{ctx: context.Background(), width: 80, height: 24, tabs: []*tab{session}}, session
	}
	press := func(m *Model, code rune) { m.Update(tea.KeyPressMsg(tea.Key{Code: code})) }

	// Reconnect from the session actions.
	m, session := newModel()
	press(m, tea.KeyRight)
	press(m, tea.KeyEnter)
	if !session.busy || m.focus != sessionActionsFocus {
		t.Fatalf("Reconnect should keep the focus on the session actions, focus = %v", m.focus)
	}

	// Enter after the connection of the terminal on screen dropped.
	m, session = newModel()
	m.focus = shellFocus
	press(m, tea.KeyEnter)
	if !session.busy || m.focus != sessionActionsFocus {
		t.Fatalf("reconnecting from a closed terminal should focus the session actions, focus = %v", m.focus)
	}

	// Enter in the sidebar keeps the sidebar.
	m, session = newModel()
	press(m, tea.KeyEnter)
	if !session.busy || m.focus != sessionPane {
		t.Fatalf("reconnecting from the sidebar should keep the focus there, focus = %v", m.focus)
	}
}
