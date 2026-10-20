package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ssh-client/internal/tui/theme"
)

const AppName = "Route22"

const (
	launchFrames     = 30
	launchHoldFrames = 5
	launchInterval   = 80 * time.Millisecond
)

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
	title := theme.Style(p.Accent).Bold(true).Render(AppName)
	width, height := max(1, m.width), max(1, m.height)
	const captionRows = 3
	body := strings.Split(spacecraft, "\n")
	shipWidth := lipgloss.Width(spacecraft)
	exhaustRoom := height - captionRows - len(body)
	if exhaustRoom < 2 || width < shipWidth {
		return terminalView(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, clip(title, width)), false)
	}

	frame := m.launchFrame - 1
	flames := strings.Split(exhaust[(frame/2)%len(exhaust)], "\n")
	flames = flames[:min(len(flames), exhaustRoom)]
	ship := append(body, flames...)
	start := (height - captionRows - len(ship)) / 2

	// Hold the full rocket for a moment, then ease into flight until the last row clears the top.
	const flightFrames = launchFrames - 1 - launchHoldFrames
	step := max(0, frame-launchHoldFrames)
	distance := start + len(ship)
	climb := distance * step * (flightFrames + step) / (2 * flightFrames * flightFrames)
	top := start - climb

	rows := make([]string, height)
	left := strings.Repeat(" ", (width-shipWidth)/2)
	rocketStyle, flameStyle := theme.Style(p.Accent), theme.Style(p.Muted)
	for i, line := range ship {
		y := top + i
		if y < 0 {
			continue
		}
		style := rocketStyle
		if i >= len(body) {
			style = flameStyle
		}
		rows[y] = left + style.Render(line)
	}
	caption := start + len(ship) + 1
	rows[caption] = lipgloss.PlaceHorizontal(width, lipgloss.Center, title)
	rows[caption+1] = lipgloss.PlaceHorizontal(width, lipgloss.Center, flameStyle.Render("Seu terminal vai mais longe"))
	return terminalView(strings.Join(rows, "\n"), false)
}
