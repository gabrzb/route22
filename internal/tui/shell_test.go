package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/remote"
	"ssh-client/internal/terminal"
)

func TestSSHOutputRendersInsideTheWorkspace(t *testing.T) {
	session := &tab{name: "deploy@server.test:22", conn: new(remote.Connection), showShell: true}
	m := &Model{width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	session.shells = []*shellPane{{screen: screen}}
	screen.Write([]byte("linha antiga\r\x1b[2K\x1b[32mdeploy$ \x1b[0m\x1b]52;c;"))
	screen.Write([]byte("MALICIOUS\a"))
	view := m.View()
	plain := ansi.Strip(view.Content)
	if !strings.Contains(plain, "Connections") || !strings.Contains(plain, "SSH terminal") ||
		!strings.Contains(plain, "deploy$") || view.Cursor == nil {
		t.Fatalf("the shell output or cursor is missing from the workspace:\n%s", plain)
	}
	if strings.Contains(plain, "linha antiga") || strings.Contains(view.Content, "MALICIOUS") ||
		strings.Contains(view.Content, "\x1b]52") {
		t.Fatal("terminal controls were not contained inside the shell pane")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	if m.shellFocused() || session.shell().screen != screen {
		t.Fatal("leaving the pane should keep its running shell")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if !m.shellFocused() || session.shell().screen != screen || m.form != nil {
		t.Fatal("opening the terminal should resume the existing shell")
	}
}

func TestSessionKeepsSeveralTerminals(t *testing.T) {
	session := &tab{name: "deploy@server.test:22", conn: new(remote.Connection), generation: 1}
	m := &Model{width: 96, height: 24, tabs: []*tab{session}}
	w, h := m.shellSize()
	panes := make([]*shellPane, 3)
	for i := range panes {
		panes[i] = &shellPane{screen: terminal.New(w, h, nil)}
	}
	session.shells, session.activeShell, session.showShell = slices.Clone(panes), 1, true
	m.focus = shellFocus

	m.Update(shellOutput{id: 1, pane: panes[0], data: []byte("in the background")})
	m.Update(shellOutput{id: 1, pane: panes[1], data: []byte("in front")})
	if !panes[0].unread || panes[1].unread {
		t.Fatal("only output of a terminal in the background should be marked unread")
	}

	m.finishShell(session, panes[1], nil)
	if session.shell() != panes[2] || !m.shellFocused() {
		t.Fatal("closing the shown terminal should show the next one")
	}
	m.finishShell(session, panes[2], nil)
	if session.shell() != panes[0] || panes[0].unread {
		t.Fatal("closing the last terminal in the list should show the previous one, now read")
	}
	m.finishShell(session, panes[0], nil)
	if len(session.shells) != 0 || session.showShell || m.focus != sessionPane {
		t.Fatal("closing the only terminal should return to the session screen")
	}

	session.shells = nil
	for range maxShells {
		session.shells = append(session.shells, &shellPane{})
	}
	if m.newShell(session) != nil || len(session.shells) != maxShells || session.notice.text == "" {
		t.Fatal("a session should refuse a terminal beyond the limit and say why")
	}
}
