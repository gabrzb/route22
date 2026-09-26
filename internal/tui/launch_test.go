package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestLaunchAnimationReturnsToTheWorkspace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Model{width: 80, height: 24}
		start := time.Now()
		cmd := m.Init()
		opening := m.View().Content
		if !strings.Contains(opening, AppName) || strings.Contains(opening, "Conexões") {
			t.Fatal("the opening should show Route22 before the session workspace")
		}

		for cmd != nil {
			_, cmd = m.Update(cmd())
		}
		if elapsed := time.Since(start); elapsed <= 0 || elapsed >= time.Second {
			t.Fatalf("opening took %s, expected a short animation", elapsed)
		}
		if !strings.Contains(m.View().Content, "Conexões") {
			t.Fatal("the workspace should become visible when the animation finishes")
		}
	})
}
