package tui

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/localfs"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/form"
)

// remoteBrowser is the folder the Remote pane of a session shows.
type remoteBrowser struct {
	dir     string
	entries []sftp.Entry
	cursor  int
	marked  map[string]bool // names marked with Space, for actions on several
	all     []sftp.Entry    // the whole listing, which view arranges into entries
	view    filelist.View
}

func (b *remoteBrowser) reset() { *b = remoteBrowser{} }

// show replaces the listing. The cursor keeps its place while the folder stays the same.
func (b *remoteBrowser) show(dir string, entries []sftp.Entry) {
	if dir != b.dir {
		b.cursor, b.marked = 0, nil
	}
	b.dir, b.all = dir, entries
	b.entries = filelist.Arrange(b.view, b.all, filelist.RemoteFacts)
	b.cursor = min(b.cursor, max(0, len(b.entries)-1))
}

// rearrange shows the listing again after its view changed.
func (b *remoteBrowser) rearrange() {
	b.entries, b.cursor = filelist.Arrange(b.view, b.all, filelist.RemoteFacts), 0
}

// remoteReady reports whether the remote folder can take an operation now.
func remoteReady(t *tab) error {
	if t == nil || t.conn == nil || t.conn.Files == nil || t.busy || t.browser.dir == "" {
		return errors.New("the remote folder is no longer available")
	}
	return nil
}

func validName(name string) error {
	if !sftp.ValidName(name) {
		return errors.New("enter a name without slashes, other than . and ..")
	}
	return nil
}

func (m *Model) fileKey(t *tab, key string) tea.Cmd {
	if t.browser.dir == "" {
		if key == "r" {
			return t.list(t.conn.Home)
		}
		return nil
	}
	if cursor, ok := moveCursor(key, t.browser.cursor, len(t.browser.entries), components.ListRows(m.layout().remote, components.FileListTop)); ok {
		t.browser.cursor = cursor
		return nil
	}
	if cmd, ok := m.viewKey(&t.browser.view, key, t.browser.rearrange); ok {
		return cmd
	}
	switch key {
	case "backspace", "left":
		return t.list(path.Dir(t.browser.dir))
	case "r":
		return t.list(t.browser.dir)
	case "g":
		return m.start(&form.Form{Title: "Go to folder", Fields: []form.Field{form.Input("Remote path", "", false)},
			OnSubmit: form.OneValue(func(target string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				if !path.IsAbs(target) {
					target = path.Join(t.browser.dir, target)
				}
				return t.list(target), nil
			})})
	case "m":
		return m.start(&form.Form{Title: "Create folder", Fields: []form.Field{form.Input("Name", "", false)},
			OnSubmit: form.OneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				dir := path.Join(t.browser.dir, name)
				return t.change("Folder created", func(c *remote.Connection) error { return c.Files.Mkdir(dir) }), nil
			})})
	case "u":
		return m.start(&form.Form{Title: "Upload file or folder",
			Fields: []form.Field{form.Input("Local path", "", false), form.Checkbox(replaceLabel, false)},
			OnSubmit: func(values []string) (tea.Cmd, error) {
				if values[0] == "" {
					return nil, errors.New("fill in the local path")
				}
				return m.upload(t, []string{values[0]}, values[1] != "")
			}})
	case "space":
		toggleMark(&t.browser.marked, t.browser.entries, t.browser.cursor, func(e sftp.Entry) string { return e.Name })
		t.browser.cursor = min(t.browser.cursor+1, max(0, len(t.browser.entries)-1))
	case "d", "f5", "delete":
		if len(t.browser.marked) > 0 {
			return m.markedRemoteKey(t, key)
		}
		if len(t.browser.entries) > 0 {
			return m.entryKey(t, t.browser.entries[t.browser.cursor], key)
		}
	default:
		if len(t.browser.entries) > 0 {
			return m.entryKey(t, t.browser.entries[t.browser.cursor], key)
		}
	}
	return nil
}

// queueKey handles the remote pane while files transfer: moving through the
// listing and queuing downloads and uploads.
func (m *Model) queueKey(t *tab, key string) tea.Cmd {
	switch key {
	case "d", "f5", "u", "space":
		return m.fileKey(t, key)
	}
	if cursor, ok := moveCursor(key, t.browser.cursor, len(t.browser.entries), components.ListRows(m.layout().remote, components.FileListTop)); ok {
		t.browser.cursor = cursor
	}
	return nil
}

// upload sends local files or folders to the remote folder open now, or
// queues them behind the transfer running.
func (m *Model) upload(t *tab, sources []string, replace bool) (tea.Cmd, error) {
	if err := transferReady(t); err != nil {
		return nil, err
	}
	dir := t.browser.dir
	return m.queueTransfer(t, transferJob{name: batchName(sources, filepath.Base), upload: true,
		work: func(c *remote.Connection, progress *remote.Progress) result {
			if err := eachTransfer(sources, progress, func(source string, p *remote.Progress) error {
				return c.Upload(source, dir, p, replace)
			}); err != nil {
				return result{err: err}
			}
			files, err := c.Files.ReadDir(dir)
			return result{dir: dir, entries: files, label: "Upload complete", refreshErr: err}
		}})
}

func (m *Model) entryKey(t *tab, e sftp.Entry, key string) tea.Cmd {
	target := path.Join(t.browser.dir, e.Name)
	switch key {
	case "enter":
		switch {
		case e.IsDir():
			return t.list(target)
		case e.IsFile():
			return t.operation(func(c *remote.Connection) result {
				content, truncated, err := c.Preview(target)
				return result{label: e.Name, preview: &filePreview{content, truncated}, err: err}
			})
		default:
			t.report("The selected item is neither a folder nor a regular file", nil)
		}
	case "d", "f5":
		if !e.IsFile() && !e.IsDir() {
			t.report("Select a regular file or a folder to download", nil)
			return nil
		}
		dest := ""
		if m.local.dir != "" {
			candidate, err := localfs.JoinInside(m.local.dir, e.Name)
			// Prefill only when the terminal can present the full path faithfully.
			if err == nil && len(candidate) <= 4096 && candidate == components.SafeLine(candidate) && sftp.ValidName(e.Name) {
				dest = candidate
			}
		}
		title := "Download file"
		if e.IsDir() {
			title = "Download folder"
		}
		return m.start(&form.Form{Title: title,
			Fields: []form.Field{form.Input("Save as (local path)", dest, false), form.Checkbox(replaceLabel, false)},
			OnSubmit: func(values []string) (tea.Cmd, error) {
				dest, replace := values[0], values[1] != ""
				if dest == "" {
					return nil, errors.New("fill in the local path")
				}
				// Download adds the size it finds to the progress total.
				return m.queueTransfer(t, transferJob{name: e.Name,
					work: func(c *remote.Connection, progress *remote.Progress) result {
						err := c.Download(target, dest, progress, replace)
						return result{label: "Download complete", err: err, refreshLocal: err == nil}
					}})
			}})
	case "a":
		return m.chmodForm(t, e, target)
	case "E":
		return m.editRemote(t, e, target)
	case "f2":
		name := e.Name
		if components.SafeLine(name) != name {
			name = ""
		}
		return m.start(&form.Form{Title: "Rename item", Fields: []form.Field{form.Input("New name", name, false)},
			OnSubmit: form.OneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				renamed := path.Join(t.browser.dir, name)
				return t.change("Item renamed", func(c *remote.Connection) error { return c.Files.Rename(target, renamed) }), nil
			})})
	case "delete":
		if e.IsDir() {
			// Count first, so the confirmation says what deleting removes.
			return t.operation(func(c *remote.Connection) result {
				n, err := c.CountTree(target)
				return result{err: err, deleteDir: target, deleteCount: n, label: e.Name}
			})
		}
		return m.start(&form.Form{Title: "Delete " + e.Name,
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				return t.change("Item deleted", func(c *remote.Connection) error { return c.Files.Remove(target, false) }), nil
			}})
	}
	return nil
}

func (t *tab) list(dir string) tea.Cmd {
	return t.operation(func(c *remote.Connection) result {
		canonical, err := c.Files.RealPath(dir)
		if err != nil {
			return result{err: err}
		}
		files, err := c.Files.ReadDir(canonical)
		return result{dir: canonical, entries: files, label: fmt.Sprintf("%d items", len(files)), err: err}
	})
}

func (t *tab) change(label string, work func(*remote.Connection) error) tea.Cmd {
	dir := t.browser.dir
	return t.operation(func(c *remote.Connection) result {
		if err := work(c); err != nil {
			return result{err: err}
		}
		files, err := c.Files.ReadDir(dir)
		return result{dir: dir, entries: files, label: label, refreshErr: err}
	})
}

// closeSFTP forgets a channel that failed, keeping SSH open so SFTP can be reopened.
func (m *Model) closeSFTP(t *tab) {
	t.dropQueue()
	t.conn.Files = nil
	t.browser.reset()
	if t.showSFTP && m.current() == t {
		m.focus = sessionPane
	}
	t.showSFTP = false
}

func (m *Model) finishOperation(msg result) tea.Cmd {
	var refresh tea.Cmd
	if msg.refreshLocal {
		refresh = m.refreshLocal()
	}
	t := m.find(msg.id)
	if t == nil || t.conn == nil {
		return refresh
	}
	finished := t.transfer
	t.busy, t.transfer = false, nil
	t.report(msg.label, msg.err)
	if finished != nil && errors.Is(msg.err, remote.ErrCanceled) {
		t.report("Canceled "+finished.name, nil)
	}
	if msg.refreshErr != nil {
		t.report("", fmt.Errorf("%s. Could not refresh the list: %w", msg.label, msg.refreshErr))
	}
	if t.conn.Files != nil && t.conn.Files.Err() != nil {
		m.closeSFTP(t)
		return refresh
	}
	var next tea.Cmd
	if finished != nil {
		failed := t.notice
		if next = t.nextTransfer(); next != nil && failed.failed {
			// The next transfer's notice replaces the tab's, so the failure
			// shows as the app's.
			m.settingsNotice = newNotice(finished.name+": "+failed.text, nil)
			m.settingsNotice.failed = true
		}
	}
	if msg.dir != "" && msg.err == nil && msg.refreshErr == nil {
		t.browser.show(msg.dir, msg.entries)
	}
	if msg.preview != nil && msg.err == nil && m.current() == t && t.showSFTP && m.focus == remotePane {
		m.openPreview(msg.label, msg.preview.content, msg.preview.truncated)
	}
	if msg.edit != nil && msg.err == nil {
		next = tea.Batch(next, openEditor(t, *msg.edit))
	}
	if msg.deleteDir != "" && msg.err == nil && m.current() == t && !m.hasOverlay() {
		next = tea.Batch(next, m.confirmDeleteFolder(t, msg.label, msg.deleteDir, msg.deleteCount))
	}
	return tea.Batch(refresh, next)
}

// result reports a finished remote operation. A listing sets dir and entries.
type result struct {
	id           int
	label        string
	dir          string
	entries      []sftp.Entry
	err          error
	refreshErr   error
	preview      *filePreview
	refreshLocal bool
	// deleteDir is a folder counted before deleting it, with deleteCount items.
	deleteDir   string
	deleteCount int
	edit        *editing // a file downloaded to open in the local editor
}

type filePreview struct {
	content   string
	truncated bool
}

func (t *tab) operation(work func(*remote.Connection) result) tea.Cmd {
	t.busy = true
	t.report("Operation in progress…", nil)
	id, c := t.generation, t.conn
	return func() tea.Msg {
		r := work(c)
		r.id = id
		return r
	}
}
