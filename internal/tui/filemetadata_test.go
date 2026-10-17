package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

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
	// Windows reports only the read-only attribute, so a writable file is 0666.
	wantPermissions := "0600"
	if runtime.GOOS == "windows" {
		wantPermissions = "0666"
	}
	if l := m.local.metadata[0].labels(time.Now()); l.size != "3 B" || l.permissions != wantPermissions || l.modified == "—" {
		t.Fatalf("metadata = %+v", l)
	}
	_, again := m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	if again != nil {
		t.Fatal("visible metadata should be reused without another read")
	}
}

func TestDateLabelAndColumns(t *testing.T) {
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 11, 27, 9, 5, 0, 0, time.UTC), "27 nov 09:05"},
		{time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), " 1 jun 00:00"},
		{time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), " 1 mai  2026"},
		{time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), " 3 jan  2027"},
		{time.Time{}, "—"},
	} {
		if got := dateLabel(tt.t, now); got != tt.want {
			t.Errorf("dateLabel(%v) = %q, want %q", tt.t, got, tt.want)
		}
	}
	for _, tt := range []struct {
		width            int
		date, permission bool
	}{{24, false, false}, {30, false, true}, {37, true, false}, {41, true, false}, {42, true, true}} {
		if date, permission := metadataColumns(tt.width); date != tt.date || permission != tt.permission {
			t.Errorf("metadataColumns(%d) = %v, %v", tt.width, date, permission)
		}
	}
}
