package components

import (
	"math"
	"math/rand/v2"
)

// What a canvas cell holds; the launch animation picks a style for each kind.
const (
	kindEmpty uint8 = iota
	kindStar
	kindStreet
	kindTower      // edges in the logo's color
	kindTowerOther // edges in the second color, for some towers
	kindCar
	kindTaillight
	kindNoiseFaint
	kindNoise
	kindMark
	kindShadow
	kindShine
	kindTagline
)

// depthLevels is how many steps of brightness a tower edge has, by distance.
const depthLevels = 10

type cell struct {
	r     rune
	kind  uint8
	level int8
	depth float64 // 1/z: larger is nearer; 0 is empty
}

type canvas struct {
	w, h  int
	cells []cell
	// density is the share of a line's cells that line draws, so a shape
	// can come in as scattered dots before its edges close up.
	density float64
}

func newCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, cells: make([]cell, w*h), density: 1}
	for i := range c.cells {
		c.cells[i].r = ' '
	}
	return c
}

func (c *canvas) at(x, y int) *cell { return &c.cells[y*c.w+x] }

// plot draws r at x, y unless something nearer is already there.
func (c *canvas) plot(x, y int, depth float64, r rune, kind uint8, level int) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	if p := c.at(x, y); depth > p.depth {
		*p = cell{r: r, kind: kind, level: int8(level), depth: depth}
	}
}

// put draws r at x, y over whatever is there.
func (c *canvas) put(x, y int, r rune, kind uint8) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		*c.at(x, y) = cell{r: r, kind: kind, depth: math.Inf(1)}
	}
}

// point is a projected vertex: screen column, screen row and 1/z.
type point [3]float64

func lerp(a, b point, f float64) point {
	return point{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f, a[2] + (b[2]-a[2])*f}
}

// line draws a depth-tested segment, with its depth scaled by bias so edges
// win over the faces they border. It is clipped to the screen first, since a
// vertex close to the camera projects far outside it.
func (c *canvas) line(a, b point, r rune, kind uint8, level int, bias float64) {
	t0, t1 := 0.0, 1.0
	dx, dy := b[0]-a[0], b[1]-a[1]
	for _, e := range [4][2]float64{{-dx, a[0]}, {dx, float64(c.w) - a[0]}, {-dy, a[1]}, {dy, float64(c.h) - a[1]}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return
			}
			continue
		}
		t := q / p
		if p < 0 {
			if t > t1 {
				return
			}
			t0 = max(t0, t)
		} else {
			if t < t0 {
				return
			}
			t1 = min(t1, t)
		}
	}
	a, b = lerp(a, b, t0), lerp(a, b, t1)
	n := max(1, int(math.Ceil(max(math.Abs(b[0]-a[0]), math.Abs(b[1]-a[1]))*1.5)))
	for i := 0; i <= n; i++ {
		p := lerp(a, b, float64(i)/float64(n))
		if c.density < 1 && float64(scramble(int(p[0]), int(p[1]), 3)%100) >= c.density*100 {
			continue
		}
		c.plot(int(math.Floor(p[0])), int(math.Floor(p[1])), p[2]*bias, r, kind, level)
	}
}

// triangle fills a triangle with blanks, so a tower hides what is behind it.
func (c *canvas) triangle(a, b, d point) {
	area := (b[0]-a[0])*(d[1]-a[1]) - (b[1]-a[1])*(d[0]-a[0])
	if math.Abs(area) < 1e-6 {
		return
	}
	x0 := max(0, int(math.Floor(min(a[0], b[0], d[0]))))
	x1 := min(c.w-1, int(math.Ceil(max(a[0], b[0], d[0]))))
	y0 := max(0, int(math.Floor(min(a[1], b[1], d[1]))))
	y1 := min(c.h-1, int(math.Ceil(max(a[1], b[1], d[1]))))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			w0 := ((b[0]-px)*(d[1]-py) - (b[1]-py)*(d[0]-px)) / area
			w1 := ((d[0]-px)*(a[1]-py) - (d[1]-py)*(a[0]-px)) / area
			w2 := 1 - w0 - w1
			if w0 < -0.02 || w1 < -0.02 || w2 < -0.02 {
				continue
			}
			c.plot(x, y, w0*a[2]+w1*b[2]+w2*d[2], ' ', kindEmpty, 0)
		}
	}
}

// slopeChar is the box-drawing character closest to a line drawn in screen
// direction dx, dy, with cells twice as tall as wide.
func slopeChar(dx, dy float64) rune {
	angle := math.Atan2(dy*2, dx)
	s, c := math.Abs(math.Sin(angle)), math.Abs(math.Cos(angle))
	switch {
	case s < 0.38:
		return '─'
	case c < 0.38:
		return '│'
	case (dx > 0) == (dy > 0):
		return '╲'
	default:
		return '╱'
	}
}

type tower struct {
	x, z, w, d, h float64
	other         bool
}

const (
	blockLength = 7.0
	blocks      = 24
	stripLength = blockLength * blocks // the city repeats after this distance
	farthest    = 95.0
)

// towers line both sides of the avenue, three rows deep, the same on every
// run so the flight always looks alike.
var towers = func() []tower {
	r := rand.New(rand.NewPCG(22, 22))
	var list []tower
	for j := range blocks {
		for _, side := range []float64{-1, 1} {
			for row := range 3 {
				w, d := 2+r.Float64()*2.2, 2.4+r.Float64()*2.8
				h := 6 + r.Float64()*16
				if row == 0 {
					h = 3 + r.Float64()*9
				}
				list = append(list, tower{
					x: side * (5 + float64(row)*6.5 + r.Float64()*1.5),
					z: float64(j)*blockLength + r.Float64()*2,
					w: w, d: d, h: h,
					other: r.Float64() < 0.3,
				})
			}
		}
	}
	return list
}()

var (
	boxFaces = [][4]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {0, 1, 5, 4}, {3, 2, 6, 7}, {1, 2, 6, 5}, {0, 3, 7, 4}}
	boxEdges = [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6}, {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}
)

// drawCity draws the city t seconds into a night flight down its avenue.
// View space has x to the right, y up and z away from the camera.
func drawCity(c *canvas, t float64) {
	camZ := t * 8
	camX, camY := 0.8*math.Sin(t*0.3), 3.2+0.6*math.Sin(t*0.4)
	tilt := 0.04 * math.Sin(t*0.3) // the camera banks a little as it sways
	focal := min(0.3*float64(c.w), 0.9*float64(c.h))
	horizon := math.Round(float64(c.h) * 0.36)
	project := func(x, y, z float64) point {
		x, y, z = x+y*tilt, y-x*tilt, max(0.05, z)
		return point{float64(c.w)/2 + x/z*focal, horizon - y/z*focal*0.5, 1 / z}
	}

	// Stars sit behind everything.
	for y := 0; y < int(horizon)-1; y++ {
		for x := range c.w {
			switch scramble(x, y, 99) % 97 {
			case 0:
				c.plot(x, y, 1e-9, '·', kindStar, 0)
			case 1:
				c.plot(x, y, 1e-9, '.', kindStar, 0)
			}
		}
	}

	// The street's grid lies under the towers.
	const street = 1e-3
	// Far off the crossing lines crowd into a solid band, so one is drawn
	// only a few rows past the last.
	lastRow := math.Inf(1)
	for k := range 40 {
		z := math.Ceil(camZ/2)*2 + float64(k)*2 - camZ
		if z < 0.6 {
			continue
		}
		a, b := project(-60-camX, -camY, z), project(60-camX, -camY, z)
		if lastRow-(a[1]+b[1])/2 < 2.5 {
			continue
		}
		lastRow = (a[1] + b[1]) / 2
		c.line(a, b, '─', kindStreet, 0, street)
	}
	for lane := -36.0; lane <= 36; lane += 4 {
		a, b := project(lane-camX, -camY, 0.8), project(lane-camX, -camY, 90)
		r := slopeChar(b[0]-a[0], b[1]-a[1])
		if lane == 0 {
			r = '┊'
		}
		c.line(a, b, r, kindStreet, 0, street)
	}

	// A tower shows only while its inner wall stays clear of the screen's
	// middle, so the far end of the avenue stays open; it brightens from
	// nothing as it comes into view.
	const corridor = 0.25 // half the open middle, in units of focal
	for _, tw := range towers {
		z := math.Mod(math.Mod(tw.z-camZ, stripLength)+stripLength, stripLength)
		inner := math.Abs(tw.x-camX) - tw.w/2
		visibleFrom := min(farthest, inner/corridor)
		if z < 1.2 || z > visibleFrom {
			continue
		}
		kind := kindTower
		if tw.other {
			kind = kindTowerOther
		}
		level := min(depthLevels-1, int(depthLevels-z/9), int((visibleFrom-z)/1.5))
		// A tower coming into view rises out of the street, easing to a stop,
		// while its edges fill in from scattered dots.
		grown := min(1, (visibleFrom-z)/12)
		height := tw.h * max(0.05, 1-math.Pow(1-grown, 3))
		c.density = min(1, 0.2+grown*1.6)
		x0, y0 := tw.x-camX-tw.w/2, -camY
		drawBox(c, project, x0, x0+tw.w, y0, height-camY, z, z+tw.d, kind, max(0, level))
		// Floors, on the side that faces the avenue.
		side := x0 + tw.w
		if tw.x > 0 {
			side = x0
		}
		for fy := 2.5; fy < height-0.5; fy += 2.5 {
			c.line(project(side, fy-camY, z), project(side, fy-camY, z+tw.d), '·', kind, max(0, level-3), 1.008)
		}
	}

	c.density = 1
	drawCar(c, project, t, -camX, -camY)
}

// drawBox draws a solid box with lit edges, hiding what lies behind it.
func drawBox(c *canvas, project func(x, y, z float64) point, x0, x1, y0, y1, z0, z1 float64, kind uint8, level int) {
	v := [8]point{
		project(x0, y0, z0), project(x1, y0, z0), project(x1, y1, z0), project(x0, y1, z0),
		project(x0, y0, z1), project(x1, y0, z1), project(x1, y1, z1), project(x0, y1, z1),
	}
	for _, f := range boxFaces {
		c.triangle(v[f[0]], v[f[1]], v[f[2]])
		c.triangle(v[f[0]], v[f[2]], v[f[3]])
	}
	for _, e := range boxEdges {
		a, b := v[e[0]], v[e[1]]
		c.line(a, b, slopeChar(b[0]-a[0], b[1]-a[1]), kind, level, 1.015)
	}
}

// drawCar draws a car driving ahead of the camera down the middle of the
// avenue, whose ground is at y; x is the avenue's middle.
func drawCar(c *canvas, project func(x, y, z float64) point, t, x, y float64) {
	const z = 4.5
	y += 0.25 + 0.03*math.Sin(t*11) // a little bounce on the road
	drawBox(c, project, x-1, x+1, y, y+0.6, z, z+3.8, kindCar, 0)
	drawBox(c, project, x-0.8, x+0.8, y+0.6, y+1.05, z+0.9, z+2.6, kindCar, 0)
	for _, side := range []float64{-0.75, 0.75} {
		p := project(x+side, y+0.4, z)
		c.plot(int(p[0]), int(p[1]), p[2]*1.05, '▪', kindTaillight, 0)
	}
}
