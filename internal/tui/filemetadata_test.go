package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

type countedEntry struct {
	os.DirEntry
	calls *int
}

func (e countedEntry) Info() (os.FileInfo, error) {
	(*e.calls)++
	return e.DirEntry.Info()
}

func TestLocalMetadataLoadsOnlyVisibleEntriesAndReusesThem(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		path := filepath.Join(dir, fmt.Sprintf("%02d.txt", i))
		if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := readLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for i, entry := range entries {
		entries[i] = countedEntry{entry, &calls}
	}

	m := &Model{width: 80, height: 16, tabs: []*tab{{showSFTP: true}}}
	_, load := m.Update(localResult{dir: dir, entries: entries})
	if load == nil || calls != 0 {
		t.Fatal("file metadata should be requested outside the event loop")
	}
	_, next := m.Update(load())
	if want := listRows(m.layout().local, fileListTop); calls != want || next != nil {
		t.Fatalf("read %d entries, expected only the %d visible rows", calls, want)
	}
	size, permissions := m.local.metadata[0].labels()
	if size != "3 B" || permissions != "0600" {
		t.Fatalf("metadata = %s, %s", size, permissions)
	}
	_, again := m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	if again != nil {
		t.Fatal("visible metadata should be reused without another read")
	}
}
