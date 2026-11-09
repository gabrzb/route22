package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/components"
)

const AppName = "Route22"

const launchInterval = 50 * time.Millisecond

type launchTick struct{}

func nextLaunchFrame() tea.Cmd {
	return tea.Tick(launchInterval, func(time.Time) tea.Msg { return launchTick{} })
}

func (m *Model) advanceLaunch() tea.Cmd {
	if m.launchFrame == 0 {
		return nil
	}
	if m.launchFrame == components.LaunchFrames {
		m.launchFrame = 0
		return nil
	}
	m.launchFrame++
	return nextLaunchFrame()
}
