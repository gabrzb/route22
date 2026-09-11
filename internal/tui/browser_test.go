package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ssh-client/internal/remote"
	"ssh-client/internal/sftp"
)

func TestTransferUsesFocusedPane(t *testing.T) {
	local := t.TempDir()
	source := filepath.Join(local, "enviar.txt")
	if err := os.WriteFile(source, []byte("conteúdo local"), 0600); err != nil {
		t.Fatal(err)
	}
	m := &Model{width: 80, height: 24, focus: localPane, tabs: []*tab{{
		conn:    &remote.Connection{Files: new(sftp.Client)},
		dir:     "/destino",
		entries: []sftp.Entry{{Name: "baixar.txt", Mode: 0100000}},
	}}}
	m.Update(m.loadLocal(local)())

	m.key("f5")
	if f := m.form; f == nil || f.action != uploadAction || f.target != source {
		t.Fatalf("local copy did not choose the selected local file: %+v", f)
	}
	m.form = nil
	m.key("tab")
	m.key("f5")
	if f := m.form; f == nil || f.action != downloadAction || f.target != "/destino/baixar.txt" ||
		f.fields[0].input.Value() != filepath.Join(local, "baixar.txt") {
		t.Fatalf("remote copy did not propose the visible local folder: %+v", f)
	}
}

func TestDisconnectKeepsTabAndIgnoresPreviousAttempt(t *testing.T) {
	m := &Model{ctx: context.Background(), width: 80, height: 24}
	m.connect(remote.Options{Host: "servidor.test", Port: "22", User: "deploy"}, nil)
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
