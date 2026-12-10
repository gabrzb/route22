package components

import "math"

// What a canvas cell holds; the launch animation picks a style for each kind.
const (
	kindEmpty uint8 = iota
	kindStar
	kindSky
	kindSun
	kindMesa
	kindGrid
	kindRoadEdge
	kindRoadLine
	kindCar
	kindTaillight
	kindDust
	kindNoiseFaint
	kindNoise
	kindMark
	kindShadow
	kindShine
	kindTagline
)

// depthLevels is how many steps of color a kind has: by distance for the grid,
// by height for the sky and the sun.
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
func (c *canvas) put(x, y int, r rune, kind uint8, level int) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		*c.at(x, y) = cell{r: r, kind: kind, level: int8(level), depth: math.Inf(1)}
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

// triangle fills a triangle with blanks, so a box hides what is behind it.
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

// mesa is a flat-topped butte on the horizon, w wide at its foot and top
// wide on top. It keeps its place in view space, so it stays far off while
// the road runs under the camera.
type mesa struct{ x, z, w, top, h float64 }

var mesas = []mesa{
	{-36, 46, 24, 11, 12}, {-17, 40, 11, 5, 17}, {19, 44, 15, 7, 14}, {38, 38, 20, 10, 8},
}

var (
	boxFaces = [][4]int{{0, 1, 2, 3}, {4, 5, 6, 7}, {0, 1, 5, 4}, {3, 2, 6, 7}, {1, 2, 6, 5}, {0, 3, 7, 4}}
	boxEdges = [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6}, {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}
)

// roadHalf is half the road's width; the grid stays off it.
const roadHalf = 3.5

// gridLevel is how bright the grid is z away: brightest near the camera.
func gridLevel(z float64) int { return max(0, min(depthLevels-1, int(depthLevels-z/5))) }

// drawRoad draws a desert road at dusk t seconds into a drive down it: a
// striped sun setting behind mesas, the ground a neon grid.
// View space has x to the right, y up and z away from the camera.
func drawRoad(c *canvas, t float64) {
	camZ := t * 8
	camX, camY := 0.8*math.Sin(t*0.3), 3.2+0.6*math.Sin(t*0.4)
	tilt := 0.04 * math.Sin(t*0.3) // the camera banks a little as it sways
	focal := min(0.3*float64(c.w), 0.9*float64(c.h))
	horizon := math.Round(float64(c.h) * 0.36)
	project := func(x, y, z float64) point {
		x, y, z = x+y*tilt, y-x*tilt, max(0.05, z)
		return point{float64(c.w)/2 + x/z*focal, horizon - y/z*focal*0.5, 1 / z}
	}

	// The sky glows toward the horizon; stars show where it is dark.
	for y := 0; y < int(horizon); y++ {
		f := float64(y+1) / horizon
		level := int(f * (depthLevels - 1))
		for x := range c.w {
			if float64(scramble(x, y, 7)%100) < math.Pow(f, 4)*100 {
				c.plot(x, y, 1e-9, '░', kindSky, level)
			} else if scramble(x, y, 99)%61 == 0 {
				c.plot(x, y, 1e-9, '·', kindStar, 0)
			}
		}
	}

	// The sun rises onto the horizon, cut by stripes that widen as it sinks.
	radius := horizon * 0.8 // in rows; a cell is twice as tall as wide
	cy := horizon + radius*(1-sunRise(t))
	for y := int(cy - radius); y < int(horizon); y++ {
		dy := (cy - float64(y)) / radius // 1 at the top, 0 at the middle
		r := '█'
		if dy < 0.6 && int(horizon-float64(y))%2 == 1 {
			r = '▀' // a thin stripe
			if dy < 0.35 {
				continue // a wide one
			}
		}
		half := radius * 2 * math.Sqrt(max(0, 1-dy*dy))
		for x := int(float64(c.w)/2 - half); x < int(float64(c.w)/2+half); x++ {
			c.plot(x, y, 2e-9, r, kindSun, int((1-dy)*(depthLevels-1)))
		}
	}

	for _, m := range mesas {
		drawMesa(c, project, m.x-camX, -camY, m)
	}

	// The grid lies on the ground on both sides of the road.
	const ground = 1e-3
	// Far off the crossing lines crowd into a solid band, so one is drawn
	// only a few rows past the last.
	lastRow := math.Inf(1)
	for k := range 40 {
		z := math.Ceil(camZ/2)*2 + float64(k)*2 - camZ
		if z < 0.6 {
			continue
		}
		a, b := project(-60-camX, -camY, z), project(-roadHalf-camX, -camY, z)
		d, e := project(roadHalf-camX, -camY, z), project(60-camX, -camY, z)
		if lastRow-(a[1]+e[1])/2 < 2.5 {
			continue
		}
		lastRow = (a[1] + e[1]) / 2
		c.line(a, b, '─', kindGrid, gridLevel(z), ground)
		c.line(d, e, '─', kindGrid, gridLevel(z), ground)
	}
	// Lines along the road are drawn in pieces, each as bright as its distance.
	pieces := []float64{0.8, 2, 4, 8, 16, 32, 90}
	along := func(x float64, r rune, kind uint8, level func(float64) int) {
		for i := range len(pieces) - 1 {
			a, b := project(x-camX, -camY, pieces[i]), project(x-camX, -camY, pieces[i+1])
			if r == 0 {
				r = slopeChar(b[0]-a[0], b[1]-a[1])
			}
			c.line(a, b, r, kind, level(pieces[i]), ground)
		}
	}
	for lane := 6.0; lane <= 36; lane += 4 {
		along(-lane, 0, kindGrid, gridLevel)
		along(lane, 0, kindGrid, gridLevel)
	}
	edge := func(float64) int { return 0 }
	along(-roadHalf, 0, kindRoadEdge, edge)
	along(roadHalf, 0, kindRoadEdge, edge)
	// The dashes down the middle run toward the camera.
	for k := range 30 {
		z := math.Ceil(camZ/5)*5 + float64(k)*5 - camZ
		if z < 0.8 {
			continue
		}
		c.line(project(-camX, -camY, z), project(-camX, -camY, z+2), '┃', kindRoadLine, 0, ground*2)
	}

	if z, x, ok := carPlace(t); ok {
		drawCar(c, project, t, z, x-camX, -camY)
	}
	c.open(reveal(t), horizon)
}

// The scene opens for revealTime, while the sun rises for twice as long.
const revealTime = 0.8

// reveal is how far the scene has opened t seconds in, from 0 to 1.
func reveal(t float64) float64 { return min(1, t/revealTime) }

// sunRise is how far the sun has risen t seconds in, easing to a stop.
func sunRise(t float64) float64 { return 1 - math.Pow(1-min(1, t/(2*revealTime)), 3) }

// carPlace is where the car is t seconds in: it overtakes the camera from the
// right, slows into the middle of the road and holds there, then speeds off
// toward the horizon. ok is false before it arrives and once it is gone.
func carPlace(t float64) (z, x float64, ok bool) {
	const arrive, settled, leave, gone = 0.5, 1.3, 1.9, 250
	switch {
	case t < arrive:
		return 0, 0, false
	case t < settled:
		f := (t - arrive) / (settled - arrive)
		ease := 1 - (1-f)*(1-f)
		return 2.2 + 3.3*ease, 1.6 * (1 - ease), true
	case t < leave:
		return 5.5 + 0.25*math.Sin((t-settled)*4), 0, true
	}
	z = 5.5 + 160*(t-leave)*(t-leave)
	return z, 0, z < gone
}

// openAt says whether the point x, y of a w by h screen whose horizon is at
// horizon shows when the scene has opened progress of the way: it opens
// out of the middle of the horizon, its edge broken up.
func openAt(x, y, w, h int, horizon, progress float64) bool {
	if progress >= 1 {
		return true
	}
	span := max(horizon, float64(h)-horizon)
	d := math.Abs(float64(y)+0.5-horizon)/span + 0.5*math.Abs(float64(x)+0.5-float64(w)/2)/(float64(w)/2) +
		float64(scramble(x, y, 17)%100)/100*0.25
	return d < progress*1.75
}

// open hides what has not yet opened of the scene.
func (c *canvas) open(progress, horizon float64) {
	for y := range c.h {
		for x := range c.w {
			if !openAt(x, y, c.w, c.h, horizon, progress) {
				*c.at(x, y) = cell{r: ' '}
			}
		}
	}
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

// drawMesa draws a mesa's outline, hiding what lies behind it, with a ledge
// a third of the way down its face.
func drawMesa(c *canvas, project func(x, y, z float64) point, x, y float64, m mesa) {
	a, b := project(x-m.w/2, y, m.z), project(x+m.w/2, y, m.z)
	d, e := project(x+m.top/2, y+m.h, m.z), project(x-m.top/2, y+m.h, m.z)
	c.triangle(a, b, d)
	c.triangle(a, d, e)
	for _, edge := range [][2]point{{a, e}, {e, d}, {d, b}} {
		c.line(edge[0], edge[1], slopeChar(edge[1][0]-edge[0][0], edge[1][1]-edge[0][1]), kindMesa, 0, 1.015)
	}
	ledge := y + m.h*0.65
	inset := (m.w - m.top) / 2 * 0.65
	c.line(project(x-m.w/2+inset, ledge, m.z), project(x+m.w/2-inset, ledge, m.z), '·', kindMesa, 0, 1.015)
}

// drawCar draws a car z ahead of the camera, at x on the road whose ground
// is at y, kicking up dust.
func drawCar(c *canvas, project func(x, y, z float64) point, t, z, x, y float64) {
	bounce := 0.25 + 0.03*math.Sin(t*11) // a little bounce on the road
	drawBox(c, project, x-1, x+1, y+bounce, y+bounce+0.6, z, z+3.8, kindCar, 0)
	drawBox(c, project, x-0.8, x+0.8, y+bounce+0.6, y+bounce+1.05, z+0.9, z+2.6, kindCar, 0)
	for _, side := range []float64{-0.75, 0.75} {
		p := project(x+side, y+bounce+0.4, z)
		c.plot(int(p[0]), int(p[1]), p[2]*1.05, '▪', kindTaillight, 0)
	}
	// Dust swirls behind the wheels, thinning as it trails off.
	frame := int(t * 20)
	for i := range 14 {
		dz := 0.3 + float64(i%7)*0.25
		dx := (float64(scramble(i, frame/2, 11)%100)/100 - 0.5) * (1.6 + dz)
		p := project(x+dx, y+0.15+dz*0.15, z-dz)
		if scramble(i, frame, 13)%3 != 0 {
			c.plot(int(p[0]), int(p[1]), p[2]*0.5, '░', kindDust, 0)
		}
	}
}
