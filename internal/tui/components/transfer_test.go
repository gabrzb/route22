package components

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestTransferToastShowsProgress(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	const mib = 1 << 20
	known := ansi.Strip(TransferToast(p, TransferStatus{Activity: "⠋", Name: "backup.tar.gz", Done: 50 * mib, Total: 200 * mib,
		Elapsed: 5 * time.Second}, 48))
	for _, want := range []string{"⠋ Downloading backup.tar.gz", "██████████░░", " 25%", "50.0 MiB of 200.0 MiB · 10.0 MiB/s · 15s left"} {
		if !strings.Contains(known, want) {
			t.Fatalf("toast should show %q:\n%s", want, known)
		}
	}

	unknown := ansi.Strip(TransferToast(p, TransferStatus{Activity: "⠋", Name: "notes.txt", Upload: true, Done: 2048,
		Elapsed: 500 * time.Millisecond}, 48))
	if strings.Contains(unknown, "%") || !strings.Contains(unknown, "Uploading notes.txt") || !strings.Contains(unknown, "2.0 KiB  ") {
		t.Fatalf("without a size or a second elapsed, only the amount should show:\n%s", unknown)
	}
	for _, toast := range []string{known, unknown} {
		for _, line := range strings.Split(toast, "\n") {
			if ansi.StringWidth(line) != 52 {
				t.Fatalf("every line should keep the width: %q", line)
			}
		}
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		300 * time.Millisecond:                     "1s",
		59 * time.Second:                           "59s",
		192 * time.Second:                          "3m 12s",
		time.Hour + 4*time.Minute + 30*time.Second: "1h 4m",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%v) = %q, want %q", d, got, want)
		}
	}
}
