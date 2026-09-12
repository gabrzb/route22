package tui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

func TestTransferUsesFocusedPane(t *testing.T) {
	local := t.TempDir()
	source := filepath.Join(local, "enviar.txt")
	if err := os.WriteFile(source, []byte("conteúdo local"), 0600); err != nil {
		t.Fatal(err)
	}
	m := &Model{width: 80, height: 24, focus: localPane, tabs: []*tab{{
		browsing: true,
		conn:     &remote.Connection{Files: new(sftp.Client)},
		dir:      "/destino",
		entries:  []sftp.Entry{{Name: "baixar.txt", Mode: 0100000}},
	}}}
	m.Update(m.loadLocal(local)())

	m.key("f5")
	if f := m.form; f == nil || f.action != uploadAction || f.target != source {
		t.Fatalf("local copy did not choose the selected local file: %+v", f)
	}
	m.form = nil
	m.key("f6")
	m.key("f5")
	if f := m.form; f == nil || f.action != downloadAction || f.target != "/destino/baixar.txt" ||
		f.fields[0].input.Value() != filepath.Join(local, "baixar.txt") {
		t.Fatalf("remote copy did not propose the visible local folder: %+v", f)
	}
}

func TestDisconnectKeepsTabAndIgnoresPreviousAttempt(t *testing.T) {
	m := &Model{ctx: context.Background(), width: 80, height: 24}
	m.connect(remote.Options{Host: "servidor.test", Port: "22", User: "deploy"},
		settings.Profile{Host: "servidor.test", Port: "22", User: "deploy"}, nil)
	tab := m.current()
	oldID := tab.id
	m.key("x")
	m.submit(m.form)
	if m.current() != tab || tab.busy || tab.conn != nil {
		t.Fatal("manual disconnect did not retain an inactive session")
	}

	m.key("1")
	m.key("enter")
	m.submit(m.form)
	m.Update(connected{id: oldID, conn: new(remote.Connection)})
	if len(m.tabs) != 1 || m.current() != tab || !tab.busy || tab.conn != nil {
		t.Fatal("a result from an earlier connection replaced the current attempt")
	}
	tab.disconnect()
}

func TestSFTPIsExplicitAndKeyboardCanSwitchSessions(t *testing.T) {
	session := func() *tab {
		return &tab{conn: &remote.Connection{Files: new(sftp.Client)}, dir: "/home"}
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
	session := &tab{profile: previous, name: profileName(previous), cancel: cancel,
		conn: new(remote.Connection)}
	m := &Model{width: 80, height: 24, store: store, tabs: []*tab{session}}

	m.key("e")
	m.form.fields[0].input.SetValue("novo.test")
	m.submit(m.form)
	expected := previous
	expected.Host = "novo.test"
	saved, err := store.Profiles()
	if err != nil || !slices.Equal(saved, []settings.Profile{expected}) {
		t.Fatalf("persisted configuration = %+v, err = %v", saved, err)
	}
	if m.current() != session || session.conn != nil || session.profile != expected {
		t.Fatal("the selected session did not retain its edited configuration after disconnecting")
	}

	m.key("delete")
	m.submit(m.form)
	saved, err = store.Profiles()
	if err != nil || len(saved) != 0 || m.current() != nil {
		t.Fatalf("session or saved profile remains after deletion: %+v, err = %v", saved, err)
	}
}
