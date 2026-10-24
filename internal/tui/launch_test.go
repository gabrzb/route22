package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestLaunchAnimationReturnsToTheWorkspace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Model{width: 80, height: 24}
		start := time.Now()
		cmd := m.Init()
		opening := m.View().Content
		if !strings.Contains(opening, AppName) || !strings.Contains(opening, "/__|____|__\\") || strings.Contains(opening, "Connections") {
			t.Fatal("the opening should show Route22 before the session workspace")
		}

		lastFrame := ""
		for cmd != nil {
			lastFrame = m.View().Content
			_, cmd = m.Update(cmd())
		}
		if elapsed := time.Since(start); elapsed != 2400*time.Millisecond {
			t.Fatalf("opening took %s, want 2.4s", elapsed)
		}
		for _, row := range strings.Split(ansi.Strip(lastFrame), "\n") {
			switch strings.TrimSpace(row) {
			case "", AppName, "Your terminal goes further":
			default:
				t.Fatalf("the rocket should leave the screen before the workspace opens: %q", row)
			}
		}
		if !strings.Contains(m.View().Content, "Connections") {
			t.Fatal("the workspace should become visible when the animation finishes")
		}
	})
}
