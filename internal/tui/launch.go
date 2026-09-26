package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const AppName = "Route22"

const launchFrames = 25
const launchInterval = 2 * time.Second / launchFrames

type launchTick struct{}

func nextLaunchFrame() tea.Cmd {
	return tea.Tick(launchInterval, func(time.Time) tea.Msg { return launchTick{} })
}

func (m *Model) advanceLaunch() tea.Cmd {
	if m.launchFrame == 0 {
		return nil
	}
	if m.launchFrame == launchFrames {
		m.launchFrame = 0
		return nil
	}
	m.launchFrame++
	return nextLaunchFrame()
}

const spacecraft = `       /\
      /  \
     |    |
     |    |
     |    |
    /| || |\
   / | || | \
  /__|____|__\`

var exhaust = []string{
	`    /  ||  \
   (   )(   )
    )  )(  (
   (  (  )  )
    )  )(  (`,
	`    \  ||  /
    )  )(  (
   (   )(   )
    ) (  ) (
   (   )(   )`,
}

func (m *Model) launchView() tea.View {
	p := m.colors()
	title := colorStyle(p.accent).Bold(true).Render(AppName)
	width, height := max(1, m.width), max(1, m.height)
	const captionRows = 3
	exhaustRoom := height - captionRows - strings.Count(spacecraft, "\n") - 1
	if exhaustRoom < 2 || width < lipgloss.Width(spacecraft) {
		return terminalView(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, clip(title, width)), false)
	}

	// Keep the title fixed while the rocket rises and its exhaust pulses.
	frame := m.launchFrame - 1
	flames := strings.Split(exhaust[(frame/2)%len(exhaust)], "\n")
	rise := min(2, max(0, exhaustRoom-len(flames)))
	flames = flames[:min(len(flames), exhaustRoom-rise)]
	above := rise - rise*frame/(launchFrames-1)
	ship := strings.Repeat("\n", above) + colorStyle(p.accent).Render(spacecraft) +
		"\n" + colorStyle(p.muted).Render(strings.Join(flames, "\n")) + strings.Repeat("\n", rise-above)
	content := lipgloss.JoinVertical(lipgloss.Center, ship, "", title, colorStyle(p.muted).Render("SSH · SFTP"))
	return terminalView(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content), false)
}
