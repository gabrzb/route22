package theme

import "testing"

func TestIndexFindsSavedThemeAndLegacyNames(t *testing.T) {
	for _, name := range []string{"Amber", "Âmbar"} {
		if got := Index(name); Get(got).Name != "Amber" {
			t.Fatalf("Index(%s) = %d, want Amber", name, got)
		}
	}
	if got := Index("removed"); got != 0 {
		t.Fatalf("an unknown theme should fall back to %q, got %d", Get(0).Name, got)
	}
}

func TestPaletteFollowsTerminalBackground(t *testing.T) {
	none := Get(0).Palette(false)
	if Get(0).Colored() || none.Accent != nil || none.Muted != nil || none.Error == nil {
		t.Fatalf("without a theme only errors should be colored: %+v", none)
	}
	for i := 1; i < Count(); i++ {
		theme := Get(i)
		dark, light := theme.Palette(false), theme.Palette(true)
		if !theme.Colored() || dark.Accent == nil || dark.Accent == light.Accent {
			t.Fatalf("%s should pick an accent for each background", theme.Name)
		}
	}
}
