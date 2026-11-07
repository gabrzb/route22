package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
)

func TestQuitAsksFirst(t *testing.T) {
	m := &Model{width: 80, height: 24, tabs: []*tab{{conn: new(remote.Connection)}, {conn: new(remote.Connection)}, {}}}
	press := func(key tea.Key) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg(key))
		return cmd
	}
	isQuit := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}

	if isQuit(press(tea.Key{Code: 'q', Text: "q"})) || m.form == nil || m.form.Title != "Quit Route22 and close 2 connections" {
		t.Fatal("q should ask before quitting and say how many connections close")
	}
	if isQuit(press(tea.Key{Code: tea.KeyEnter})) || m.form != nil {
		t.Fatal("Enter on No, which starts selected, should keep the app open")
	}
	press(tea.Key{Code: 'q', Text: "q"})
	press(tea.Key{Code: tea.KeyRight})
	if !isQuit(press(tea.Key{Code: tea.KeyEnter})) {
		t.Fatal("Yes should quit")
	}

	m = &Model{width: 80, height: 24}
	press(tea.Key{Code: 'q', Text: "q"})
	if m.form == nil || m.form.Title != "Quit Route22" {
		t.Fatal("without connections the question should not mention any")
	}
}
