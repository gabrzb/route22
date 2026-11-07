package components

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

const (
	// LaunchFrames is the length of the launch animation, numbered from 1.
	LaunchFrames     = 30
	launchHoldFrames = 5
)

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

// Launch draws frame of the launch animation: the rocket holds for a moment,
// then climbs until it leaves the top, above the app name and tagline. A
// screen too small for the rocket shows only the name.
func Launch(p theme.Palette, frame, width, height int, app string) string {
	title := theme.Style(p.Accent).Bold(true).Render(app)
	width, height = max(1, width), max(1, height)
	const captionRows = 3
	body := strings.Split(spacecraft, "\n")
	shipWidth := lipgloss.Width(spacecraft)
	exhaustRoom := height - captionRows - len(body)
	if exhaustRoom < 2 || width < shipWidth {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, Clip(title, width))
	}

	frame--
	flames := strings.Split(exhaust[(frame/2)%len(exhaust)], "\n")
	flames = flames[:min(len(flames), exhaustRoom)]
	ship := append(body, flames...)
	start := (height - captionRows - len(ship)) / 2

	// Hold the full rocket for a moment, then ease into flight until the last row clears the top.
	const flightFrames = LaunchFrames - 1 - launchHoldFrames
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
	rows[caption+1] = lipgloss.PlaceHorizontal(width, lipgloss.Center, flameStyle.Render("Your terminal goes further"))
	return strings.Join(rows, "\n")
}
