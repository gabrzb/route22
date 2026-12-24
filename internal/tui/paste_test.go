package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPastedTextCannotEndTheBracketedPaste(t *testing.T) {
	// Removing the inner end marker alone would leave another one.
	got := pastedText("ls\x1b[20\x1b[201~1~\r\nrm\n", true)
	if want := "\x1b[200~ls[20[201~1~\rrm\r\x1b[201~"; got != want {
		t.Fatalf("paste = %q, want %q", got, want)
	}
	if got := pastedText("a\nb", false); got != "a\rb" {
		t.Fatalf("paste = %q", got)
	}
}

func TestPastingLinesThatRunAtOnceAsksFirst(t *testing.T) {
	m, _, pane := shellModel(t)
	m.Update(tea.PasteMsg{Content: "uptime"})
	if m.form != nil {
		t.Fatal("text without line breaks runs nothing, so it needs no question")
	}
	m.Update(tea.PasteMsg{Content: "cd /srv\rrm -r old\r"})
	if m.form == nil || !strings.Contains(m.form.Title, "2 lines") || !m.form.CancelFocused() {
		t.Fatalf("form = %+v", m.form)
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "rm -r old") {
		t.Fatalf("the question should show the text:\n%s", view)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	pane.screen.Write([]byte("\x1b[?2004h"))
	m.Update(tea.PasteMsg{Content: "cd /srv\nrm -r old\n"})
	if m.form != nil {
		t.Fatal("with bracketed paste, the shell waits for Enter")
	}
}
