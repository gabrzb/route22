package tui

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/localfs"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
	"github.com/gabrzb/route22/internal/tui/form"
)

const replaceLabel = "Replace if it exists"

// toggleMark marks or unmarks the entry at cursor, by name.
func toggleMark[E any](marked *map[string]bool, entries []E, cursor int, name func(E) string) {
	if cursor >= len(entries) {
		return
	}
	if *marked == nil {
		*marked = map[string]bool{}
	}
	n := name(entries[cursor])
	if (*marked)[n] {
		delete(*marked, n)
	} else {
		(*marked)[n] = true
	}
}

// markedPaths joins the marked names to dir, sorted.
func markedPaths(dir string, marked map[string]bool) []string {
	var paths []string
	for _, name := range slices.Sorted(maps.Keys(marked)) {
		paths = append(paths, filepath.Join(dir, name))
	}
	return paths
}

// batchName names a transfer: the item, or how many.
func batchName(items []string, base func(string) string) string {
	if len(items) == 1 {
		return base(items[0])
	}
	return fmt.Sprintf("%d items", len(items))
}

// eachTransfer runs a transfer per item, sharing progress, and stops at the
// first that fails.
func eachTransfer(items []string, progress *remote.Progress, transfer func(string, *remote.Progress) error) error {
	for _, item := range items {
		if err := transfer(item, progress); err != nil {
			if len(items) == 1 {
				return err
			}
			return fmt.Errorf("%s: %w", filepath.Base(item), err)
		}
	}
	return nil
}

// remoteFolders says which names of the remote folder are folders, including
// those a filter hides, which may still be marked.
func remoteFolders(t *tab) map[string]bool {
	isDir := map[string]bool{}
	for _, e := range t.browser.all {
		isDir[e.Name] = e.IsDir()
	}
	return isDir
}

// markedRemoteKey downloads or deletes every marked remote entry.
func (m *Model) markedRemoteKey(t *tab, key string) tea.Cmd {
	names := slices.Sorted(maps.Keys(t.browser.marked))
	dir := t.browser.dir
	isDir := remoteFolders(t)
	if key == "delete" {
		return m.start(&form.Form{Title: fmt.Sprintf("Delete %d items, with everything in the folders among them", len(names)),
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				t.browser.marked = nil
				return t.change("Items deleted", func(c *remote.Connection) error {
					for _, name := range names {
						if err := c.RemoveAll(path.Join(dir, name), isDir[name]); err != nil {
							return fmt.Errorf("%s: %w", name, err)
						}
					}
					return nil
				}), nil
			}})
	}
	return m.start(&form.Form{Title: fmt.Sprintf("Download %d items", len(names)),
		Fields: []form.Field{form.Input("Into local folder", m.local.dir, false), form.Checkbox(replaceLabel, false)},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			folder, replace := values[0], values[1] != ""
			if folder == "" {
				return nil, errors.New("fill in the local folder")
			}
			t.browser.marked = nil
			return m.queueTransfer(t, transferJob{name: batchName(names, path.Base),
				work: func(c *remote.Connection, progress *remote.Progress) result {
					err := eachTransfer(names, progress, func(name string, p *remote.Progress) error {
						local, err := localfs.JoinInside(folder, name)
						if err != nil {
							return err
						}
						return c.Download(path.Join(dir, name), local, p, replace)
					})
					return result{label: "Download complete", err: err, refreshLocal: true}
				}})
		}})
}

// confirmDeleteFolder asks before deleting a folder, saying how much is in it.
func (m *Model) confirmDeleteFolder(t *tab, name, dir string, count int) tea.Cmd {
	title := "Delete the empty folder " + name
	if count > 0 {
		title = fmt.Sprintf("Delete the folder %s and the %d items in it", name, count)
	}
	return m.start(&form.Form{Title: title,
		OnSubmit: func([]string) (tea.Cmd, error) {
			if err := remoteReady(t); err != nil {
				return nil, err
			}
			return t.change("Folder deleted", func(c *remote.Connection) error { return c.RemoveAll(dir, true) }), nil
		}})
}

// chmodForm changes the permission bits of a remote entry, in octal.
func (m *Model) chmodForm(t *tab, e sftp.Entry, target string) tea.Cmd {
	value := ""
	if e.HasMode {
		value = fmt.Sprintf("%04o", e.Mode&07777)
	}
	return m.start(&form.Form{Title: "Permissions of " + e.Name,
		Fields: []form.Field{form.Input("Mode (octal)", value, false).WithPlaceholder("Such as 0644 or 0755")},
		OnSubmit: form.OneValue(func(value string) (tea.Cmd, error) {
			mode, err := strconv.ParseUint(strings.TrimSpace(value), 8, 32)
			if err != nil || mode > 07777 {
				return nil, errors.New("enter the mode in octal, from 0000 to 7777")
			}
			if err := remoteReady(t); err != nil {
				return nil, err
			}
			return t.change("Permissions changed", func(c *remote.Connection) error { return c.Files.Chmod(target, uint32(mode)) }), nil
		})})
}
