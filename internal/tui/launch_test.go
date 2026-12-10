package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLaunchAnimationReturnsToTheWorkspace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Model{width: 80, height: 24}
		start := time.Now()
		// Init also asks for the background; follow only the animation.
		var first tea.Msg
		batch, _ := m.Init()().(tea.BatchMsg)
		for _, c := range batch {
			if c != nil {
				if msg, frame := c().(launchTick); frame {
					first = msg
				}
			}
		}
		cmd := func() tea.Msg { return first }
		opening := m.View().Content
		if strings.Contains(opening, "Connections") || strings.Contains(ansi.Strip(opening), "╚══██╔══╝") {
			t.Fatal("the opening should start with the road, before the logo and the session workspace")
		}

		lastFrame := ""
		for cmd != nil {
			lastFrame = m.View().Content
			_, cmd = m.Update(cmd())
		}
		if elapsed := time.Since(start); elapsed != 5600*time.Millisecond {
			t.Fatalf("opening took %s, want 5.6s", elapsed)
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

func TestLaunchAsksForTheBackgroundWithAnyTheme(t *testing.T) {
	m := &Model{width: 80, height: 24}
	if m.currentTheme().FollowsBackground() {
		t.Fatal("the default theme should not follow the background, or this test checks nothing")
	}
	want := tea.RequestBackgroundColor()
	batch, _ := m.Init()().(tea.BatchMsg)
	for _, cmd := range batch {
		if cmd != nil && cmd() == want {
			return
		}
	}
	t.Fatal("the launch should ask whether the terminal is light, to pick its look")
}
