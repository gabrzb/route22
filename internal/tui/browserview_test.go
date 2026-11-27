package tui

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/sftp"
)

func names(entries []sftp.Entry) string {
	var n []string
	for _, e := range entries {
		n = append(n, e.Name)
	}
	return strings.Join(n, " ")
}

func TestRemotePaneFiltersSortsAndHidesDotfiles(t *testing.T) {
	m, session := browsingModel()
	now := time.Now()
	session.browser.show("/srv", []sftp.Entry{
		{Name: "small.txt", Mode: 0o100644, Size: 10, Modified: now.Add(-time.Hour)},
		{Name: ".env", Mode: 0o100600, Size: 5, Modified: now.Add(-2 * time.Hour)},
		{Name: "Big.LOG", Mode: 0o100644, Size: 900, Modified: now.Add(-3 * time.Hour)},
		{Name: "logs", Mode: 0o040755, Modified: now},
	})
	if got := names(session.browser.entries); got != "logs .env Big.LOG small.txt" {
		t.Fatalf("by name = %q", got)
	}
	press(m, tea.Key{Code: 'S', Text: "S"})
	if got := names(session.browser.entries); got != "logs Big.LOG small.txt .env" {
		t.Fatalf("by size = %q", got)
	}
	press(m, tea.Key{Code: 'S', Text: "S"})
	if got := names(session.browser.entries); got != "logs small.txt .env Big.LOG" {
		t.Fatalf("by date = %q", got)
	}
	press(m, tea.Key{Code: '.', Text: "."})
	if got := names(session.browser.entries); strings.Contains(got, ".env") {
		t.Fatalf("dotfiles should hide: %q", got)
	}
	press(m, tea.Key{Code: '/', Text: "/"})
	m.form.Fields[0].SetValue("log")
	m.submit(m.form)
	if got := names(session.browser.entries); got != "logs Big.LOG" {
		t.Fatalf("filtered = %q", got)
	}
	if got := session.browser.view.describe(); got != " · by date · no dotfiles · /log" {
		t.Fatalf("describe = %q", got)
	}
	// A new listing of the folder keeps the view.
	session.browser.show("/srv", session.browser.all)
	if got := names(session.browser.entries); got != "logs Big.LOG" {
		t.Fatalf("relisted = %q", got)
	}
}

func TestEditedFilesGoBackOnlyWhenChanged(t *testing.T) {
	m, session := browsingModel()
	local := filepath.Join(t.TempDir(), "app.conf")
	if err := os.WriteFile(local, []byte("port = 80"), 0o600); err != nil {
		t.Fatal(err)
	}
	edit := editing{remoteDir: "/srv", local: local, sum: sha256.Sum256([]byte("port = 80"))}
	m.finishEditing(editorClosed{tab: session, edit: edit})
	if session.transfer != nil || !strings.HasPrefix(session.notice.text, "No changes") {
		t.Fatalf("an unchanged file should not upload: %q", session.notice.text)
	}
	if _, err := os.Stat(filepath.Dir(local)); !os.IsNotExist(err) {
		t.Fatal("the local copy should be removed")
	}

	local = filepath.Join(t.TempDir(), "app.conf")
	if err := os.WriteFile(local, []byte("port = 8080"), 0o600); err != nil {
		t.Fatal(err)
	}
	edit.local = local
	m.finishEditing(editorClosed{tab: session, edit: edit})
	if session.transfer == nil || !session.transfer.upload || session.transfer.name != "app.conf" {
		t.Fatal("a changed file should upload back")
	}
}

func TestEditorComesFromTheEnvironment(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "code -w")
	cmd := editorCommand("/tmp/f")
	if len(cmd.Args) != 3 || cmd.Args[0] != "code" || cmd.Args[1] != "-w" || cmd.Args[2] != "/tmp/f" {
		t.Fatalf("args = %q", cmd.Args)
	}
}
