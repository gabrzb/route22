package theme

import (
	"image/color"
	"math"

	"github.com/charmbracelet/x/ansi"
)

// MinContrast is the contrast ratio below which the editor warns about a
// color. WCAG asks 3:1 for large text and interface parts.
const MinContrast = 3.0

// Contrast is the WCAG contrast ratio between two colors, from 1 to 21. It
// reports false when either color is unknown: nil, the terminal's own, or one
// of the 16 ANSI colors, which each terminal paints its own way.
func Contrast(fg, bg color.Color) (float64, bool) {
	if !known(fg) || !known(bg) {
		return 0, false
	}
	a, b := luminance(fg), luminance(bg)
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05), true
}

func known(c color.Color) bool {
	if c == nil {
		return false
	}
	_, basic := c.(ansi.BasicColor)
	return !basic
}

// luminance is the WCAG relative luminance of c.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	channel := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
}
