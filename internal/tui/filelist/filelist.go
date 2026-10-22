// Package filelist formats the metadata columns of the Local and Remote panes.
package filelist

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/sftp"
)

// MinWidth is the narrowest pane that shows metadata in columns. Narrower panes
// show the selected entry's details on a single line instead.
const MinWidth = 22

const nameMinWidth = 14

type Metadata struct {
	size     uint64
	mode     uint32
	hasSize  bool
	hasMode  bool
	modified time.Time
}

func Remote(entry sftp.Entry) Metadata {
	return Metadata{size: entry.Size, mode: entry.Mode & 07777, hasSize: entry.HasSize, hasMode: entry.HasMode, modified: entry.Modified}
}

// Local reads the entry's metadata, which may require a system call.
func Local(entry os.DirEntry) Metadata {
	info, err := entry.Info()
	if err != nil {
		return Metadata{}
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
	m := Metadata{mode: bits, hasMode: true, modified: info.ModTime()}
	if info.Size() >= 0 {
		m.size, m.hasSize = uint64(info.Size()), true
	}
	return m
}

type Labels struct{ Size, Modified, Permissions string }

// Header labels the columns.
var Header = Labels{"Tamanho", "Modificado", "Perm"}

func (m Metadata) Labels(now time.Time) Labels {
	l := Labels{"—", DateLabel(m.modified, now), "—"}
	if m.hasSize {
		l.Size = Size(m.size)
	}
	if m.hasMode {
		l.Permissions = fmt.Sprintf("%04o", m.mode)
	}
	return l
}

// Columns renders the size and the optional columns, right-aligned in fixed widths.
func (l Labels) Columns(date, permissions bool) string {
	columns := fmt.Sprintf("%7s", l.Size)
	if date {
		columns += fmt.Sprintf(" %12s", l.Modified)
	}
	if permissions {
		columns += fmt.Sprintf(" %4s", l.Permissions)
	}
	return columns
}

// Detail renders the permissions and size of one entry in the given width,
// shortening the size when the full form does not fit.
func (m Metadata) Detail(width int) string {
	l := m.Labels(time.Now())
	size, permissions := l.Size, l.Permissions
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

var months = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

// DateLabel follows ls: the time for the last six months, the year otherwise.
// Both forms are 12 columns wide.
func DateLabel(t, now time.Time) string {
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

// VisibleColumns says which optional columns fit beside the size column in a
// pane of the given width, keeping room for names: the date first, then permissions.
func VisibleColumns(width int) (date, permissions bool) {
	free := width - 2 - nameMinWidth - 8
	date = free >= 13
	if date {
		free -= 13
	}
	return date, free >= 5
}

func Size(size uint64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size) / 1024
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB"} {
		if value < 1024 {
			return strings.Replace(fmt.Sprintf("%.1f %s", value, unit), ".", ",", 1)
		}
		value /= 1024
	}
	return strings.Replace(fmt.Sprintf("%.1f EiB", value), ".", ",", 1)
}
