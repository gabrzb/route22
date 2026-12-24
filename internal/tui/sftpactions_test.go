package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
)

func browsingModel() (*Model, *tab) {
	session := &tab{conn: &remote.Connection{Files: &sftp.Client{}}, showSFTP: true, generation: 1}
	session.browser.show("/srv", []sftp.Entry{
		{Name: "app", Mode: 0o040755, HasMode: true},
		{Name: "a.log", Mode: 0o100644, HasMode: true},
		{Name: "b.log", Mode: 0o100600, HasMode: true},
	})
	m := &Model{width: 100, height: 30, focus: remotePane, tabs: []*tab{session}}
	m.local.dir = "/home/me"
	return m, session
}

func press(m *Model, key tea.Key) { m.Update(tea.KeyPressMsg(key)) }

func TestSpaceMarksEntriesForOneAction(t *testing.T) {
	m, session := browsingModel()
	press(m, tea.Key{Code: tea.KeyDown})
	press(m, tea.Key{Code: tea.KeySpace})
	press(m, tea.Key{Code: tea.KeySpace})
	if len(session.browser.marked) != 2 || !session.browser.marked["a.log"] || !session.browser.marked["b.log"] {
		t.Fatalf("marked = %v", session.browser.marked)
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "✓ a.log") {
		t.Fatalf("marked entries should show:\n%s", view)
	}
	press(m, tea.Key{Code: 'd', Text: "d"})
	if m.form == nil || m.form.Title != "Download 2 items" || m.form.Fields[0].Value() != "/home/me" {
		t.Fatalf("form = %+v", m.form)
	}
	m.submit(m.form)
	if session.transfer == nil || session.transfer.name != "2 items" || session.browser.marked != nil {
		t.Fatal("submitting should start one transfer for the marked items")
	}
}

func TestDeletingAFolderSaysWhatItRemoves(t *testing.T) {
	m, session := browsingModel()
	press(m, tea.Key{Code: tea.KeyDelete})
	if !session.busy || m.form != nil {
		t.Fatal("deleting a folder should count its contents first")
	}
	m.Update(result{id: 1, deleteDir: "/srv/app", deleteCount: 12, label: "app"})
	if m.form == nil || m.form.Title != "Delete the folder app and the 12 items in it" {
		t.Fatalf("confirmation = %+v", m.form)
	}
}

func TestPermissionsAreTypedInOctal(t *testing.T) {
	m, _ := browsingModel()
	press(m, tea.Key{Code: tea.KeyDown})
	press(m, tea.Key{Code: 'a', Text: "a"})
	if m.form == nil || m.form.Fields[0].Value() != "0644" {
		t.Fatalf("the form should show the current mode: %+v", m.form)
	}
	m.form.Fields[0].SetValue("0999")
	m.submit(m.form)
	if m.form == nil || m.form.Err == nil {
		t.Fatal("a mode that is not octal should be refused")
	}
	m.form.Fields[0].SetValue("640")
	m.submit(m.form)
	if m.form != nil {
		t.Fatal("a valid mode should be applied")
	}
}

func TestMarkedFoldersHiddenByAFilterAreStillFolders(t *testing.T) {
	m, session := browsingModel()
	press(m, tea.Key{Code: tea.KeySpace}) // the folder app
	session.browser.view.Filter = "log"
	session.browser.rearrange()
	if got := remoteFolders(session); !got["app"] || got["a.log"] {
		t.Fatalf("folders = %v", got)
	}
}
