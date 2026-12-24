package terminal

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func lines(s *Screen) []string {
	rows := strings.Split(ansi.Strip(s.Render()), "\n")
	for i, row := range rows {
		rows[i] = strings.TrimRight(row, " ")
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

func TestScreenInterpretsOutput(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		input         string
		want          []string
	}{
		{"text", 10, 3, "hello", []string{"hello"}},
		{"newline", 10, 3, "ab\r\ncd", []string{"ab", "cd"}},
		{"wrap", 4, 3, "abcdef", []string{"abcd", "ef"}},
		{"scroll", 4, 2, "1\r\n2\r\n3", []string{"2", "3"}},
		{"clear and home", 10, 3, "xxxx\r\nyyyy\x1b[2J\x1b[1;1Hz", []string{"z"}},
		{"erase to end of line", 10, 3, "abcd\x1b[1;3H\x1b[K", []string{"ab"}},
		{"backspace", 10, 3, "abc\bX", []string{"abX"}},
		{"tab", 20, 3, "a\tb", []string{"a       b"}},
		{"wide", 10, 3, "界a", []string{"界a"}},
		{"combining", 10, 3, "é!", []string{"é!"}},
		{"alternate screen", 10, 3, "main\x1b[?1049hALT\x1b[?1049l", []string{"main"}},
		{"scroll region", 4, 3, "top\x1b[2;3r\x1b[2;1Ha\r\nb\r\nc", []string{"top", "b", "c"}},
		{"insert line", 4, 3, "a\r\nb\r\nc\x1b[2;1H\x1b[L", []string{"a", "", "b"}},
		{"delete lines", 4, 3, "a\r\nb\r\nc\x1b[1;1H\x1b[2M", []string{"c"}},
		{"reverse index at top", 4, 3, "a\r\nb\x1b[1;1H\x1bM", []string{"", "a", "b"}},
		{"scroll down", 4, 3, "a\r\nb\r\nc\x1b[2T", []string{"", "", "a"}},
		{"line drawing", 10, 3, "\x1b(0lqk\x1b(Bq", []string{"┌─┐q"}},
		{"line drawing in G1", 10, 3, "\x1b)0q\x0eq\x0fq", []string{"q─q"}},
		{"line drawing after a reset", 10, 3, "\x1b(0\x1bcq", []string{"q"}},
		{"repeat", 10, 3, "a-\x1b[4bz", []string{"a-----z"}},
		{"repeat a drawn line", 10, 3, "\x1b(0q\x1b[2b", []string{"───"}},
		{"repeat nothing", 10, 3, "\x1b[4bz", []string{"z"}},
		{"no wrap", 4, 3, "\x1b[?7labcdef\x1b[?7h", []string{"abcf"}},
		{"no wrap of a wide character", 4, 3, "\x1b[?7labc界", []string{"ab界"}},
		{"restored cursor and character set", 10, 3, "\x1b7\x1b(0q\x1b8x", []string{"x"}},
		{"control characters dropped", 10, 3, "a\x1b]0;title\x07b", []string{"ab"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := New(tt.width, tt.height, nil)
			s.Write([]byte(tt.input))
			if got := lines(s); !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestScreenAnswersCursorQueries(t *testing.T) {
	var replies []string
	s := New(10, 3, func(r string) { replies = append(replies, r) })
	s.Write([]byte("ab\x1b[6n\x1b[c\x1b[5n"))
	if want := []string{"\x1b[1;3R", "\x1b[?1;2c", "\x1b[0n"}; !slices.Equal(replies, want) {
		t.Fatalf("replies = %q, want %q", replies, want)
	}
}

func TestScreenTracksModes(t *testing.T) {
	s := New(10, 3, nil)
	s.Write([]byte("\x1b[?1h\x1b[?2004h\x1b[?25l"))
	if _, visible := s.Cursor(); !s.ApplicationCursor || !s.BracketedPaste || visible {
		t.Fatal("private modes were not applied")
	}
	s.Write([]byte("\x1bc"))
	if _, visible := s.Cursor(); s.ApplicationCursor || s.BracketedPaste || !visible {
		t.Fatal("reset did not restore the default modes")
	}
}

func BenchmarkScreenWrite(b *testing.B) {
	text := bytes.Repeat([]byte("drwxr-xr-x  2 deploy deploy 4096 Nov 27 10:00 file.txt — ok\r\n"), 1000)
	s := New(120, 40, nil)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		s.Write(text)
	}
}

func TestScreenKeepsTheWindowTitle(t *testing.T) {
	s := New(20, 3, nil)
	if s.Title() != "" {
		t.Fatalf("a new screen has title %q", s.Title())
	}
	s.Write([]byte("\x1b]0;deploy@web: ~/app\a$ "))
	if s.Title() != "deploy@web: ~/app" {
		t.Fatalf("title = %q", s.Title())
	}
	s.Write([]byte("\x1b]2;vim\x1b\\"))
	if s.Title() != "vim" {
		t.Fatalf("title = %q after OSC 2", s.Title())
	}
	// Other OSC commands, such as the clipboard, leave it alone.
	s.Write([]byte("\x1b]52;c;aGk=\a"))
	if s.Title() != "vim" {
		t.Fatalf("title = %q after OSC 52", s.Title())
	}
	s.Write([]byte("\x1b]2;a\x7fb\u0085c\a"))
	if s.Title() != "abc" {
		t.Fatalf("control characters should be dropped, title = %q", s.Title())
	}
	if lines(s)[0] != "$" {
		t.Fatalf("titles should not print, screen = %q", lines(s))
	}
}

func TestClearErasesTheHistoryWhenAsked(t *testing.T) {
	s := New(10, 2, nil)
	s.Write([]byte("1\r\n2\r\n3\r\n\x1b[H\x1b[2J"))
	if s.History() == 0 {
		t.Fatal("clearing the screen alone keeps the history")
	}
	s.Write([]byte("\x1b[3J"))
	if s.History() != 0 {
		t.Fatalf("history = %d rows", s.History())
	}
}

func TestRestoringTheCursorRestoresItsColors(t *testing.T) {
	s := New(10, 2, nil)
	s.Write([]byte("\x1b7\x1b[31m\x1b8x"))
	if cell := s.grid.CellAt(0, 0); cell.Style.Fg != nil {
		t.Fatalf("the text after ESC 8 should have the saved colors: %+v", cell.Style)
	}
}
