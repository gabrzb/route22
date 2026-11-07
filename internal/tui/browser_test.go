package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/sftp"
)

func TestTransferUsesFocusedPane(t *testing.T) {
	local := t.TempDir()
	source := filepath.Join(local, "enviar.txt")
	if err := os.WriteFile(source, []byte("conteúdo local"), 0600); err != nil {
		t.Fatal(err)
	}
	m := &Model{width: 80, height: 24, focus: localPane, tabs: []*tab{{
		showSFTP: true,
		conn:     &remote.Connection{Files: new(sftp.Client)},
		browser:  remoteBrowser{dir: "/destino", entries: []sftp.Entry{{Name: "baixar.txt", Mode: 0100000}}},
	}}}
	m.Update(m.loadLocal(local)())

	m.key("f5")
	if f := m.form; f == nil || f.Title != "Upload "+filepath.Base(source) {
		t.Fatalf("local copy did not choose the selected local file: %+v", f)
	}
	m.form = nil
	m.key("f6")
	m.key("f5")
	if f := m.form; f == nil || f.Title != "Download file" ||
		f.Fields[0].Value() != filepath.Join(local, "baixar.txt") {
		t.Fatalf("remote copy did not propose the visible local folder: %+v", f)
	}
}

func TestDisconnectKeepsTabAndIgnoresPreviousAttempt(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m, err := New(context.Background(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.connectForm(settings.Profile{Host: "servidor.test", Port: "22", User: "deploy"})
	m.submit(m.form)
	tab := m.current()
	oldID := tab.generation
	m.key("x")
	m.submit(m.form)
	if m.current() != tab || tab.busy || tab.conn != nil {
		t.Fatal("manual disconnect did not retain an inactive session")
	}

	m.key("1")
	m.key("enter")
	m.Update(connected{id: oldID, conn: new(remote.Connection)})
	if len(m.tabs) != 1 || m.current() != tab || !tab.busy || tab.conn != nil {
		t.Fatal("a result from an earlier connection replaced the current attempt")
	}
	tab.disconnect()
}

func TestSFTPIsExplicitAndKeyboardCanSwitchSessions(t *testing.T) {
	session := func() *tab {
		return &tab{conn: &remote.Connection{Files: new(sftp.Client)}, browser: remoteBrowser{dir: "/home"}}
	}
	first, second := session(), session()
	m := &Model{width: 80, height: 24, tabs: []*tab{first, second}}
	m.local.dir = t.TempDir()

	m.key("2")
	if m.browsing() || m.focus != sessionPane {
		t.Fatal("a file-pane shortcut opened SFTP before it was requested")
	}
	m.key("f")
	if !m.browsing() || m.focus != remotePane {
		t.Fatal("opening SFTP did not reveal the file panes")
	}
	m.key("tab")
	if m.current() != second || m.browsing() {
		t.Fatal("Tab did not select the next session on its session screen")
	}
	m.key("shift+tab")
	if m.current() != first || !m.browsing() {
		t.Fatal("Shift+Tab did not return to the first session's file panes")
	}
	m.key("esc")
	if m.browsing() {
		t.Fatal("Escape did not return to the session screen")
	}
}

func TestEditAndDeleteSessionPersistChanges(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	previous := settings.Profile{Host: "antigo.test", Port: "22", User: "deploy"}
	if err := store.SaveProfile(previous); err != nil {
		t.Fatal(err)
	}
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	savedID, err := store.AddSession(previous)
	if err != nil {
		t.Fatal(err)
	}
	conn := new(remote.Connection)
	session := &tab{savedID: savedID, profile: previous, name: profileName(previous), cancel: cancel, conn: conn}
	m := &Model{width: 80, height: 24, store: store, tabs: []*tab{session}}

	m.key("e")
	m.form.Fields[aliasField].SetValue("Produção")
	m.submit(m.form)
	if session.conn != conn || session.name != "Produção" {
		t.Fatal("changing the alias should rename the active session without disconnecting")
	}

	m.key("e")
	m.form.Fields[hostField].SetValue("novo.test")
	m.submit(m.form)
	expected := previous
	expected.Host, expected.Alias = "novo.test", "Produção"
	saved, err := store.Profiles()
	if err != nil || !slices.Equal(saved, []settings.Profile{expected}) {
		t.Fatalf("persisted configuration = %+v, err = %v", saved, err)
	}
	if m.current() != session || session.conn != nil || session.profile != expected {
		t.Fatal("the selected session did not retain its edited configuration after disconnecting")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDelete}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	sessions, err := store.Sessions()
	if m.form != nil || m.current() != session || err != nil || len(sessions) != 1 {
		t.Fatalf("Enter should cancel deletion by default: sessions = %+v, err = %v", sessions, err)
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDelete}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	saved, err = store.Profiles()
	if err != nil || len(saved) != 0 || m.current() != nil {
		t.Fatalf("session or saved profile remains after deletion: %+v, err = %v", saved, err)
	}
	sessions, err = store.Sessions()
	if err != nil || len(sessions) != 0 {
		t.Fatalf("deleted session would reappear after reopening: %+v, err = %v", sessions, err)
	}
}

func TestReopensTabsInactiveWithTheirOwnAliases(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, err := New(ctx, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"Deploy", "Logs"} {
		first.connectForm(settings.Profile{Host: "server.test", Port: "22", User: "admin", Alias: alias})
		if cmd := first.submit(first.form); cmd == nil {
			t.Fatalf("session was not accepted: %+v", first.form)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	model, err := New(ctx, reopened, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.tabs) != 2 || model.tabs[0].name != "Deploy" || model.tabs[1].name != "Logs" {
		t.Fatalf("both tabs should be restored with their alias: %+v", model.tabs)
	}
	for _, tab := range model.tabs {
		if tab.conn != nil || tab.busy {
			t.Fatal("restored sessions should stay disconnected")
		}
	}
	model.Init()
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	model.key("tab")
	if cmd := model.key("enter"); cmd == nil || model.form != nil || model.current().profile.Alias != "Logs" {
		t.Fatal("manual reconnection should start directly with the selected profile")
	}

	active := model.current()
	model.Update(connected{id: active.generation, err: remote.ErrPasswordRequired, promptOnFailure: true})
	if model.form == nil || model.form.Title != "Reconnect to session" ||
		len(model.form.Fields) != 1 || model.form.Fields[0].Label != "SSH password" {
		t.Fatal("a server requesting a password should open only the password field")
	}

	// The form keeps acting on its own tab even if the selection moves before submit.
	other := model.tabs[0]
	model.active = 0
	model.form.Fields[0].SetValue("segredo")
	if model.submit(model.form) == nil || !active.busy || other.busy || model.form != nil {
		t.Fatal("submitting the password should reconnect the tab that asked for it")
	}
}
