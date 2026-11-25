package terminal

import (
	"strings"
	"testing"
)

func TestMouseEncodingFollowsWhatTheProgramAsked(t *testing.T) {
	s := New(80, 24, nil)
	click := MouseEvent{X: 9, Y: 4, Button: ButtonLeft}
	if s.EncodeMouse(click) != "" {
		t.Fatal("no mouse events before the program asks")
	}
	s.Write([]byte("\x1b[?1000h"))
	if got := s.EncodeMouse(click); got != "\x1b[M *%" {
		t.Fatalf("X10 click = %q", got)
	}
	if got := s.EncodeMouse(MouseEvent{X: 9, Y: 4, Button: ButtonLeft, Release: true}); got != "\x1b[M#*%" {
		t.Fatalf("X10 release = %q", got)
	}
	if s.EncodeMouse(MouseEvent{X: 1, Y: 1, Button: ButtonLeft, Motion: true}) != "" {
		t.Fatal("mode 1000 reports no motion")
	}
	s.Write([]byte("\x1b[?1002h\x1b[?1006h"))
	if got := s.EncodeMouse(MouseEvent{X: 0, Y: 0, Button: ButtonLeft, Motion: true, Ctrl: true}); got != "\x1b[<48;1;1M" {
		t.Fatalf("SGR drag = %q", got)
	}
	if got := s.EncodeMouse(MouseEvent{X: 300, Y: 2, Button: ButtonRight, Release: true}); got != "\x1b[<2;301;3m" {
		t.Fatalf("SGR release = %q", got)
	}
	if s.EncodeMouse(MouseEvent{Button: ButtonNone, Motion: true}) != "" {
		t.Fatal("mode 1002 reports motion only with a button down")
	}
	s.Write([]byte("\x1b[?1003h"))
	if s.EncodeMouse(MouseEvent{Button: ButtonNone, Motion: true}) == "" {
		t.Fatal("mode 1003 reports every motion")
	}
	s.Write([]byte("\x1b[?1003l"))
	if s.Mouse() != MouseOff {
		t.Fatal("turning the mode off stops tracking")
	}
}

func TestLogKeepsPlainTextOfTheMainScreen(t *testing.T) {
	s := New(20, 2, nil)
	s.Write([]byte("before\r\n"))
	var log strings.Builder
	if err := s.SetLog(&log); err != nil {
		t.Fatal(err)
	}
	s.Write([]byte("\x1b[31mred\x1b[0m line\r\nsecond\r\n"))
	s.Write([]byte("\x1b[?1049hfull screen\x1b[?1049l"))
	s.Write([]byte("last"))
	if err := s.SetLog(nil); err != nil {
		t.Fatal(err)
	}
	if got := log.String(); got != "before\nred line\nsecond\nlast\n" {
		t.Fatalf("log = %q", got)
	}
}
