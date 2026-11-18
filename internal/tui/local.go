package tui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/form"
)

type localBrowser struct {
	metadata        map[int]filelist.Metadata
	listing         uint64
	metadataPending bool
	dir             string
	entries         []os.DirEntry
	cursor          int
	busy            bool
	refresh         bool
	notice          notice
}

type localResult struct {
	dir       string
	entries   []os.DirEntry
	err       error
	title     string
	content   string
	truncated bool
}

func readLocal(dir string) ([]os.DirEntry, error) {
	f, err := os.OpenFile(dir, os.O_RDONLY|dirFlags, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	const maxEntries = 20_000
	entries, err := f.ReadDir(maxEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > maxEntries {
		return nil, errors.New("listing has more than 20,000 entries")
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name(), b.Name())
	})
	return entries, nil
}

func (m *Model) loadLocalHome() tea.Cmd {
	dir, err := os.UserHomeDir()
	if err != nil {
		dir = "."
	}
	return m.loadLocal(dir)
}

func (m *Model) loadLocal(dir string) tea.Cmd {
	m.local.busy = true
	m.local.notice = notice{}
	return func() tea.Msg {
		absolute, err := filepath.Abs(dir)
		if err != nil {
			return localResult{err: err}
		}
		entries, err := readLocal(absolute)
		return localResult{dir: absolute, entries: entries, err: err}
	}
}

func (m *Model) refreshLocal() tea.Cmd {
	if m.local.dir == "" {
		return nil
	}
	if m.local.busy {
		m.local.refresh = true
		return nil
	}
	return m.loadLocal(m.local.dir)
}

func (m *Model) finishLocal(msg localResult) tea.Cmd {
	l := &m.local
	l.busy, l.notice = false, newNotice("", msg.err)
	if msg.err == nil {
		switch {
		case msg.dir != "":
			if msg.dir != l.dir {
				l.cursor = 0
			}
			l.dir, l.entries = msg.dir, msg.entries
			l.listing++
			l.metadata = make(map[int]filelist.Metadata)
			l.cursor = min(l.cursor, max(0, len(l.entries)-1))
		case msg.title != "" && m.browsing() && m.focus == localPane:
			m.openPreview(msg.title, msg.content, msg.truncated)
		}
	}
	if l.refresh {
		l.refresh = false
		return m.refreshLocal()
	}
	return nil
}

func (m *Model) localKey(key string) tea.Cmd {
	l := &m.local
	if l.busy {
		return nil
	}
	if cursor, ok := moveCursor(key, l.cursor, len(l.entries), components.ListRows(m.layout().local, components.FileListTop)); ok {
		l.cursor = cursor
		return nil
	}
	switch key {
	case "r":
		if l.dir == "" {
			return m.loadLocalHome()
		}
		return m.refreshLocal()
	case "g":
		return m.localGotoForm("")
	case "backspace", "left":
		if l.dir != "" {
			return m.loadLocal(filepath.Dir(l.dir))
		}
	case "enter", "u", "f5":
		if len(l.entries) == 0 {
			return nil
		}
		entry := l.entries[l.cursor]
		target := filepath.Join(l.dir, entry.Name())
		if key == "enter" && entry.IsDir() {
			return m.loadLocal(target)
		}
		if !entry.Type().IsRegular() {
			l.notice = newNotice("", errors.New("select a regular local file"))
			return nil
		}
		if key == "enter" {
			l.busy = true
			l.notice = notice{}
			return func() tea.Msg {
				content, truncated, err := remote.PreviewLocal(target)
				return localResult{title: entry.Name(), content: content, truncated: truncated, err: err}
			}
		}
		t := m.current()
		if transferReady(t) != nil {
			l.notice = newNotice("", errors.New("open an available remote folder to upload the file"))
			return nil
		}
		l.notice = notice{}
		return m.start(&form.Form{Title: "Upload " + entry.Name(),
			OnSubmit: func([]string) (tea.Cmd, error) { return m.upload(t, target) }})
	}
	return nil
}

func (m *Model) localGotoForm(value string) tea.Cmd {
	return m.start(&form.Form{Title: "Go to local folder", Fields: []form.Field{form.Input("Local path", value, false)},
		OnSubmit: form.OneValue(func(target string) (tea.Cmd, error) {
			target, err := remote.ExpandHome(target)
			if err != nil {
				return nil, err
			}
			if !filepath.IsAbs(target) && m.local.dir != "" {
				target = filepath.Join(m.local.dir, target)
			}
			return m.loadLocal(target), nil
		})})
}

type localMetadataResult struct {
	listing uint64
	entries map[int]filelist.Metadata
}

func (m *Model) loadVisibleLocalMetadata() tea.Cmd {
	l := &m.local
	if !m.browsing() || m.hasOverlay() || !m.fitsTerminal() || l.busy || l.metadataPending || len(l.entries) == 0 {
		return nil
	}

	rect := m.layout().local
	rows := components.ListRows(rect, components.FileListTop)
	start := components.WindowStart(l.cursor, rows)
	end := min(len(l.entries), start+rows)
	if rect.Dx()-4 < filelist.MinWidth {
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
		l.metadata = make(map[int]filelist.Metadata)
	}
	l.metadataPending = true
	listing := l.listing
	return func() tea.Msg {
		result := localMetadataResult{listing: listing, entries: make(map[int]filelist.Metadata, len(pending))}
		for index, entry := range pending {
			result.entries[index] = filelist.Local(entry)
		}
		return result
	}
}

func (m *Model) finishLocalMetadata(msg localMetadataResult) {
	m.local.metadataPending = false
	if m.local.listing == msg.listing {
		for index, metadata := range msg.entries {
			m.local.metadata[index] = metadata
		}
	}
}
