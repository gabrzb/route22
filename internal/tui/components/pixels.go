package components

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// The road on dark terminals is painted in pixels: each cell shows two, the
// upper as the foreground of '▀' and the lower as its background, so shapes
// fill and colors blend instead of being drawn in characters.

type rgb struct{ r, g, b uint8 }

func hexRGB(s string) rgb {
	var c rgb
	fmt.Sscanf(s, "#%02x%02x%02x", &c.r, &c.g, &c.b)
	return c
}

func mix(a, b rgb, f float64) rgb {
	f = max(0, min(1, f))
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f + 0.5) }
	return rgb{m(a.r, b.r), m(a.g, b.g), m(a.b, b.b)}
}

func (c rgb) scale(f float64) rgb { return mix(rgb{}, c, f) }

// ramp is the color at f, from 0 to 1, along evenly spaced stops.
func ramp(f float64, stops ...rgb) rgb {
	f = max(0, min(1, f)) * float64(len(stops)-1)
	i := min(int(f), len(stops)-2)
	return mix(stops[i], stops[i+1], f-float64(i))
}

type pixel struct {
	c   rgb
	set bool // unset pixels show the terminal's own background
}

type pixels struct {
	w, h int
	px   []pixel
}

func newPixels(w, h int) *pixels { return &pixels{w: w, h: h, px: make([]pixel, w*h)} }

func (p *pixels) in(x, y int) bool { return x >= 0 && y >= 0 && x < p.w && y < p.h }

func (p *pixels) set(x, y int, c rgb) {
	if p.in(x, y) {
		p.px[y*p.w+x] = pixel{c, true}
	}
}

// blend lays c over a pixel with opacity a.
func (p *pixels) blend(x, y int, c rgb, a float64) {
	if p.in(x, y) {
		q := &p.px[y*p.w+x]
		*q = pixel{mix(q.c, c, a), true}
	}
}

// fillPoly fills a convex polygon, given in either winding, sampling each
// pixel at its center.
func (p *pixels) fillPoly(pts [][2]float64, c rgb) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range pts {
		x0, y0, x1, y1 = min(x0, q[0]), min(y0, q[1]), max(x1, q[0]), max(y1, q[1])
	}
	for y := max(0, int(math.Floor(y0))); y <= min(p.h-1, int(math.Ceil(y1))); y++ {
		for x := max(0, int(math.Floor(x0))); x <= min(p.w-1, int(math.Ceil(x1))); x++ {
			if insideConvex(pts, float64(x)+0.5, float64(y)+0.5) {
				p.set(x, y, c)
			}
		}
	}
}

func insideConvex(pts [][2]float64, x, y float64) bool {
	sign := 0.0
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		cross := (b[0]-a[0])*(y-a[1]) - (b[1]-a[1])*(x-a[0])
		if cross == 0 {
			continue
		}
		if sign == 0 {
			sign = cross
		} else if (cross > 0) != (sign > 0) {
			return false
		}
	}
	return true
}

// line draws a segment with opacity a, and a faint glow around it when glow
// is above 0.
func (p *pixels) line(x0, y0, x1, y1 float64, c rgb, a, glow float64) {
	n := int(math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0))))
	if n > 4*(p.w+p.h) {
		// A point near the camera projects far off screen; walking to it
		// would only spend time outside.
		f := float64(4*(p.w+p.h)) / float64(n)
		x1, y1, n = x0+(x1-x0)*f, y0+(y1-y0)*f, 4*(p.w+p.h)
	}
	for i := 0; i <= max(1, n); i++ {
		f := float64(i) / float64(max(1, n))
		x, y := int(math.Floor(x0+(x1-x0)*f)), int(math.Floor(y0+(y1-y0)*f))
		if glow > 0 {
			for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				p.blend(x+d[0], y+d[1], c, glow*a)
			}
		}
		p.blend(x, y, c, a)
	}
}

// fade dims the pixels and drops them in a scattered order, until at
// progress 1 none is left.
func (p *pixels) fade(progress float64) {
	for y := range p.h {
		for x := range p.w {
			q := &p.px[y*p.w+x]
			if float64(scramble(x, y, 5)%100) < progress*100 {
				q.set = false
				continue
			}
			q.c = q.c.scale(1 - progress*0.7)
		}
	}
}

// sgr tracks the colors a line has set, so a run of alike cells sets them once.
type sgr struct {
	fg, bg      *rgb
	bold, faint bool
}

func (s sgr) same(o sgr) bool {
	eq := func(a, b *rgb) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return eq(s.fg, o.fg) && eq(s.bg, o.bg) && s.bold == o.bold && s.faint == o.faint
}

func (s sgr) write(out *strings.Builder) {
	out.WriteString("\x1b[0")
	if s.bold {
		out.WriteString(";1")
	}
	if s.faint {
		out.WriteString(";2")
	}
	if s.fg != nil {
		fmt.Fprintf(out, ";38;2;%d;%d;%d", s.fg.r, s.fg.g, s.fg.b)
	}
	if s.bg != nil {
		fmt.Fprintf(out, ";48;2;%d;%d;%d", s.bg.r, s.bg.g, s.bg.b)
	}
	out.WriteByte('m')
}

func toRGB(c color.Color) *rgb {
	if c == nil {
		return nil
	}
	if _, none := c.(lipgloss.NoColor); none {
		return nil
	}
	r, g, b, _ := c.RGBA()
	return &rgb{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

// renderPixels writes the pixels as cells, with the logo's cells from c over
// them on the pixels' background.
func (s launchStyles) renderPixels(p *pixels, c *canvas) string {
	var out strings.Builder
	for y := range c.h {
		if y > 0 {
			out.WriteByte('\n')
		}
		var cur sgr
		started := false
		for x := range c.w {
			top, bottom := p.px[2*y*p.w+x], p.px[(2*y+1)*p.w+x]
			var next sgr
			r := ' '
			if cell := c.at(x, y); cell.kind != kindEmpty {
				st := s.style(*cell)
				next = sgr{fg: toRGB(st.GetForeground()), bold: st.GetBold(), faint: st.GetFaint()}
				r = cell.r
				switch {
				case top.set:
					next.bg = &top.c
				case bottom.set:
					next.bg = &bottom.c
				}
			} else {
				switch {
				case top.set && bottom.set:
					r, next.fg, next.bg = '▀', &top.c, &bottom.c
				case top.set:
					r, next.fg = '▀', &top.c
				case bottom.set:
					r, next.fg = '▄', &bottom.c
				}
			}
			if !started || !next.same(cur) {
				next.write(&out)
				cur, started = next, true
			}
			out.WriteRune(r)
		}
		out.WriteString("\x1b[0m")
	}
	return out.String()
}
