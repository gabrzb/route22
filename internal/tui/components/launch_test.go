package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

const cityGlyphs = "│─╱╲┊·"

func TestLaunchFillsTheScreenOnEveryFrame(t *testing.T) {
	check := func(p theme.Palette, name string, frame, width, height int) {
		lines := strings.Split(Launch(p, frame, width, height, "Route22"), "\n")
		if len(lines) != height {
			t.Fatalf("%s %dx%d frame %d: %d lines", name, width, height, frame, len(lines))
		}
		for _, line := range lines {
			if w := ansi.StringWidth(line); w != width {
				t.Fatalf("%s %dx%d frame %d: a line is %d wide", name, width, height, frame, w)
			}
		}
	}
	for _, size := range [][2]int{{100, 34}, {80, 24}, {200, 60}, {30, 8}, {1, 1}} {
		for frame := 1; frame <= LaunchFrames; frame++ {
			check(theme.Palette{}, "no colors", frame, size[0], size[1])
		}
	}
	for _, th := range theme.BuiltIn() {
		for _, light := range []bool{false, true} {
			for _, frame := range []int{1, cityFrames + fadeFrames/2, LaunchFrames} {
				check(th.Palette(light), th.Name, frame, 80, 24)
			}
		}
	}
}

func TestLaunchFliesThroughTheCityThenShowsTheLogo(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	first := ansi.Strip(Launch(p, 1, 100, 34, "Route22"))
	if !strings.ContainsAny(first, "│╱╲") || strings.Contains(first, "██") {
		t.Fatalf("the first frame should show the city alone:\n%s", first)
	}
	last := ansi.Strip(Launch(p, LaunchFrames, 100, 34, "Route22"))
	if strings.ContainsAny(last, cityGlyphs) {
		t.Fatalf("the city should have faded out by the last frame:\n%s", last)
	}
	if !strings.Contains(last, "╚══██╔══╝") || !strings.Contains(last, "Connect. Browse. Tunnel.") {
		t.Fatalf("the last frame should show the logo and tagline:\n%s", last)
	}
	if small := ansi.Strip(Launch(p, LaunchFrames, 40, 12, "Route22")); !strings.Contains(small, "Route22") {
		t.Fatalf("a small screen should show the name:\n%s", small)
	}
}
