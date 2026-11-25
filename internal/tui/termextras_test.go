package tui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
)

// shellModel shows one terminal whose stream accepts nothing, which is
// enough to see where keys and mouse events go.
func shellModel(t *testing.T) (*Model, *tab, *shellPane) {
	t.Helper()
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	session := &tab{name: "deploy@web:22", conn: new(remote.Connection), showShell: true, generation: 1}
	m := &Model{ctx: context.Background(), store: store, width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	pane := &shellPane{screen: terminal.New(w, h, nil), stream: new(remote.Shell)}
	session.shells = []*shellPane{pane}
	return m, session, pane
}

func TestProgramsThatUseTheMouseGetIt(t *testing.T) {
	m, _, pane := shellModel(t)
	origin := m.layout().main.Min.Add(image.Pt(2, components.TerminalTabBarHeight))
	click := tea.Mouse{X: origin.X + 3, Y: origin.Y + 1, Button: tea.MouseLeft}

	pane.screen.Write([]byte("\x1b[?1000h"))
	m.Update(tea.MouseClickMsg(click))
	if pane.selection != nil || m.mouseHeld == 0 {
		t.Fatal("a program that tracks the mouse should get the click, not a selection")
	}
	m.Update(tea.MouseReleaseMsg(click))
	if m.mouseHeld != 0 {
		t.Fatal("the release should end the press")
	}
	click.Mod = tea.ModShift
	m.Update(tea.MouseClickMsg(click))
	if pane.selection == nil {
		t.Fatal("Shift should keep selecting locally")
	}
}

func TestLoggingWritesThePlainTerminal(t *testing.T) {
	m, session, pane := shellModel(t)
	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'l', Text: "l"}))
	if pane.log == nil || !strings.Contains(m.shellStatus(pane), "REC") {
		t.Fatal("Ctrl+] l should start logging")
	}
	path := pane.log.Name()
	m.updateShell(shellOutput{id: 1, pane: pane, stream: pane.stream, data: []byte("\x1b[1muptime\x1b[0m\r\n 10:00 up")})
	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'l', Text: "l"}))
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "uptime\n 10:00 up\n" || pane.log != nil {
		t.Fatalf("log = %q, %v", data, err)
	}
	if filepath.Dir(path) != m.store.LogsDir() || !strings.HasPrefix(filepath.Base(path), "deploy-web-22-") {
		t.Fatalf("log path = %s", path)
	}
	if !strings.HasPrefix(session.notice.text, "Log saved") {
		t.Fatalf("notice = %q", session.notice.text)
	}
}

func TestBroadcastReachesEveryOpenTerminal(t *testing.T) {
	m, session, pane := shellModel(t)
	other := &shellPane{screen: terminal.New(10, 2, nil), stream: new(remote.Shell)}
	session.shells = append(session.shells, other)
	away := &tab{conn: new(remote.Connection), shells: []*shellPane{{stream: new(remote.Shell)}}}
	gone := &tab{shells: []*shellPane{{stream: new(remote.Shell)}}} // disconnected
	m.tabs = append(m.tabs, away, gone)
	if got := m.broadcastTargets(); len(got) != 1 || got[0] != pane {
		t.Fatal("without broadcast, typing reaches the terminal shown")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'b', Text: "b"}))
	if got := m.broadcastTargets(); !m.broadcast || len(got) != 3 || !strings.Contains(m.shellStatus(pane), "BROADCAST") {
		t.Fatalf("broadcast targets = %d", len(got))
	}
}

func TestSnippetsAreSavedSearchedAndRun(t *testing.T) {
	m, _, _ := shellModel(t)
	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 's', Text: "s"}))
	if m.snippets == nil || m.topOverlay() != snippetsOverlay {
		t.Fatal("Ctrl+] s should open the snippets")
	}
	for _, sn := range [][2]string{{"Disk", "df -h"}, {"Logs", "journalctl -f"}} {
		m.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Mod: tea.ModCtrl}))
		m.form.Fields[0].SetValue(sn[0])
		m.form.Fields[1].SetValue(sn[1])
		m.submit(m.form)
	}
	if len(m.snippets.items) != 2 {
		t.Fatalf("snippets = %+v", m.snippets.items)
	}
	for _, r := range "journal" {
		m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	if got := m.snippets.visible(); len(got) != 1 || got[0].Name != "Logs" {
		t.Fatalf("search = %+v", got)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if m.snippets != nil || !m.shellFocused() {
		t.Fatal("running a snippet should return to the terminal")
	}
}

func TestStartupCommandRunsOnceInTheFirstTerminal(t *testing.T) {
	_, session, _ := shellModel(t)
	session.profile.Command = "tmux attach"
	session.startup = true
	session.runStartup(new(remote.Shell))
	if session.startup {
		t.Fatal("the startup command should be sent once")
	}
}
