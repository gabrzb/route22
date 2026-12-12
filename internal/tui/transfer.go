package tui

import (
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
)

const (
	// transferDelay is how long a transfer runs before its progress shows, so
	// small files finish without a toast flashing by.
	transferDelay = 500 * time.Millisecond
	// transferToastWidth is the widest the progress toast's text gets.
	transferToastWidth = 48
	// maxQueuedTransfers is how many transfers may wait behind the one running.
	maxQueuedTransfers = 5
)

// transferJob is a download or upload, running or waiting its turn. The SFTP
// channel serves one request at a time, so a tab's transfers run in order.
type transferJob struct {
	name   string
	upload bool
	total  int64 // 0 while the size is unknown
	work   func(*remote.Connection, *remote.Progress) result
}

// transfer is the job running on a tab's connection.
type transfer struct {
	transferJob
	progress *remote.Progress
	started  time.Time
}

func (j transferJob) verb() string {
	if j.upload {
		return "Uploading"
	}
	return "Downloading"
}

// transferReady reports whether a transfer can start or join the queue: the
// remote folder is open and the tab is idle or busy only with transfers.
func transferReady(t *tab) error {
	if t == nil || t.conn == nil || t.conn.Files == nil || t.browser.dir == "" || (t.busy && t.transfer == nil) {
		return errors.New("the remote folder is not available right now")
	}
	return nil
}

// queueTransfer starts the job, or puts it in line behind the transfer
// running, up to maxQueuedTransfers.
func (m *Model) queueTransfer(t *tab, job transferJob) (tea.Cmd, error) {
	if err := transferReady(t); err != nil {
		return nil, err
	}
	if t.transfer == nil {
		return t.startTransfer(job), nil
	}
	if len(t.queue) >= maxQueuedTransfers {
		return nil, fmt.Errorf("the queue is full: %d transfers are waiting", maxQueuedTransfers)
	}
	t.queue = append(t.queue, job)
	// The progress toast covers the tab's notices, so this one is the app's.
	m.settingsNotice = newNotice(fmt.Sprintf("Queued %s · %d waiting", job.name, len(t.queue)), nil)
	return nil, nil
}

// startTransfer runs the job as the tab's operation, keeping its progress to
// show while it runs.
func (t *tab) startTransfer(job transferJob) tea.Cmd {
	progress := &remote.Progress{}
	progress.Total.Store(job.total)
	run := t.operation(func(c *remote.Connection) result { return job.work(c, progress) })
	t.transfer = &transfer{transferJob: job, progress: progress, started: time.Now()}
	t.report(job.verb()+" "+job.name+"…", nil)
	// The tab is busy while it runs, so the activity icon's animation redraws
	// the progress.
	return run
}

// nextTransfer starts the first job waiting in the tab's queue, if any.
func (t *tab) nextTransfer() tea.Cmd {
	if len(t.queue) == 0 {
		return nil
	}
	job := t.queue[0]
	t.queue = t.queue[1:]
	return t.startTransfer(job)
}

// dropQueue forgets the transfers waiting on a tab whose files went away,
// saying how many.
func (t *tab) dropQueue() {
	if n := len(t.queue); n > 0 {
		t.queue = nil
		t.report("", fmt.Errorf("SFTP closed; %d queued transfers dropped", n))
	}
}

// cancelTransfer asks before stopping the transfer running on the tab. The
// queue goes on with the next one.
func (m *Model) cancelTransfer(t *tab) tea.Cmd {
	if t == nil || t.transfer == nil {
		return nil
	}
	tr := t.transfer
	return m.start(&form.Form{Title: "Cancel " + tr.verb() + " " + tr.name,
		OnSubmit: func([]string) (tea.Cmd, error) {
			// A transfer that finished meanwhile ignores it.
			tr.progress.Cancel()
			return nil, nil
		}})
}

// transferShown says whether the tab's transfer has run for transferDelay, so
// its progress shows as a toast in place of its notice.
func (m *Model) transferShown(t *tab, now time.Time) bool {
	return t.transfer != nil && now.Sub(t.transfer.started) >= transferDelay
}

// terminalProgress shows a transfer in the terminal's own progress bar, such
// as its tab or taskbar, so it can be followed from another window. The
// current tab's comes first, as that bar holds one.
func (m *Model) terminalProgress(now time.Time) *tea.ProgressBar {
	for _, t := range append([]*tab{m.current()}, m.tabs...) {
		if t == nil || !m.transferShown(t, now) {
			continue
		}
		done, total := t.transfer.progress.Done.Load(), t.transfer.progress.Total.Load()
		if total <= 0 {
			return tea.NewProgressBar(tea.ProgressBarIndeterminate, 0)
		}
		return tea.NewProgressBar(tea.ProgressBarDefault, int(done*100/total))
	}
	return nil
}

// transferToast draws the current tab's transfer, if it shows.
func (m *Model) transferToast(textWidth int, now time.Time) string {
	t := m.current()
	if t == nil || !m.transferShown(t, now) {
		return ""
	}
	tr := t.transfer
	status := components.TransferStatus{
		Activity: m.activityIcon(),
		Name:     tr.name,
		Upload:   tr.upload,
		Done:     tr.progress.Done.Load(),
		Total:    tr.progress.Total.Load(),
		Elapsed:  now.Sub(tr.started),
		Waiting:  len(t.queue),
	}
	return components.TransferToast(m.colors(), status, min(transferToastWidth, textWidth))
}
