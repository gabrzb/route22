package tui

import "testing"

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
