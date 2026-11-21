package terminal

import (
	"encoding/base64"
	"image"
	"strings"
	"testing"
)

func TestSelectionCopiesTextInReadingOrder(t *testing.T) {
	s := New(10, 3, nil)
	s.Write([]byte("hello  \r\nwide 世界\r\nlast"))
	// Selected backwards, from the end of the second row to the second column.
	sel := Selection{Start: image.Pt(8, 1), End: image.Pt(1, 0)}
	if got := s.Text(0, sel); got != "ello\nwide 世界" {
		t.Fatalf("Text = %q", got)
	}
	if !sel.Contains(0, 1) || sel.Contains(0, 0) || sel.Contains(0, 2) {
		t.Fatal("Contains should follow reading order")
	}
	if !strings.Contains(s.RenderView(0, &sel), "\x1b[7m") {
		t.Fatal("the selection should render in reverse video")
	}
}

func TestSelectionReadsTheScrolledView(t *testing.T) {
	s := New(10, 2, nil)
	s.Write([]byte("one\r\ntwo\r\nthree"))
	if got := s.Text(1, Selection{image.Pt(0, 0), image.Pt(9, 0)}); got != "one" {
		t.Fatalf("scrolled Text = %q", got)
	}
}

func TestWordAt(t *testing.T) {
	s := New(20, 1, nil)
	s.Write([]byte("cd /var/log now"))
	if got := s.Text(0, s.WordAt(0, image.Pt(5, 0))); got != "/var/log" {
		t.Fatalf("word = %q", got)
	}
	if sel := s.WordAt(0, image.Pt(2, 0)); sel.Start != sel.End {
		t.Fatal("a space selects only itself")
	}
}

func TestRemoteProgramsCanSetButNotReadTheClipboard(t *testing.T) {
	var copied []string
	s := New(10, 2, nil)
	s.Clipboard = func(text string) { copied = append(copied, text) }
	s.Write([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("yanked")) + "\x07"))
	s.Write([]byte("\x1b]52;c;?\x07"))
	s.Write([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString(make([]byte, clipboardLimit+3)) + "\x07"))
	if len(copied) != 1 || copied[0] != "yanked" {
		t.Fatalf("copied = %q", copied)
	}
}
