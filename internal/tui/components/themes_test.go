package components

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestThemeListPreviewsTheSelectedTheme(t *testing.T) {
	var items []ThemeItem
	for _, th := range theme.BuiltIn() {
		items = append(items, ThemeItem{Name: th.Name, Description: th.Description, Palette: th.Palette(false)})
	}
	p := items[0].Palette
	ocean := items[1].Palette

	wide := ThemeList(p, image.Rect(0, 0, 90, 24), items, 1, nil)
	plain := ansi.Strip(wide)
	if !strings.Contains(plain, "Teal accents") || !strings.Contains(plain, "Open SSH terminal") || !strings.Contains(plain, "[ Cancel ]") {
		t.Fatalf("a wide manager should show the preview card:\n%s", plain)
	}
	if !strings.Contains(wide, swatches(ocean)) || !strings.Contains(wide, theme.Style(ocean.Connected).Render("●")) {
		t.Fatal("the rows and the card should show the themes' own colors")
	}
	for _, line := range strings.Split(plain, "\n") {
		if ansi.StringWidth(line) != 90 {
			t.Fatalf("every row should be 90 columns wide: %q", line)
		}
	}

	narrow := ansi.Strip(ThemeList(p, image.Rect(0, 0, 60, 24), items, 1, nil))
	if strings.Contains(narrow, "Open SSH terminal") || !strings.Contains(narrow, "Teal accents") {
		t.Fatalf("a narrow manager should drop the card and keep the description:\n%s", narrow)
	}
}
