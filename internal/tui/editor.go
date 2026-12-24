package tui

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/localfs"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
)

// editing is a remote file copied to a private folder for the local editor.
type editing struct {
	remoteDir string // where it goes back
	local     string // the copy, named like the remote file
	sum       [32]byte
	original  sftp.Entry // the remote file when it was copied
}

// changedSince reports whether the remote file is no longer the one copied.
func (e editing) changedSince(now sftp.Entry) bool {
	return now.Size != e.original.Size || !now.Modified.Equal(e.original.Modified)
}

type editorClosed struct {
	tab  *tab
	edit editing
	err  error
}

// editRemote downloads a remote file to edit it locally.
func (m *Model) editRemote(t *tab, e sftp.Entry, target string) tea.Cmd {
	if !e.IsFile() {
		t.report("Select a regular file to edit", nil)
		return nil
	}
	dir := t.browser.dir
	return t.operation(func(c *remote.Connection) result {
		original, err := c.Files.Stat(target)
		if err != nil {
			return result{err: err}
		}
		tmp, err := os.MkdirTemp("", "route22-edit-*")
		if err != nil {
			return result{err: err}
		}
		local, err := localfs.JoinInside(tmp, e.Name)
		if err != nil {
			_ = os.RemoveAll(tmp)
			return result{err: err}
		}
		if err := c.Download(target, local, nil, false); err != nil {
			_ = os.RemoveAll(tmp)
			return result{err: err}
		}
		data, err := os.ReadFile(local)
		if err != nil {
			_ = os.RemoveAll(tmp)
			return result{err: err}
		}
		return result{label: "Editing " + e.Name, edit: &editing{remoteDir: dir, local: local, sum: sha256.Sum256(data), original: original}}
	})
}

// openEditor hands the terminal to the editor until it exits.
func openEditor(t *tab, edit editing) tea.Cmd {
	return tea.ExecProcess(localfs.EditorCommand(edit.local), func(err error) tea.Msg {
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
	case err != nil:
		cleanup()
		t.report("", errors.Join(msg.err, err))
		return nil
	case msg.err != nil && !bytes.Equal(edit.sum[:], sha256Sum(data)):
		// It may have failed after saving. Uploading is not safe, as vim's :cq
		// fails on purpose, but neither is dropping the changes.
		t.report("", fmt.Errorf("the editor failed, your edit is kept at %s: %w", edit.local, msg.err))
		return nil
	case msg.err != nil:
		cleanup()
		t.report("", fmt.Errorf("the editor failed: %w", msg.err))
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
			now, err := c.Files.Stat(path.Join(edit.remoteDir, filepath.Base(edit.local)))
			if err == nil && edit.changedSince(now) {
				err = errors.New("the file changed on the server while you edited it")
			}
			if err == nil {
				err = c.Upload(edit.local, edit.remoteDir, progress, true)
			}
			if err == nil {
				cleanup()
			} else {
				err = keptEdit(edit, err)
			}
			files, refreshErr := c.Files.ReadDir(edit.remoteDir)
			return result{dir: edit.remoteDir, entries: files, label: "Saved " + filepath.Base(edit.local), err: err, refreshErr: refreshErr}
		}})
	if err != nil {
		t.report("", keptEdit(edit, err))
	}
	return cmd
}

// keptEdit names the local copy before the cause, where plainError keeps it.
func keptEdit(edit editing, err error) error {
	return fmt.Errorf("your edit is kept at %s: %w", edit.local, err)
}

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
