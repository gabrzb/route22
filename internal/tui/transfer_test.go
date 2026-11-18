package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/sftp"
)

// transferModel has a tab with the remote folder open on an SFTP client that
// never answers; the tests run the jobs' work themselves.
func transferModel() (*Model, *tab) {
	session := &tab{name: "web", conn: &remote.Connection{Files: new(sftp.Client)}, generation: 1, showSFTP: true}
	session.browser.show("/srv", []sftp.Entry{{Name: "a.log", Mode: 0100644}, {Name: "b.log", Mode: 0100644}})
	return &Model{width: 100, height: 24, tabs: []*tab{session}, focus: remotePane}, session
}

// job is a transfer whose work reports err.
func job(name string, err error) transferJob {
	return transferJob{name: name, total: 4096, work: func(_ *remote.Connection, p *remote.Progress) result {
		return result{label: "Download complete", err: err}
	}}
}

func TestTransferProgressShowsOnceItTakesAWhile(t *testing.T) {
	m, session := transferModel()
	cmd, err := m.queueTransfer(session, job("backup.tar.gz", nil))
	if err != nil || cmd == nil || !session.busy || session.transfer == nil {
		t.Fatalf("the first transfer should start at once: %v", err)
	}
	session.transfer.progress.Done.Store(1024)

	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Downloading backup.tar.gz…") || strings.Contains(screen, "25%") {
		t.Fatalf("a transfer that just started should show only its notice:\n%s", screen)
	}

	session.transfer.started = time.Now().Add(-2 * time.Second)
	screen = ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Downloading backup.tar.gz ") || !strings.Contains(screen, " 25%") ||
		!strings.Contains(screen, "1.0 KiB of 4.0 KiB") || !strings.Contains(screen, "Ctrl+X Cancel transfer") {
		t.Fatalf("a transfer that takes a while should show its progress:\n%s", screen)
	}

	m.Update(cmd())
	screen = ansi.Strip(m.View().Content)
	if session.busy || session.transfer != nil || strings.Contains(screen, "25%") || strings.Contains(screen, "Ctrl+X") {
		t.Fatal("the progress and its shortcut should go away when the transfer ends")
	}
}

func TestTransfersQueueUpToTheLimitAndRunInOrder(t *testing.T) {
	m, session := transferModel()
	first, _ := m.queueTransfer(session, job("first", nil))
	for i := range maxQueuedTransfers {
		cmd, err := m.queueTransfer(session, job(fmt.Sprintf("queued %d", i+1), nil))
		if err != nil || cmd != nil {
			t.Fatalf("transfer %d should wait its turn: %v", i+1, err)
		}
	}
	if _, err := m.queueTransfer(session, job("one too many", nil)); err == nil || len(session.queue) != maxQueuedTransfers {
		t.Fatal("the queue should refuse a sixth waiting transfer")
	}
	if !strings.Contains(m.settingsNotice.text, "Queued queued 5 · 5 waiting") {
		t.Fatalf("queuing should say so: %q", m.settingsNotice.text)
	}
	session.transfer.started = time.Now().Add(-time.Second)
	m.settingsNotice = notice{}
	if screen := ansi.Strip(m.View().Content); !strings.Contains(screen, "+5 queued") {
		t.Fatalf("the progress should count the waiting transfers:\n%s", screen)
	}

	_, cmd := m.Update(first())
	if session.transfer == nil || session.transfer.name != "queued 1" || len(session.queue) != maxQueuedTransfers-1 || cmd == nil {
		t.Fatal("the next transfer should start when one ends")
	}
}

func TestQueueGoesOnAfterAFailureAndKeysQueueWhileBusy(t *testing.T) {
	m, session := transferModel()
	failing, _ := m.queueTransfer(session, job("broken", errors.New("permission denied")))

	// While a transfer runs, the remote pane still selects and queues files.
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'd', Text: "d"}))
	if session.browser.cursor != 1 || m.form == nil || m.form.Title != "Download file" {
		t.Fatal("the remote pane should move and offer a download while busy")
	}
	m.closeForm(m.form, true)
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'r', Text: "r"}))
	if len(session.queue) != 0 || session.transfer.name != "broken" {
		t.Fatal("refreshing should wait for the transfers")
	}

	session.queue = append(session.queue, job("next", nil))
	m.Update(failing())
	if session.transfer == nil || session.transfer.name != "next" || !m.settingsNotice.failed ||
		!strings.Contains(m.settingsNotice.text, "broken: permission denied") {
		t.Fatalf("a failure should show and let the queue go on: %+v", m.settingsNotice)
	}
}

func TestCtrlXCancelsTheRunningTransfer(t *testing.T) {
	m, session := transferModel()
	cmd, _ := m.queueTransfer(session, transferJob{name: "big.iso", work: func(_ *remote.Connection, p *remote.Progress) result {
		// A real copy stops at its next block once canceled.
		if p.Canceled() {
			return result{label: "Download complete", err: remote.ErrCanceled}
		}
		return result{label: "Download complete"}
	}})
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'x', Mod: tea.ModCtrl}))
	if m.form == nil || m.form.Title != "Cancel Downloading big.iso" {
		t.Fatal("Ctrl+X should ask before canceling")
	}
	clickModalButton(t, m, "Yes")
	m.Update(cmd())
	if session.transfer != nil || session.notice.failed || session.notice.text != "Canceled big.iso" {
		t.Fatalf("a canceled transfer should end quietly: %+v", session.notice)
	}
}
