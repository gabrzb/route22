package tui

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
)

// editing is a remote file copied to a private folder for the local editor.
type editing struct {
	remoteDir string // where it goes back
	local     string // the copy, named like the remote file
	sum       [32]byte
}

type editorClosed struct {
	tab  *tab
	edit editing
	err  error
}

// editorCommand is the editor to open a file with: $VISUAL, then $EDITOR,
// which may hold arguments such as "code -w", then the system's.
func editorCommand(file string) *exec.Cmd {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if fields := strings.Fields(os.Getenv(name)); len(fields) > 0 {
			return exec.Command(fields[0], append(fields[1:], file)...)
		}
	}
	if runtime.GOOS == "windows" {
		return exec.Command("notepad", file)
	}
	return exec.Command("vi", file)
}

// editRemote downloads a remote file to edit it locally.
func (m *Model) editRemote(t *tab, e sftp.Entry, target string) tea.Cmd {
	if !e.IsFile() {
		t.report("Select a regular file to edit", nil)
		return nil
	}
	dir := t.browser.dir
	return t.operation(func(c *remote.Connection) result {
		tmp, err := os.MkdirTemp("", "route22-edit-*")
		if err != nil {
			return result{err: err}
		}
		local := filepath.Join(tmp, e.Name)
		if err := c.Download(target, local, nil, false); err != nil {
			_ = os.RemoveAll(tmp)
			return result{err: err}
		}
		data, err := os.ReadFile(local)
		if err != nil {
			_ = os.RemoveAll(tmp)
			return result{err: err}
		}
		return result{label: "Editing " + e.Name, edit: &editing{remoteDir: dir, local: local, sum: sha256.Sum256(data)}}
	})
}

// openEditor hands the terminal to the editor until it exits.
func openEditor(t *tab, edit editing) tea.Cmd {
	return tea.ExecProcess(editorCommand(edit.local), func(err error) tea.Msg {
		return editorClosed{tab: t, edit: edit, err: err}
	})
}

// finishEditing uploads the file when the editor changed it, replacing the
// remote one, and removes the local copy once it is no longer needed.
func (m *Model) finishEditing(msg editorClosed) tea.Cmd {
	t, edit := msg.tab, msg.edit
	cleanup := func() { _ = os.RemoveAll(filepath.Dir(edit.local)) }
	data, err := os.ReadFile(edit.local)
	switch {
	case msg.err != nil:
		cleanup()
		t.report("", fmt.Errorf("the editor failed: %w", msg.err))
		return nil
	case err != nil:
		cleanup()
		t.report("", err)
		return nil
	case bytes.Equal(edit.sum[:], sha256Sum(data)):
		cleanup()
		t.report("No changes to "+filepath.Base(edit.local), nil)
		return nil
	}
	if transferReady(t) != nil || t.browser.dir != edit.remoteDir {
		// Keep the copy, so the changes are not lost.
		t.report("", errors.New("the remote folder changed; your edit is kept at "+edit.local))
		return nil
	}
	cmd, err := m.queueTransfer(t, transferJob{name: filepath.Base(edit.local), upload: true,
		work: func(c *remote.Connection, progress *remote.Progress) result {
			err := c.Upload(edit.local, edit.remoteDir, progress, true)
			if err == nil {
				cleanup()
			} else {
				err = fmt.Errorf("%w; your edit is kept at %s", err, edit.local)
			}
			files, refreshErr := c.Files.ReadDir(edit.remoteDir)
			return result{dir: edit.remoteDir, entries: files, label: "Saved " + filepath.Base(edit.local), err: err, refreshErr: refreshErr}
		}})
	if err != nil {
		t.report("", fmt.Errorf("%w; your edit is kept at %s", err, edit.local))
	}
	return cmd
}

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
