package components

import (
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestHeaderRuleFadesOnlyWithThemeColors(t *testing.T) {
	plain := headerRule(theme.Palette{}, 20)
	if ansi.Strip(plain) != strings.Repeat("─", 20) {
		t.Fatalf("rule = %q", ansi.Strip(plain))
	}
	p := theme.Palette{LogoMark: color.RGBA{255, 0, 0, 255}, Muted: color.RGBA{0, 0, 255, 255}}
	faded := headerRule(p, 20)
	if ansi.Strip(faded) != strings.Repeat("─", 20) || faded == plain {
		t.Fatalf("a themed rule should keep its width and gain colors: %q", faded)
	}
	if !strings.HasPrefix(faded, "\x1b[2;38;2;255;0;0m") {
		t.Fatalf("the rule should start at the logo's color: %q", faded[:40])
	}
}
