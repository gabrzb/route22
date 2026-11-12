package components

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

const (
	// LaunchFrames is the length of the launch animation, numbered from 1.
	LaunchFrames = 48

	// The logo decrypts over the first frames, a shine sweeps across it, and
	// the tagline types in under it before the animation holds and ends.
	decryptFrames = 24
	shineFrames   = 14
	shineWidth    = 6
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

// Launch draws frame of the launch animation: the app's logo appears as noise
// that decrypts from left to right, a shine sweeps across it and the tagline
// types in below. A screen too narrow or short for the logo decrypts the name.
func Launch(p theme.Palette, frame, width, height int, app string) string {
	width, height = max(1, width), max(1, height)
	art := logo
	if width < lipgloss.Width(logo[0]) || height < len(logo)+3 {
		art = []string{app}
	}
	frame--

	accent, muted := theme.Style(p.LogoMark).Bold(true), theme.Style(p.LogoShadow)
	shine := lipgloss.NewStyle().Bold(true)
	artWidth := lipgloss.Width(art[0])
	shineAt := (frame - decryptFrames) * (artWidth + shineWidth) / shineFrames

	rows := make([]string, 0, len(art)+2)
	for y, line := range art {
		var b strings.Builder
		for x, r := range []rune(line) {
			if r == ' ' {
				b.WriteRune(' ')
				continue
			}
			// Cells decrypt in a wave from the left, each a little early or late.
			reveal := x*(decryptFrames-8)/max(1, artWidth) + scramble(x, y, 0)%8
			switch {
			case frame < reveal-10:
				// Not yet reached: an occasional flicker over empty space.
				if scramble(x, y, frame/2)%5 == 0 {
					b.WriteString(muted.Faint(true).Render(string(noise[scramble(x, y, frame)%len(noise)])))
				} else {
					b.WriteRune(' ')
				}
			case frame < reveal:
				b.WriteString(muted.Render(string(noise[scramble(x, y, frame)%len(noise)])))
			case frame >= decryptFrames && x+y >= shineAt-shineWidth && x+y < shineAt:
				b.WriteString(shine.Render(string(r)))
			case r == '█' || len(art) == 1:
				b.WriteString(accent.Render(string(r)))
			default:
				b.WriteString(muted.Render(string(r))) // the logo's shadow
			}
		}
		rows = append(rows, b.String())
	}

	typed := max(0, min(len(tagline), (frame-decryptFrames+4)*2))
	rows = append(rows, "", muted.Render(tagline[:typed])+strings.Repeat(" ", len(tagline)-typed))
	for i := range rows {
		rows[i] = lipgloss.PlaceHorizontal(width, lipgloss.Center, Clip(rows[i], width))
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, strings.Join(rows, "\n"))
}
