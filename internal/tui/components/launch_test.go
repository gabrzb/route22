package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

const roadGlyphs = "│─╱╲┃·░"

func TestLaunchFillsTheScreenOnEveryFrame(t *testing.T) {
	check := func(p theme.Palette, light bool, name string, frame, width, height int) {
		lines := strings.Split(Launch(p, light, frame, width, height, "Route22"), "\n")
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
			check(theme.Palette{}, false, "no colors", frame, size[0], size[1])
			check(theme.Palette{}, true, "no colors, light", frame, size[0], size[1])
		}
	}
	for _, th := range theme.BuiltIn() {
		for _, light := range []bool{false, true} {
			for _, frame := range []int{1, roadFrames + fadeFrames/2, LaunchFrames} {
				check(th.Palette(light), light, th.Name, frame, 80, 24)
			}
		}
	}
}

func TestLaunchCarIsGoneBeforeTheSceneFades(t *testing.T) {
	if _, _, ok := carPlace(float64(roadFrames-1) * LaunchInterval.Seconds()); ok {
		t.Fatal("the car should reach the horizon before the scene fades")
	}
}

func TestLaunchDrivesDownTheRoadThenShowsTheLogo(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	if start := ansi.Strip(Launch(p, false, 1, 100, 34, "Route22")); strings.TrimSpace(start) != "" {
		t.Fatalf("the scene should open from nothing:\n%s", start)
	}
	open := 1 + int(revealTime/LaunchInterval.Seconds())
	dark := ansi.Strip(Launch(p, false, open, 100, 34, "Route22"))
	if !strings.Contains(dark, "▀") || strings.Contains(dark, "╚══██╔══╝") {
		t.Fatalf("on a dark terminal the first frame should paint the road alone:\n%s", dark)
	}
	first := ansi.Strip(Launch(p, true, 2*open, 100, 34, "Route22"))
	if !strings.ContainsAny(first, "╱╲") || !strings.Contains(first, "┃") || !strings.Contains(first, "███") ||
		strings.Contains(first, "╚══██╔══╝") {
		t.Fatalf("on a light terminal the first frame should draw the road, its dashes and the sun alone:\n%s", first)
	}
	last := ansi.Strip(Launch(p, false, LaunchFrames, 100, 34, "Route22"))
	if strings.ContainsAny(last, roadGlyphs+"▀▄") || strings.ContainsAny(ansi.Strip(Launch(p, true, LaunchFrames, 100, 34, "Route22")), roadGlyphs) {
		t.Fatalf("the road should have faded out by the last frame:\n%s", last)
	}
	if !strings.Contains(last, "╚══██╔══╝") || !strings.Contains(last, "Connect. Browse. Tunnel.") {
		t.Fatalf("the last frame should show the logo and tagline:\n%s", last)
	}
	if small := ansi.Strip(Launch(p, false, LaunchFrames, 40, 12, "Route22")); !strings.Contains(small, "Route22") {
		t.Fatalf("a small screen should show the name:\n%s", small)
	}
}
