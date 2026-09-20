package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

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
	if m.form == nil || m.form.action != editSessionAction || m.form.session != first {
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
