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
	// The drive down the road runs alone for roadFrames, then fades out over
	// fadeFrames while the logo decrypts in its place. A shine sweeps
	// across the logo and the tagline types in under it before the animation
	// holds and ends.
	roadFrames    = 64 // until the car is gone
	fadeFrames    = 20
	decryptFrames = 24
	shineFrames   = 14
	shineWidth    = 6

	// LaunchFrames is the length of the launch animation, numbered from 1.
	LaunchFrames = roadFrames + 48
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

// Launch draws frame of the launch animation: a drive down a desert road at
// dusk that dissolves while the app's logo decrypts from noise, a shine sweeps
// across the logo and the tagline types in below. On a dark terminal the road
// is painted in pixels with its own colors; on a light one, drawn in
// characters with the theme's. A screen too narrow or
// short for the logo decrypts the name.
func Launch(p theme.Palette, light bool, frame, width, height int, app string) string {
	width, height = max(1, width), max(1, height)
	frame--
	c := newCanvas(width, height)
	logoFrame := frame - roadFrames

	t := float64(frame) * LaunchInterval.Seconds()
	styles := newLaunchStyles(p, light)
	if !light {
		px := newPixels(width, 2*height)
		if logoFrame < fadeFrames {
			drawRoadPixels(px, t)
			if logoFrame >= 0 {
				px.fade(float64(logoFrame+1) / fadeFrames)
			}
		}
		if logoFrame >= 0 {
			drawLogo(c, logoFrame, app)
		}
		return styles.renderPixels(px, c)
	}
	if logoFrame < fadeFrames {
		drawRoad(c, t)
		if logoFrame >= 0 {
			fadeRoad(c, float64(logoFrame+1)/fadeFrames)
		}
	}
	if logoFrame >= 0 {
		drawLogo(c, logoFrame, app)
	}
	return styles.render(c)
}

// fadeRoad dims the scene and drops its cells in a scattered order, until at
// progress 1 none is left.
func fadeRoad(c *canvas, progress float64) {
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
			at := func(r rune, kind uint8) { c.put(left+x, top+y, r, kind, 0) }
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
				// Each row a step down the sunset, like the sun above it.
				c.put(left+x, top+y, r, kindMark, y*(depthLevels-1)/max(1, len(art)-1))
			default:
				at(r, kindShadow) // the logo's shadow
			}
		}
	}

	typed := max(0, min(len(tagline), (frame-decryptFrames+4)*2))
	start := (c.w - len(tagline)) / 2
	for i, r := range tagline[:typed] {
		c.put(start+i, top+len(art)+1, r, kindTagline, 0)
	}
}

type launchStyles struct {
	muted, shine, tagline       lipgloss.Style
	mark                        []lipgloss.Style
	star, mesa, edge, line, car lipgloss.Style
	taillight, dust             lipgloss.Style
	sky, sun, grid              []lipgloss.Style
}

func newLaunchStyles(p theme.Palette, light bool) launchStyles {
	s := launchStyles{
		muted: theme.Style(p.LogoShadow),
		shine: lipgloss.NewStyle().Bold(true),
	}
	accent := theme.Style(p.LogoMark).Bold(true)
	if light {
		// Neon washes out on a light background, so the road takes the theme's.
		s.star, s.dust = s.muted.Faint(true), s.muted.Faint(true)
		s.mesa, s.edge, s.line = theme.Style(p.LogoMark), theme.Style(p.Text), accent
		s.tagline = s.muted
		s.mark = make([]lipgloss.Style, depthLevels)
		for i := range s.mark {
			s.mark[i] = accent
		}
		s.car, s.taillight = theme.Style(p.Text).Bold(true), theme.Style(p.Error).Bold(true)
		s.sky = depthRamp(p.Muted, p.Muted)
		s.sun = depthRamp(p.LogoMark, p.LogoMark)
		s.grid = depthRamp(p.Muted, p.LogoMark)
		return s
	}
	hex := lipgloss.Color
	s.star, s.dust = lipgloss.NewStyle().Foreground(hex("#d8e4f0")).Faint(true), lipgloss.NewStyle().Foreground(hex("#e89a6a"))
	s.mesa = lipgloss.NewStyle().Foreground(hex("#4af0ff")).Bold(true)
	s.edge = lipgloss.NewStyle().Foreground(hex("#ff6ad5")).Bold(true)
	s.line = lipgloss.NewStyle().Foreground(hex("#ffe08a")).Bold(true)
	s.car = lipgloss.NewStyle().Foreground(hex("#d83a3a")).Bold(true)
	s.taillight = lipgloss.NewStyle().Foreground(hex("#ff6a6a")).Bold(true)
	s.sky = gradient(hex("#1e0a44"), hex("#4a0e6a"), hex("#8a1a7a"), hex("#d0307a"))
	s.sun = gradient(hex("#ffe85a"), hex("#ff9a5a"), hex("#d0108a"))
	s.grid = gradient(hex("#4a0e6a"), hex("#8a1a7a"), hex("#ffb0ff"))
	// The logo takes the sunset too: the sun's colors, a purple shadow, a
	// cyan shine like the mesas' edges.
	s.mark = gradient(hex("#ffe85a"), hex("#ff9a5a"), hex("#d0108a"))
	for i := range s.mark {
		s.mark[i] = s.mark[i].Bold(true)
	}
	s.muted = lipgloss.NewStyle().Foreground(hex("#8a1a7a"))
	s.shine = s.mesa
	s.tagline = lipgloss.NewStyle().Foreground(hex("#ffb0ff"))
	return s
}

// gradient is depthLevels styles blending through stops.
func gradient(stops ...color.Color) []lipgloss.Style {
	colors := lipgloss.Blend1D(depthLevels, stops...)
	styles := make([]lipgloss.Style, depthLevels)
	for i := range styles {
		styles[i] = lipgloss.NewStyle().Foreground(colors[min(i, len(colors)-1)])
	}
	return styles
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
	case kindStar:
		return s.star
	case kindSky:
		return s.sky[c.level]
	case kindSun:
		return s.sun[c.level]
	case kindMesa:
		return s.mesa
	case kindGrid:
		return s.grid[c.level]
	case kindRoadEdge:
		return s.edge
	case kindRoadLine:
		return s.line
	case kindDust:
		return s.dust
	case kindNoiseFaint:
		return s.muted.Faint(true)
	case kindNoise, kindShadow:
		return s.muted
	case kindTagline:
		return s.tagline
	case kindMark:
		return s.mark[c.level]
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
