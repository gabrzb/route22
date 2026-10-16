package tui

import (
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/sftp"
)

type fileMetadata struct {
	size     uint64
	mode     uint32
	hasSize  bool
	hasMode  bool
	modified time.Time
}

func remoteMetadata(entry sftp.Entry) fileMetadata {
	return fileMetadata{size: entry.Size, mode: entry.Mode & 07777, hasSize: entry.HasSize, hasMode: entry.HasMode, modified: entry.Modified}
}

func localMetadata(entry os.DirEntry) fileMetadata {
	info, err := entry.Info()
	if err != nil {
		return fileMetadata{}
	}
	mode := info.Mode()
	bits := uint32(mode.Perm())
	if mode&os.ModeSetuid != 0 {
		bits |= 04000
	}
	if mode&os.ModeSetgid != 0 {
		bits |= 02000
	}
	if mode&os.ModeSticky != 0 {
		bits |= 01000
	}
	m := fileMetadata{mode: bits, hasMode: true, modified: info.ModTime()}
	if info.Size() >= 0 {
		m.size, m.hasSize = uint64(info.Size()), true
	}
	return m
}

type fileLabels struct{ size, modified, permissions string }

func (m fileMetadata) labels(now time.Time) fileLabels {
	l := fileLabels{"—", dateLabel(m.modified, now), "—"}
	if m.hasSize {
		l.size = fileSize(m.size)
	}
	if m.hasMode {
		l.permissions = fmt.Sprintf("%04o", m.mode)
	}
	return l
}

var months = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

// dateLabel follows ls: the time for the last six months, the year otherwise.
// Both forms are 12 columns wide.
func dateLabel(t, now time.Time) string {
	if t.IsZero() {
		return "—"
	}
	t = t.In(now.Location())
	day := fmt.Sprintf("%2d %s", t.Day(), months[t.Month()-1])
	if t.After(now.AddDate(0, -6, 0)) && !t.After(now.Add(time.Hour)) {
		return day + " " + t.Format("15:04")
	}
	return fmt.Sprintf("%s  %d", day, t.Year())
}

const nameMinWidth = 14

// metadataColumns says which optional columns fit beside the size column in a
// pane of the given width, keeping room for names: the date first, then permissions.
func metadataColumns(width int) (date, permissions bool) {
	free := width - 2 - nameMinWidth - 8
	date = free >= 13
	if date {
		free -= 13
	}
	return date, free >= 5
}

func (m fileMetadata) detailLine(width int) string {
	l := m.labels(time.Now())
	size, permissions := l.size, l.permissions
	if m.hasSize && ansi.StringWidth(permissions+" "+size) > width {
		value := float64(m.size)
		for _, unit := range []byte{'B', 'K', 'M', 'G', 'T', 'P', 'E'} {
			if value < 999.5 || unit == 'E' {
				size = fmt.Sprintf("%.0f%c", value, unit)
				break
			}
			value /= 1024
		}
	}
	return permissions + " " + size
}

const fileColumnsMinWidth = 22

type localMetadataResult struct {
	listing uint64
	entries map[int]fileMetadata
}

func (m *Model) loadVisibleLocalMetadata() tea.Cmd {
	l := &m.local
	if !m.browsing() || m.overlay() || !m.fitsTerminal() || l.busy || l.metadataPending || len(l.entries) == 0 {
		return nil
	}

	rect := m.layout().local
	rows := listRows(rect, fileListTop)
	start := windowStart(l.cursor, rows)
	end := min(len(l.entries), start+rows)
	if rect.Dx()-4 < fileColumnsMinWidth {
		start, end = l.cursor, l.cursor+1
	}

	const batchSize = 64
	var pending map[int]os.DirEntry
	for i := start; i < end && len(pending) < batchSize; i++ {
		if _, cached := l.metadata[i]; !cached {
			if pending == nil {
				pending = make(map[int]os.DirEntry)
			}
			pending[i] = l.entries[i]
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if l.metadata == nil {
		l.metadata = make(map[int]fileMetadata)
	}
	l.metadataPending = true
	listing := l.listing
	return func() tea.Msg {
		result := localMetadataResult{listing: listing, entries: make(map[int]fileMetadata, len(pending))}
		for index, entry := range pending {
			result.entries[index] = localMetadata(entry)
		}
		return result
	}
}
