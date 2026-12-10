package components

import "math"

// The sunset's colors, from the references the scene follows.
var (
	skyStops    = []rgb{hexRGB("#0a0420"), hexRGB("#1e0a44"), hexRGB("#4a0e6a"), hexRGB("#8a1a7a"), hexRGB("#d0307a")}
	sunStops    = []rgb{hexRGB("#ffe85a"), hexRGB("#ff9a5a"), hexRGB("#d0108a")}
	groundStops = []rgb{hexRGB("#3a0e60"), hexRGB("#160630"), hexRGB("#0c0220")}
	gridFar     = hexRGB("#6a1a8a")
	gridNear    = hexRGB("#ffb0ff")
	neonCyan    = hexRGB("#4af0ff")
	neonPink    = hexRGB("#ff6ad5")
	mesaShade   = hexRGB("#1a0630")
	roadTar     = hexRGB("#12041f")
	dashYellow  = hexRGB("#ffe08a")
	carRed      = hexRGB("#d83a3a")
	glassDark   = hexRGB("#2a0a3a")
	lightRed    = hexRGB("#ff3a5a")
	dustSand    = hexRGB("#e89a6a")
	starWhite   = hexRGB("#d8e4f0")
)

// drawRoadPixels paints the drive down the road t seconds in, the same scene
// drawRoad draws in characters. Pixels are about square, so y needs no
// squeezing.
func drawRoadPixels(p *pixels, t float64) {
	camZ := t * 8
	camX, camY := 0.8*math.Sin(t*0.3), 3.2+0.6*math.Sin(t*0.4)
	tilt := 0.04 * math.Sin(t*0.3)
	w, h := float64(p.w), float64(p.h)
	focal := min(0.3*w, 0.45*h)
	horizon := math.Round(h * 0.36)
	project := func(x, y, z float64) [2]float64 {
		x, y, z = x+y*tilt, y-x*tilt, max(0.05, z)
		return [2]float64{w/2 + x/z*focal, horizon - y/z*focal}
	}
	poly := func(c rgb, pts ...[2]float64) { p.fillPoly(pts, c) }
	seg := func(a, b [2]float64, c rgb, alpha, glow float64) { p.line(a[0], a[1], b[0], b[1], c, alpha, glow) }

	for y := 0; y < int(horizon); y++ {
		c := ramp(float64(y)/horizon, skyStops...)
		for x := range p.w {
			p.set(x, y, c)
		}
	}
	for y := 0; y < int(horizon*0.6); y++ {
		for x := range p.w {
			if scramble(x, y, 99)%260 == 0 && scramble(x, y, int(t*5))%6 != 0 {
				p.blend(x, y, starWhite, 0.5+float64(scramble(x, y, 3)%50)/100)
			}
		}
	}

	// The sun rises and glows, cut by stripes that widen toward the horizon.
	radius, cx := horizon*0.78, w/2
	cy := horizon + radius*(1-sunRise(t))
	for y := int(cy - radius*1.4); y < int(horizon); y++ {
		for x := int(cx - radius*1.4); x <= int(cx+radius*1.4); x++ {
			dx, dy := float64(x)+0.5-cx, cy-float64(y)-0.5
			d := math.Hypot(dx, dy)
			if d > radius {
				p.blend(x, y, sunStops[2], 0.35*max(0, 1-(d-radius)/(radius*0.4)))
				continue
			}
			v := dy / radius // 1 at the top, 0 at the middle
			if v < 0.55 {
				band := (0.55 - v) / 0.11
				if band-math.Floor(band) < 0.2+0.1*math.Floor(band) {
					continue
				}
			}
			p.set(x, y, ramp(1-v, sunStops...))
		}
	}

	for _, m := range mesas {
		x := m.x - camX
		a, b := project(x-m.w/2, -camY, m.z), project(x+m.w/2, -camY, m.z)
		d, e := project(x+m.top/2, -camY+m.h, m.z), project(x-m.top/2, -camY+m.h, m.z)
		poly(mesaShade, a, b, d, e)
		inset := (m.w - m.top) / 2 * 0.65
		seg(project(x-m.w/2+inset, -camY+m.h*0.65, m.z), project(x+m.w/2-inset, -camY+m.h*0.65, m.z), neonCyan, 0.35, 0)
		seg(a, e, neonCyan, 1, 0.2)
		seg(e, d, neonCyan, 1, 0.2)
		seg(d, b, neonCyan, 1, 0.2)
	}

	for y := int(horizon); y < p.h; y++ {
		c := ramp((float64(y)-horizon)/(h-horizon), groundStops...)
		for x := range p.w {
			p.set(x, y, c)
		}
	}

	// The grid: brighter and more solid near the camera.
	gridColor := func(z float64) (rgb, float64) {
		return mix(gridFar, gridNear, 1-z/25), max(0, min(1, 1.25-z/22))
	}
	lastY := math.Inf(1)
	for k := range 60 {
		z := math.Ceil(camZ/2)*2 + float64(k)*2 - camZ
		if z < 0.6 {
			continue
		}
		y := project(0, -camY, z)[1]
		if lastY-y < 4 || z > 30 {
			continue
		}
		lastY = y
		c, a := gridColor(z)
		seg(project(-80-camX, -camY, z), project(-roadHalf-camX, -camY, z), c, a, 0.15)
		seg(project(roadHalf-camX, -camY, z), project(80-camX, -camY, z), c, a, 0.15)
	}
	pieces := []float64{0.6, 1, 1.5, 2.5, 4, 6, 9, 14, 20, 30, 45, 70, 120}
	for lane := 6.0; lane <= 40; lane += 4 {
		for _, side := range []float64{-1, 1} {
			for i := range len(pieces) - 1 {
				c, a := gridColor(pieces[i])
				seg(project(side*lane-camX, -camY, pieces[i]), project(side*lane-camX, -camY, pieces[i+1]), c, a, 0.15)
			}
		}
	}

	far, near := 200.0, 0.6
	poly(roadTar, project(-roadHalf-camX, -camY, near), project(roadHalf-camX, -camY, near),
		project(roadHalf-camX, -camY, far), project(-roadHalf-camX, -camY, far))
	for _, side := range []float64{-1, 1} {
		seg(project(side*roadHalf-camX, -camY, near), project(side*roadHalf-camX, -camY, far), neonPink, 1, 0.3)
	}
	for k := range 40 {
		z := math.Ceil(camZ/5)*5 + float64(k)*5 - camZ
		if z < 0.8 {
			continue
		}
		poly(dashYellow.scale(max(0.35, 1-z/120)), project(-0.2-camX, -camY, z), project(0.2-camX, -camY, z),
			project(0.2-camX, -camY, z+2.5), project(-0.2-camX, -camY, z+2.5))
	}
	// The horizon glows where the sky meets the ground.
	for x := range p.w {
		p.blend(x, int(horizon), neonPink, 0.45)
		p.blend(x, int(horizon)-1, neonPink, 0.15)
	}

	if z, x, ok := carPlace(t); ok {
		drawCarPixels(p, project, t, z, x-camX, -camY)
	}
	if progress := reveal(t); progress < 1 {
		for y := range p.h {
			for x := range p.w {
				if !openAt(x, y, p.w, p.h, horizon, progress) {
					p.px[y*p.w+x].set = false
				}
			}
		}
	}
}

// drawCarPixels paints a race car z ahead of the camera, as wide and tall as
// a road car would be, painter's style: the farthest parts first, faces that
// look away before the ones that face the camera, the dust last.
func drawCarPixels(p *pixels, project func(x, y, z float64) [2]float64, t, z, x, y float64) {
	y += 0.03 * math.Sin(t*11) // y is the ground, with a little bounce
	box := func(x0, x1, y0, y1, z0, z1 float64, c rgb) {
		x0, x1, y0, y1, z0, z1 = x+x0, x+x1, y+y0, y+y1, z+z0, z+z1
		if x0 > 0 {
			p.fillPoly([][2]float64{project(x0, y0, z0), project(x0, y1, z0), project(x0, y1, z1), project(x0, y0, z1)}, c.scale(0.6))
		}
		if x1 < 0 {
			p.fillPoly([][2]float64{project(x1, y0, z0), project(x1, y1, z0), project(x1, y1, z1), project(x1, y0, z1)}, c.scale(0.6))
		}
		top := [][2]float64{project(x0, y1, z0), project(x1, y1, z0), project(x1, y1, z1), project(x0, y1, z1)}
		p.fillPoly(top, mix(c, gridNear, 0.25))
		back := [][2]float64{project(x0, y0, z0), project(x1, y0, z0), project(x1, y1, z0), project(x0, y1, z0)}
		p.fillPoly(back, c)
		p.line(back[3][0], back[3][1], back[2][0], back[2][1], mix(c, starWhite, 0.4), 1, 0)
	}
	tire := hexRGB("#4a3a66") // lighter than the road, so the wheels stand out
	for _, side := range []float64{-1, 1} {
		box(side*0.82-0.14, side*0.82+0.14, 0, 0.4, 2.9, 3.5, tire) // front tires, narrower
	}
	box(-0.3, 0.3, 0.12, 0.3, 2.6, 4.1, carRed.scale(0.85))   // the nose
	box(-0.62, 0.62, 0.1, 0.42, 0.1, 2.8, carRed)             // the body, low between the wheels
	box(-0.28, 0.28, 0.42, 0.72, 0.4, 2.2, carRed.scale(0.9)) // the engine cover
	box(-0.14, 0.14, 0.62, 0.86, 1.9, 2.25, starWhite)        // the driver's helmet
	for _, side := range []float64{-1, 1} {
		box(side*0.8-0.2, side*0.8+0.2, 0, 0.55, 0.15, 1.0, tire)            // fat rear tires
		box(side*0.3-0.03, side*0.3+0.03, 0.42, 0.88, 0.05, 0.25, glassDark) // the wing's posts
		box(side*0.97-0.03, side*0.97+0.03, 0.72, 1.05, -0.1, 0.4, carRed)   // its end plates
	}
	box(-1, 1, 0.86, 1.05, -0.1, 0.4, mix(carRed, starWhite, 0.15)) // the rear wing
	// Taillights at the corners and a rain light in the middle, with a glow.
	lamp := func(x0, x1, y0, y1 float64) {
		a, b := project(x+x0, y+y0, z+0.1), project(x+x1, y+y1, z+0.1)
		lx0, lx1, ly0, ly1 := min(a[0], b[0]), max(a[0], b[0]), min(a[1], b[1]), max(a[1], b[1])
		for gy := int(ly0) - 2; gy <= int(ly1)+2; gy++ {
			for gx := int(lx0) - 3; gx <= int(lx1)+3; gx++ {
				p.blend(gx, gy, lightRed, 0.22*min(1, 10/z)) // the glow thins with distance
			}
		}
		p.fillPoly([][2]float64{{lx0, ly0}, {lx1, ly0}, {lx1, ly1}, {lx0, ly1}}, lightRed)
	}
	lamp(-0.58, -0.36, 0.2, 0.34)
	lamp(0.36, 0.58, 0.2, 0.34)
	lamp(-0.07, 0.07, 0.16, 0.3)

	frame := int(t * 20)
	for i := range 24 {
		dz := 0.2 + float64(i%8)*0.15
		spread := (float64(scramble(i, frame/2, 11)%100)/100 - 0.5) * (1.8 + dz)
		q := project(x+spread, y+0.05+dz*0.12, z-dz)
		if scramble(i, frame, 13)%3 == 0 {
			continue
		}
		// A soft puff: solid in the middle, thin at the edges.
		a := 0.18 + 0.18*(1-dz/1.4)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				p.blend(int(q[0])+dx, int(q[1])+dy, dustSand, a/float64(1+dx*dx+dy*dy))
			}
		}
	}
}
