package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestCancelButtonIsRedInEveryTheme(t *testing.T) {
	for _, th := range theme.BuiltIn() {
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

func TestWrapMessageStaysInsideItsWidth(t *testing.T) {
	text := "open /home/user/a-very-long-directory-name/with-more/file.txt:\npermission denied by the server after a long explanation"
	lines := WrapMessage(text, 20, 3)
	if len(lines) != 3 || !strings.HasSuffix(lines[2], "…") {
		t.Fatalf("a long message should end with … on its last line: %q", lines)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > 20 || strings.Contains(line, "�") {
			t.Fatalf("line %q is wider than 20 or shows a control character", line)
		}
	}
	if got := WrapMessage("short", 20, 3); len(got) != 1 || got[0] != "short" {
		t.Fatalf("a short message should stay as it is: %q", got)
	}
}
