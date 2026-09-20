package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestActivityAnimationStopsWhenWorkFinishes(t *testing.T) {
	m := &Model{width: 80, height: 24}
	m.local.busy = true
	_, start := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if start == nil || m.activity == nil {
		t.Fatal("ongoing work should start the activity animation")
	}

	tick := m.activity.Tick()
	_, next := m.Update(tick)
	if next == nil {
		t.Fatal("the animation should continue while work is pending")
	}

	m.Update(localResult{})
	_, next = m.Update(tick)
	if m.activity != nil || next != nil {
		t.Fatal("an idle interface should ignore outstanding animation ticks")
	}
}
