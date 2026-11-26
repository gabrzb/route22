package components

import (
	"image"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/theme"
)

type FileEntry struct {
	Name         string
	Dir, Regular bool
	Metadata     filelist.Metadata
	Marked       bool // chosen with Space for an action on several entries
}

// FilePane lists a folder with its metadata columns. entry is called only for
// the visible rows and the selected one, so large folders stay cheap to draw.
// status, when set, is shown above the entries, such as a Loading line.
func FilePane(p theme.Palette, rect image.Rectangle, title, dir string, count, cursor int,
	entry func(int) FileEntry, status string, focused bool) string {
	width, rows := rect.Dx()-4, ListRows(rect, FileListTop)
	var selected filelist.Metadata
	if count > 0 {
		selected = entry(cursor).Metadata
	}
	lines := fileHeader(p, title, dir, count, width, focused, selected)
	if status != "" {
		lines = append(lines, status)
	}
	start := WindowStart(cursor, rows)
	for i := start; i < min(count, start+rows); i++ {
		e := entry(i)
		label := entryLabel(e.Name, e.Dir, e.Regular, e.Marked)
		// The selected row of a focused list takes the selection color whole.
		if i != cursor || !focused {
			label = entryStyle(p, e.Dir, e.Regular).Render(label)
		}
		lines = append(lines, fileRow(p, label, e.Metadata, width, i == cursor, focused))
	}
	return Box(p, rect, lines, focused)
}

// entryLabel marks the kind of an entry, or ✓ when it is marked.
func entryLabel(name string, dir, regular, marked bool) string {
	switch {
	case marked && dir:
		return "✓ " + SafeLine(name) + "/"
	case marked:
		return "✓ " + SafeLine(name)
	case dir:
		return "▸ " + SafeLine(name) + "/"
	case regular:
		return "  " + SafeLine(name)
	default:
		return "· " + SafeLine(name)
	}
}

// entryStyle colors folders and special files, such as links, by the theme.
func entryStyle(p theme.Palette, dir, regular bool) lipgloss.Style {
	switch {
	case dir:
		return theme.Style(p.FileDirectory)
	case regular:
		return theme.Style(p.Text)
	}
	return theme.Style(p.FileSpecial)
}

func fileHeader(p theme.Palette, title, dir string, count, width int, focused bool, selected filelist.Metadata) []string {
	muted := theme.Style(p.Muted)
	columns := "  Name"
	if width >= filelist.MinWidth {
		date, permissions := filelist.VisibleColumns(width)
		columns = Align(columns, filelist.Header().Columns(date, permissions), width)
	} else if count > 0 {
		columns = selected.Detail(width)
	}
	return []string{
		WithCount(p, Heading(p, title, focused), count, width),
		muted.Render(PathLine(SafeLine(dir), width)),
		muted.Render(columns),
	}
}

func fileRow(p theme.Palette, label string, metadata filelist.Metadata, width int, selected, focused bool) string {
	if width >= filelist.MinWidth {
		date, permissions := filelist.VisibleColumns(width)
		label = Align(label, metadata.Labels(time.Now()).Columns(date, permissions), width-2)
	}
	return Row(p, label, width, selected, focused)
}
