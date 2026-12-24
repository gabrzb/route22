package tui

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
