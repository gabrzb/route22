package components

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// LaunchInterval is the time between two frames of the launch animation.
const LaunchInterval = 50 * time.Millisecond

const (
	// The flight through the city runs alone for cityFrames, then fades out
	// over fadeFrames while the logo decrypts in its place. A shine sweeps
	// across the logo and the tagline types in under it before the animation
	// holds and ends.
	cityFrames    = 40
	fadeFrames    = 20
	decryptFrames = 24
	shineFrames   = 14
	shineWidth    = 6

	// LaunchFrames is the length of the launch animation, numbered from 1.
	LaunchFrames = cityFrames + 48
)

const tagline = "Connect. Browse. Tunnel."

var logo = []string{
	"██████╗  ██████╗ ██╗   ██╗████████╗███████╗██████╗ ██████╗ ",
	"██╔══██╗██╔═══██╗██║   ██║╚══██╔══╝██╔════╝╚════██╗╚════██╗",
	"██████╔╝██║   ██║██║   ██║   ██║   █████╗   █████╔╝ █████╔╝",
	"██╔══██╗██║   ██║██║   ██║   ██║   ██╔══╝  ██╔═══╝ ██╔═══╝ ",
	"██║  ██║╚██████╔╝╚██████╔╝   ██║   ███████╗███████╗███████╗",
	"╚═╝  ╚═╝ ╚═════╝  ╚═════╝    ╚═╝   ╚══════╝╚══════╝╚══════╝",
}

// noise is what a cell shows before it decrypts.
var noise = []rune("!#$%&*+/<=>?@[]{}~^0123456789abcdefABCDEF")

// scramble is a small deterministic hash, so a frame always draws the same.
func scramble(x, y, salt int) int {
	h := uint32(x*73856093) ^ uint32(y*19349663) ^ uint32(salt*83492791)
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return int(h & 0x7fffffff)
}

// Launch draws frame of the launch animation: a flight down the avenue of a
// wireframe city that dissolves while the app's logo decrypts from noise, a
// shine sweeps across the logo and the tagline types in below. A screen too
// narrow or short for the logo decrypts the name.
func Launch(p theme.Palette, frame, width, height int, app string) string {
	width, height = max(1, width), max(1, height)
	frame--
	c := newCanvas(width, height)
	logoFrame := frame - cityFrames

	if logoFrame < fadeFrames {
		drawCity(c, float64(frame)*LaunchInterval.Seconds())
		if logoFrame >= 0 {
			fadeCity(c, float64(logoFrame+1)/fadeFrames)
		}
	}
	if logoFrame >= 0 {
		drawLogo(c, logoFrame, app)
	}
	return newLaunchStyles(p).render(c)
}

// fadeCity dims the city and drops its cells in a scattered order, until at
// progress 1 none is left.
func fadeCity(c *canvas, progress float64) {
	dim := int(progress * 6)
	for y := range c.h {
		for x := range c.w {
			p := c.at(x, y)
			if p.kind == kindEmpty {
				continue
			}
			if float64(scramble(x, y, 5)%100) < progress*100 {
				*p = cell{r: ' '}
				continue
			}
			p.level = int8(max(0, int(p.level)-dim))
		}
	}
}

func drawLogo(c *canvas, frame int, app string) {
	art := logo
	if c.w < lipgloss.Width(logo[0]) || c.h < len(logo)+3 {
		art = []string{app}
	}
	artWidth := lipgloss.Width(art[0])
	top, left := (c.h-len(art)-2)/2, (c.w-artWidth)/2
	shineAt := (frame - decryptFrames) * (artWidth + shineWidth) / shineFrames

	for y, line := range art {
		for x, r := range []rune(line) {
			if r == ' ' {
				continue
			}
			at := func(r rune, kind uint8) { c.put(left+x, top+y, r, kind) }
			// Cells decrypt in a wave from the left, each a little early or late.
			reveal := x*(decryptFrames-8)/max(1, artWidth) + scramble(x, y, 0)%8
			switch {
			case frame < reveal-10:
				// Not yet reached: an occasional flicker over empty space.
				if scramble(x, y, frame/2)%5 == 0 {
					at(noise[scramble(x, y, frame)%len(noise)], kindNoiseFaint)
				}
			case frame < reveal:
				at(noise[scramble(x, y, frame)%len(noise)], kindNoise)
			case frame >= decryptFrames && x+y >= shineAt-shineWidth && x+y < shineAt:
				at(r, kindShine)
			case r == '█' || len(art) == 1:
				at(r, kindMark)
			default:
				at(r, kindShadow) // the logo's shadow
			}
		}
	}

	typed := max(0, min(len(tagline), (frame-decryptFrames+4)*2))
	start := (c.w - len(tagline)) / 2
	for i, r := range tagline[:typed] {
		c.put(start+i, top+len(art)+1, r, kindTagline)
	}
}

type launchStyles struct {
	accent, muted, shine lipgloss.Style
	car, taillight       lipgloss.Style
	tower, other         []lipgloss.Style
}

func newLaunchStyles(p theme.Palette) launchStyles {
	return launchStyles{
		accent:    theme.Style(p.LogoMark).Bold(true),
		muted:     theme.Style(p.LogoShadow),
		shine:     lipgloss.NewStyle().Bold(true),
		car:       theme.Style(p.Text).Bold(true),
		taillight: theme.Style(p.Error).Bold(true),
		tower:     depthRamp(p.Muted, p.LogoMark),
		other:     depthRamp(p.Muted, p.FileSpecial),
	}
}

// depthRamp blends from the color of the farthest edges to that of the
// nearest. Faint and bold carry the depth too, for themes that keep the
// terminal's own colors.
func depthRamp(far, near color.Color) []lipgloss.Style {
	colors := lipgloss.Blend1D(depthLevels, far, near)
	styles := make([]lipgloss.Style, depthLevels)
	for i := range styles {
		var c color.Color
		if i < len(colors) {
			c = colors[i]
		}
		styles[i] = theme.Style(c).Faint(i < 3).Bold(i >= depthLevels-2)
	}
	return styles
}

func (s launchStyles) style(c cell) lipgloss.Style {
	switch c.kind {
	case kindStar, kindStreet, kindNoiseFaint:
		return s.muted.Faint(true)
	case kindTower:
		return s.tower[c.level]
	case kindTowerOther:
		return s.other[c.level]
	case kindNoise, kindShadow, kindTagline:
		return s.muted
	case kindMark:
		return s.accent
	case kindShine:
		return s.shine
	case kindCar:
		return s.car
	case kindTaillight:
		return s.taillight
	}
	return lipgloss.NewStyle()
}

// render writes the canvas as lines, styling each run of alike cells once.
func (s launchStyles) render(c *canvas) string {
	var out strings.Builder
	var run strings.Builder
	for y := range c.h {
		if y > 0 {
			out.WriteByte('\n')
		}
		first := c.at(0, y)
		key := [2]int8{int8(first.kind), first.level}
		flush := func() {
			text := run.String()
			if key[0] == int8(kindEmpty) {
				out.WriteString(text)
			} else {
				out.WriteString(s.style(cell{kind: uint8(key[0]), level: key[1]}).Render(text))
			}
			run.Reset()
		}
		for x := range c.w {
			p := c.at(x, y)
			if k := [2]int8{int8(p.kind), p.level}; k != key {
				flush()
				key = k
			}
			run.WriteRune(p.r)
		}
		flush()
	}
	return out.String()
}
