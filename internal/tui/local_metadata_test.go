package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/components"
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
	entries, err := remote.ReadLocalDir(dir)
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
	if want := components.ListRows(m.layout().local, components.FileListTop); calls != want || next != nil {
		t.Fatalf("read %d entries, expected only the %d visible rows", calls, want)
	}
	// Windows reports only the read-only attribute, so a writable file is 0666.
	wantPermissions := "0600"
	if runtime.GOOS == "windows" {
		wantPermissions = "0666"
	}
	if l := m.local.metadata[0].Labels(time.Now()); l.Size != "3 B" || l.Permissions != wantPermissions || l.Modified == "—" {
		t.Fatalf("metadata = %+v", l)
	}
	_, again := m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	if again != nil {
		t.Fatal("visible metadata should be reused without another read")
	}
}
