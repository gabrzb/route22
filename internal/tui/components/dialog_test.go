package components

import (
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestCancelButtonIsRedInEveryTheme(t *testing.T) {
	for i := range theme.Count() {
		th := theme.Get(i)
		p := th.Palette(false)
		for _, focused := range []bool{false, true} {
			cancel := Button(p, ButtonCancel, "Cancel", focused).GetContent()
			submit := Button(p, ButtonSubmit, "Connect", focused).GetContent()
			red := theme.Style(p.Error).Render("x")
			code := red[:strings.Index(red, "x")]
			if code == "" || !strings.Contains(cancel, code) || strings.Contains(submit, code) {
				t.Fatalf("theme %q focused=%v: only Cancel should be red", th.Name, focused)
			}
		}
	}
}
