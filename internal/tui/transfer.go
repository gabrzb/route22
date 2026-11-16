package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/components"
)

const (
	// transferDelay is how long a transfer runs before its progress shows, so
	// small files finish without a toast flashing by.
	transferDelay = 500 * time.Millisecond
	// transferToastWidth is the widest the progress toast's text gets.
	transferToastWidth = 48
)

// transfer is a file copy running on a tab's connection.
type transfer struct {
	name     string
	upload   bool
	progress *remote.Progress
	started  time.Time
}

// startTransfer runs a download or upload as the tab's operation, keeping its
// progress to show while it runs.
func (t *tab) startTransfer(name string, upload bool, total int64,
	work func(*remote.Connection, *remote.Progress) result) tea.Cmd {
	progress := &remote.Progress{}
	progress.Total.Store(total)
	run := t.operation(func(c *remote.Connection) result { return work(c, progress) })
	t.transfer = &transfer{name: name, upload: upload, progress: progress, started: time.Now()}
	verb := "Downloading "
	if upload {
		verb = "Uploading "
	}
	t.report(verb+name+"…", nil)
	// The tab is busy while it runs, so the activity icon's animation redraws
	// the progress.
	return run
}

// transferLayer shows the current tab's transfer over the bottom right of the
// workspace once it has run for transferDelay, in place of its notice.
func (m *Model) transferLayer(l layout, now time.Time) *lipgloss.Layer {
	t := m.current()
	if t == nil || t.transfer == nil || now.Sub(t.transfer.started) < transferDelay || m.settingsNotice.visible(now) {
		return nil
	}
	tr := t.transfer
	status := components.TransferStatus{
		Activity: m.activityIcon(),
		Name:     tr.name,
		Upload:   tr.upload,
		Done:     tr.progress.Done.Load(),
		Total:    tr.progress.Total.Load(),
		Elapsed:  now.Sub(tr.started),
	}
	// The text fits inside the panel border, with the toast border and padding.
	toast := components.TransferToast(m.colors(), status, min(transferToastWidth, l.main.Dx()-6))
	return lipgloss.NewLayer(toast).X(l.main.Max.X - 1 - lipgloss.Width(toast)).Y(l.main.Max.Y - 1 - lipgloss.Height(toast)).Z(1)
}
