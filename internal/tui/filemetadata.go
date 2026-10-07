package tui

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/sftp"
)

type fileMetadata struct {
	size    uint64
	mode    uint32
	hasSize bool
	hasMode bool
}

func remoteMetadata(entry sftp.Entry) fileMetadata {
	return fileMetadata{size: entry.Size, mode: entry.Mode & 07777, hasSize: entry.HasSize, hasMode: entry.HasMode}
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
	m := fileMetadata{mode: bits, hasMode: true}
	if info.Size() >= 0 {
		m.size, m.hasSize = uint64(info.Size()), true
	}
	return m
}

func (m fileMetadata) labels() (size, permissions string) {
	size, permissions = "—", "—"
	if m.hasSize {
		size = fileSize(m.size)
	}
	if m.hasMode {
		permissions = fmt.Sprintf("%04o", m.mode)
	}
	return size, permissions
}

func (m fileMetadata) detailLine(width int) string {
	size, permissions := m.labels()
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
