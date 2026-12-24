package tui

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabrzb/route22/internal/sftp"
)

func TestFailedEditorKeepsTheChanges(t *testing.T) {
	for _, tt := range []struct {
		name, saved string
		kept        bool
	}{{"changed", "after", true}, {"unchanged", "before", false}} {
		t.Run(tt.name, func(t *testing.T) {
			m, session := browsingModel()
			local := filepath.Join(t.TempDir(), "edit", "a.log")
			if err := os.MkdirAll(filepath.Dir(local), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(local, []byte(tt.saved), 0o600); err != nil {
				t.Fatal(err)
			}
			m.Update(editorClosed{tab: session, err: errors.New("exit status 1"),
				edit: editing{remoteDir: "/srv", local: local, sum: sha256.Sum256([]byte("before"))}})
			if _, err := os.Stat(local); (err == nil) != tt.kept {
				t.Fatalf("kept = %v, want %v", err == nil, tt.kept)
			}
			if session.transfer != nil || strings.Contains(session.notice.text, local) != tt.kept {
				t.Fatalf("notice = %q", session.notice.text)
			}
		})
	}
}

func TestEditNoticesChangesOnTheServer(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	edit := editing{original: sftp.Entry{Name: "a", Size: 3, Modified: at}}
	if edit.changedSince(sftp.Entry{Name: "a", Size: 3, Modified: at}) {
		t.Fatal("the same file has not changed")
	}
	if !edit.changedSince(sftp.Entry{Name: "a", Size: 4, Modified: at}) ||
		!edit.changedSince(sftp.Entry{Name: "a", Size: 3, Modified: at.Add(time.Second)}) {
		t.Fatal("another size or time means the file changed")
	}
}

func TestFailedUploadSaysWhereTheEditIs(t *testing.T) {
	err := keptEdit(editing{local: "/tmp/route22-edit-1/a.log"}, errors.New("SFTP 3: Permission denied"))
	if got := plainError(err); got != "your edit is kept at /tmp/route22-edit-1/a.log: permission denied" {
		t.Fatalf("notice = %q", got)
	}
}
