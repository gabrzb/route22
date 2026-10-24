package theme

import "testing"

func TestIndexFindsSavedThemeAndLegacyNames(t *testing.T) {
	for _, name := range []string{"Amber", "Âmbar"} {
		if got := Index(name); All[got].Name != "Amber" {
			t.Fatalf("Index(%s) = %d, want Amber", name, got)
		}
	}
	if got := Index("removed"); got != 0 {
		t.Fatalf("an unknown theme should fall back to %q, got %d", All[0].Name, got)
	}
}

func TestPaletteFollowsTerminalBackground(t *testing.T) {
	none := All[0].Palette(false)
	if All[0].Colored() || none.Accent != nil || none.Muted != nil || none.Error == nil {
		t.Fatalf("without a theme only errors should be colored: %+v", none)
	}
	for _, theme := range All[1:] {
		dark, light := theme.Palette(false), theme.Palette(true)
		if !theme.Colored() || dark.Accent == nil || dark.Accent == light.Accent {
			t.Fatalf("%s should pick an accent for each background", theme.Name)
		}
	}
}
