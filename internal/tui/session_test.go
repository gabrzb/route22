package tui

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
)

func TestKeyboardCanReachSessionActionsAndReturnToTabs(t *testing.T) {
	first := &tab{profile: settings.Profile{Host: "first.test", Port: "22", User: "deploy"}}
	second := &tab{profile: settings.Profile{Host: "second.test", Port: "22", User: "deploy"}}
	m := &Model{ctx: context.Background(), width: 80, height: 24, tabs: []*tab{first, second}}
	press := func(code rune) { m.Update(tea.KeyPressMsg(tea.Key{Code: code})) }

	press(tea.KeyRight)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	if m.form == nil || m.form.Title != "Editar configuração da sessão" ||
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
