package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
)

func TestWindowTitleNamesTheSessionUnlessLocked(t *testing.T) {
	m := &Model{width: 100, height: 30}
	if got := m.View().WindowTitle; got != AppName {
		t.Fatalf("without sessions the title = %q", got)
	}
	m.tabs = []*tab{{name: "deploy@db\x1b]0;evil\a"}}
	if got := m.View().WindowTitle; got != "deploy@db�]0;evil� · "+AppName {
		t.Fatalf("the title should name the session, without control characters: %q", got)
	}
	m.locked = true
	if got := m.View().WindowTitle; got != AppName {
		t.Fatalf("a locked screen should not name the session: %q", got)
	}
}

func TestTerminalProgressFollowsTheTransfer(t *testing.T) {
	now := time.Now()
	running := &tab{transfer: &transfer{progress: &remote.Progress{}, started: now.Add(-time.Second)}}
	m := &Model{tabs: []*tab{{}, running}}
	if bar := m.terminalProgress(now); bar == nil || bar.State != tea.ProgressBarIndeterminate {
		t.Fatalf("a transfer of unknown size should be indeterminate: %+v", bar)
	}
	running.transfer.progress.Total.Store(200)
	running.transfer.progress.Done.Store(50)
	if bar := m.terminalProgress(now); bar == nil || bar.State != tea.ProgressBarDefault || bar.Value != 25 {
		t.Fatalf("progress = %+v, want 25%%", bar)
	}
	running.transfer.started = now
	if bar := m.terminalProgress(now); bar != nil {
		t.Fatal("a transfer should not show before transferDelay, like its toast")
	}
}

func TestUptimeReadsInMinutesHoursAndDays(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:           "",
		12 * time.Minute:           "12m",
		72 * time.Minute:           "1h 12m",
		50*time.Hour + time.Minute: "2d 2h",
	} {
		if got := uptime(d); got != want {
			t.Errorf("uptime(%s) = %q, want %q", d, got, want)
		}
	}
}
