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
		if strings.Contains(opening, "Connections") || strings.Contains(ansi.Strip(opening), "████████╗") {
			t.Fatal("the opening should start with the logo still encrypted, before the session workspace")
		}

		lastFrame := ""
		for cmd != nil {
			lastFrame = m.View().Content
			_, cmd = m.Update(cmd())
		}
		if elapsed := time.Since(start); elapsed != 2400*time.Millisecond {
			t.Fatalf("opening took %s, want 2.4s", elapsed)
		}
		last := ansi.Strip(lastFrame)
		if !strings.Contains(last, "╚══██╔══╝") || !strings.Contains(last, "Connect. Browse. Tunnel.") {
			t.Fatalf("the logo and tagline should be whole before the workspace opens:\n%s", last)
		}
		if !strings.Contains(m.View().Content, "Connections") {
			t.Fatal("the workspace should become visible when the animation finishes")
		}
	})
}
