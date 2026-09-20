package tui

import (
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
	session.shell = &shellPane{screen: screen}
	screen.Write([]byte("linha antiga\r\x1b[2K\x1b[32mdeploy$ \x1b[0m\x1b]52;c;"))
	screen.Write([]byte("MALICIOUS\a"))
	view := m.View()
	plain := ansi.Strip(view.Content)
	if !strings.Contains(plain, "Conexões") || !strings.Contains(plain, "Terminal SSH") ||
		!strings.Contains(plain, "deploy$") || view.Cursor == nil {
		t.Fatalf("the shell output or cursor is missing from the workspace:\n%s", plain)
	}
	if strings.Contains(plain, "linha antiga") || strings.Contains(view.Content, "MALICIOUS") ||
		strings.Contains(view.Content, "\x1b]52") {
		t.Fatal("terminal controls were not contained inside the shell pane")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	if m.shellFocused() || session.shell.screen != screen {
		t.Fatal("leaving the pane should keep its running shell")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if !m.shellFocused() || session.shell.screen != screen || m.form != nil {
		t.Fatal("opening the terminal should resume the existing shell")
	}
}

func TestTerminalKeyDeliversRemoteControls(t *testing.T) {
	tests := []struct {
		name string
		key  tea.Key
		app  bool
		want string
	}{
		{"interrupt", tea.Key{Code: 'c', Mod: tea.ModCtrl}, false, "\x03"},
		{"tab completion", tea.Key{Code: tea.KeyTab}, false, "\t"},
		{"application cursor", tea.Key{Code: tea.KeyUp}, true, "\x1bOA"},
		{"text", tea.Key{Code: 'é', Text: "é"}, false, "é"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := terminalKey(tt.key, tt.app); got != tt.want {
				t.Fatalf("terminal key = %q, want %q", got, tt.want)
			}
		})
	}
}
