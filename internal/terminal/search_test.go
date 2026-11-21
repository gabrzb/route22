package terminal

import (
	"image"
	"testing"
)

func TestSearchFindsTextInTheHistoryAndOnScreen(t *testing.T) {
	s := New(20, 2, nil)
	s.Write([]byte("Error one\r\nfine\r\nan ERROR 世界\r\nlast"))
	// Rows: "Error one" and "fine" in the history, then the screen.
	m, ok := s.Search("error", s.Rows(), true)
	if !ok || m.Row != 2 || m.Start != 3 || m.End != 7 {
		t.Fatalf("newest match = %+v, %v", m, ok)
	}
	m, ok = s.Search("error", m.Row, true)
	if !ok || m.Row != 0 || m.Start != 0 {
		t.Fatalf("older match = %+v, %v", m, ok)
	}
	if _, ok := s.Search("error", m.Row, true); ok {
		t.Fatal("nothing is older than the first row")
	}
	if m, ok := s.Search("世界", -1, false); !ok || m.Row != 2 || m.Start != 9 || m.End != 11 {
		t.Fatalf("wide match = %+v, %v", m, ok)
	}
	offset, sel := s.Reveal(Match{Row: 0, Start: 0, End: 4})
	if offset != 2 || sel != (Selection{image.Pt(0, 0), image.Pt(4, 0)}) || s.Text(offset, sel) != "Error" {
		t.Fatalf("Reveal = %d, %+v", offset, sel)
	}
}

func TestHistoryLimitCanChange(t *testing.T) {
	s := New(10, 1, nil)
	for range 20 {
		s.Write([]byte("x\r\n"))
	}
	s.SetHistoryLimit(5)
	if s.History() != 5 {
		t.Fatalf("History = %d", s.History())
	}
}
