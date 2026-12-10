package tui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/terminal"
)

func TestPreferencesAreSavedAndApplied(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if p, err := loadPreferences(store); err != nil || p != defaultPreferences {
		t.Fatalf("a new store should give the defaults, got %+v, %v", p, err)
	}
	pane := &shellPane{screen: terminal.New(10, 1, nil)}
	for range 300 {
		pane.screen.Write([]byte("x\r\n"))
	}
	m := &Model{ctx: context.Background(), store: store, width: 96, height: 24, prefs: defaultPreferences,
		tabs: []*tab{{conn: new(remote.Connection), shells: []*shellPane{pane}}}}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'o', Text: "o"}))
	if m.form == nil || m.form.Title != "Preferences" {
		t.Fatal("o should open the preferences")
	}
	m.form.Fields[0].SetValue("200")
	m.form.Fields[1].SetValue("0")
	m.form.Click(2) // uncheck Reconnect automatically
	m.form.Click(3) // uncheck Show the launch animation
	m.submit(m.form)
	want := preferences{history: 200, keepalive: -1, reconnect: false, noLaunch: true}
	if m.form != nil || m.prefs != want || pane.screen.History() != 200 {
		t.Fatalf("prefs = %+v, history = %d, form open = %v", m.prefs, pane.screen.History(), m.form != nil)
	}
	if p, _ := loadPreferences(store); p != want {
		t.Fatalf("saved prefs = %+v", p)
	}
	if m.Init(); m.launchFrame != 0 {
		t.Fatal("with the animation turned off, the app should open straight to the workspace")
	}
	if d, err := parseKeepalive("30"); err != nil || d != 30*time.Second || keepaliveField(d) != "30" {
		t.Fatalf("keepalive = %v, %v", d, err)
	}
}

func TestTerminalSearchMovesThroughMatches(t *testing.T) {
	session := &tab{conn: new(remote.Connection), showShell: true}
	m := &Model{width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	screen.Write([]byte("panic: first\r\n"))
	for range 3 * h {
		screen.Write([]byte("ok\r\n"))
	}
	screen.Write([]byte("panic: second"))
	pane := &shellPane{screen: screen}
	session.shells = []*shellPane{pane}

	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: '/', Text: "/"}))
	if m.form == nil {
		t.Fatal("Ctrl+] / should ask what to search")
	}
	m.form.Fields[0].SetValue("PANIC")
	m.submit(m.form)
	if pane.scroll != 0 || pane.selection == nil || screen.Text(pane.scroll, *pane.selection) != "panic" || !m.shellScrolling {
		t.Fatalf("the newest match is on screen: scroll = %d", pane.scroll)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Text: "n"}))
	if pane.scroll != screen.History() || screen.Text(pane.scroll, *pane.selection) != "panic" {
		t.Fatalf("n should reveal the older match at the top, scroll = %d of %d", pane.scroll, screen.History())
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if pane.scroll != 0 || pane.search != "" || pane.selection != nil {
		t.Fatal("Esc should return to the live screen and end the search")
	}
}
