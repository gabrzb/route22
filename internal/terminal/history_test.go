package terminal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func scrolledRows(s *Screen, offset int) []string {
	rows := strings.Split(ansi.Strip(s.RenderScrolled(offset)), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return rows
}

func TestScrolledOffRowsCanBeScrolledBackTo(t *testing.T) {
	s := New(20, 5, nil)
	for i := 1; i <= 12; i++ {
		s.Write([]byte(fmt.Sprintf("line %d\r\n", i)))
	}
	// Five rows show lines 9 to 12 and the prompt row; lines 1 to 8 scrolled off.
	if s.History() != 8 || s.Pushed() != 8 {
		t.Fatalf("history = %d, pushed = %d", s.History(), s.Pushed())
	}
	if got := scrolledRows(s, 0); got[0] != "line 9" {
		t.Fatalf("live screen starts with %q", got[0])
	}
	if got := scrolledRows(s, 3); got[0] != "line 6" || got[3] != "line 9" {
		t.Fatalf("three rows back = %q", got)
	}
	if got := scrolledRows(s, 100); got[0] != "line 1" {
		t.Fatalf("scrolling past the history should stop at its start: %q", got[0])
	}
}

func TestAlternateScreenKeepsNoHistory(t *testing.T) {
	s := New(20, 5, nil)
	for i := 1; i <= 8; i++ {
		s.Write([]byte(fmt.Sprintf("shell %d\r\n", i)))
	}
	kept := s.History()
	s.Write([]byte("\x1b[?1049h"))
	for i := 1; i <= 20; i++ {
		s.Write([]byte(fmt.Sprintf("vim %d\r\n", i)))
	}
	if s.History() != 0 || s.Pushed() != kept {
		t.Fatalf("a full-screen program should neither show nor add history: %d, %d", s.History(), s.Pushed())
	}
	s.Write([]byte("\x1b[?1049l"))
	if s.History() != kept {
		t.Fatalf("leaving it should bring the shell's history back: %d", s.History())
	}
}

func TestHistoryIsBounded(t *testing.T) {
	s := New(10, 3, nil)
	for i := range HistoryLimit + 50 {
		s.Write([]byte(fmt.Sprintf("%d\r\n", i)))
	}
	if s.History() != HistoryLimit || s.Pushed() <= HistoryLimit {
		t.Fatalf("history = %d, pushed = %d", s.History(), s.Pushed())
	}
}

func TestHistoryDropsTrailingBlanksButKeepsStyledOnes(t *testing.T) {
	s := New(40, 2, nil)
	s.Write([]byte("ab\r\nab\x1b[41m  \x1b[0m\r\n\r\n"))
	if len(s.history) != 2 || len(s.history[0]) != 2 || len(s.history[1]) != 4 {
		t.Fatalf("history row widths = %d, %d", len(s.history[0]), len(s.history[1]))
	}
	if got := scrolledRows(s, 2); got[0] != "ab" || got[1] != "ab" {
		t.Fatalf("trimmed rows should still render: %q", got)
	}
}
