package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
)

func TestTransferProgressShowsOnceItTakesAWhile(t *testing.T) {
	session := &tab{name: "web", conn: new(remote.Connection), generation: 1}
	m := &Model{width: 100, height: 24, tabs: []*tab{session}}
	cmd := session.startTransfer("backup.tar.gz", false, 4096, func(*remote.Connection, *remote.Progress) result {
		return result{label: "Download complete"}
	})
	if cmd == nil || !session.busy || session.transfer == nil {
		t.Fatal("a transfer should run as the tab's operation")
	}
	session.transfer.progress.Done.Store(1024)

	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Downloading backup.tar.gz…") || strings.Contains(screen, "25%") {
		t.Fatalf("a transfer that just started should show only its notice:\n%s", screen)
	}

	session.transfer.started = time.Now().Add(-2 * time.Second)
	screen = ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Downloading backup.tar.gz ") || !strings.Contains(screen, " 25%") ||
		!strings.Contains(screen, "1.0 KiB of 4.0 KiB") {
		t.Fatalf("a transfer that takes a while should show its progress:\n%s", screen)
	}

	m.Update(cmd())
	if session.busy || session.transfer != nil || strings.Contains(ansi.Strip(m.View().Content), "25%") {
		t.Fatal("the progress should go away when the transfer ends")
	}
}
