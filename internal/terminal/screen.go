// Package terminal renders remote terminal output within a bounded cell grid.
package terminal

import (
	"fmt"
	"image"
	"slices"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Screen is updated by the TUI event loop. Only cell content and styles are
// rendered, so remote control sequences never reach the outer terminal.
type Screen struct {
	grid, primary                     *uv.Buffer
	parser                            *ansi.Parser
	style                             uv.Style
	position                          image.Point
	saved, main                       image.Point
	top, bottom                       int
	wrap, hidden                      bool
	ApplicationCursor, BracketedPaste bool
	reply                             func(string)
}

func New(width, height int, reply func(string)) *Screen {
	s := &Screen{grid: uv.NewBuffer(width, height), bottom: height, parser: ansi.NewParser(), reply: reply}
	s.parser.SetHandler(ansi.Handler{
		Print: s.print, Execute: s.execute, HandleCsi: s.csi, HandleEsc: s.escape,
	})
	return s
}

func (s *Screen) Write(data []byte) { s.parser.Parse(data) }
func (s *Screen) Render() string    { return s.grid.Render() }

func (s *Screen) Cursor() (image.Point, bool) { return s.position, !s.hidden }

func (s *Screen) Resize(width, height int) {
	s.grid.Resize(width, height)
	if s.primary != nil {
		s.primary.Resize(width, height)
	}
	s.top, s.bottom = 0, height
	s.move(s.position.X, s.position.Y)
}

func (s *Screen) move(x, y int) {
	s.position = image.Pt(max(0, min(x, s.grid.Width()-1)), max(0, min(y, s.grid.Height()-1)))
	s.wrap = false
}

func (s *Screen) linefeed() {
	if s.position.Y == s.bottom-1 {
		s.scroll(s.top, 1)
	} else {
		s.move(s.position.X, s.position.Y+1)
	}
	s.wrap = false
}

// ascii holds one-byte strings, so printing ASCII neither allocates nor measures graphemes.
var ascii = func() (table [utf8.RuneSelf]string) {
	for i := range table {
		table[i] = string(rune(i))
	}
	return table
}()

func (s *Screen) print(r rune) {
	if !unicode.IsPrint(r) {
		return
	}
	text, width := "", 1
	if r < utf8.RuneSelf {
		text = ascii[r]
	} else {
		text = string(r)
		width = ansi.StringWidth(text)
	}
	if width == 0 {
		x := s.position.X - 1
		if s.wrap {
			x = s.position.X
		}
		if cell := s.grid.CellAt(x, s.position.Y); cell != nil && cell.Width == 0 {
			x--
		}
		if cell := s.grid.CellAt(x, s.position.Y); cell != nil && len(cell.Content) < 128 {
			cell.Content += text
		}
		return
	}
	if width > s.grid.Width() {
		return
	}
	if s.wrap || s.position.X+width > s.grid.Width() {
		s.position.X = 0
		s.linefeed()
	}
	cell := uv.Cell{Content: text, Width: width, Style: s.style}
	s.grid.SetCell(s.position.X, s.position.Y, &cell)
	s.wrap = s.position.X+width == s.grid.Width()
	s.position.X = min(s.position.X+width, s.grid.Width()-1)
}

func (s *Screen) execute(b byte) {
	x, y := s.position.X, s.position.Y
	switch b {
	case '\r':
		s.move(0, y)
	case '\n', '\v', '\f':
		s.linefeed()
	case '\b':
		s.move(x-1, y)
	case '\t':
		s.move((x/8+1)*8, y)
	}
}

func (s *Screen) escape(cmd ansi.Cmd) {
	if cmd.Intermediate() != 0 {
		return
	}
	switch cmd.Final() {
	case '7':
		s.saved = s.position
	case '8':
		s.move(s.saved.X, s.saved.Y)
	case 'D':
		s.linefeed()
	case 'E':
		s.position.X = 0
		s.linefeed()
	case 'M':
		if s.position.Y == s.top {
			s.scroll(s.top, -1)
		} else {
			s.move(s.position.X, s.position.Y-1)
		}
	case 'c':
		s.alternate(false)
		s.grid.Clear()
		s.style = uv.Style{}
		s.top, s.bottom = 0, s.grid.Height()
		s.ApplicationCursor, s.BracketedPaste, s.hidden = false, false, false
		s.move(0, 0)
	}
}

func (s *Screen) alternate(enabled bool) {
	if enabled && s.primary == nil {
		s.primary, s.main = s.grid, s.position
		s.grid = uv.NewBuffer(s.grid.Width(), s.grid.Height())
		s.move(0, 0)
	} else if !enabled && s.primary != nil {
		s.grid, s.primary = s.primary, nil
		s.move(s.main.X, s.main.Y)
	} else {
		return
	}
	s.top, s.bottom = 0, s.grid.Height()
}

func (s *Screen) csi(cmd ansi.Cmd, params ansi.Params) {
	if cmd.Intermediate() != 0 {
		return
	}
	if cmd.Prefix() == '?' && (cmd.Final() == 'h' || cmd.Final() == 'l') {
		on := cmd.Final() == 'h'
		for _, param := range params {
			switch param.Param(0) {
			case 1:
				s.ApplicationCursor = on
			case 25:
				s.hidden = !on
			case 47, 1047, 1049:
				s.alternate(on)
			case 2004:
				s.BracketedPaste = on
			}
		}
		return
	}
	if cmd.Prefix() != 0 {
		return
	}
	position := func(i, fallback int) int {
		n, _, _ := params.Param(i, fallback)
		if n <= 0 {
			return fallback
		}
		return min(n, max(s.grid.Width(), s.grid.Height()))
	}
	mode, _, _ := params.Param(0, 0)
	x, y := s.position.X, s.position.Y
	w, h := s.grid.Width(), s.grid.Height()
	n := position(0, 1)
	switch cmd.Final() {
	case 'A':
		s.move(x, y-n)
	case 'B', 'e':
		s.move(x, y+n)
	case 'C', 'a':
		s.move(x+n, y)
	case 'D':
		s.move(x-n, y)
	case 'E':
		s.move(0, y+n)
	case 'F':
		s.move(0, y-n)
	case 'G', '`':
		s.move(n-1, y)
	case 'd':
		s.move(x, n-1)
	case 'H', 'f':
		s.move(position(1, 1)-1, n-1)
	case 'J':
		switch mode {
		case 0:
			s.grid.ClearArea(uv.Rect(x, y, w-x, 1))
			s.grid.ClearArea(uv.Rect(0, y+1, w, h-y-1))
		case 1:
			s.grid.ClearArea(uv.Rect(0, 0, w, y))
			s.grid.ClearArea(uv.Rect(0, y, x+1, 1))
		case 2:
			s.grid.Clear()
		}
	case 'K':
		switch mode {
		case 0:
			s.grid.ClearArea(uv.Rect(x, y, w-x, 1))
		case 1:
			s.grid.ClearArea(uv.Rect(0, y, x+1, 1))
		case 2:
			s.grid.ClearArea(uv.Rect(0, y, w, 1))
		}
	case 'm':
		uv.ReadStyle(params, &s.style)
	case 'r':
		bottom := min(h, position(1, h))
		if n < bottom {
			s.top, s.bottom = n-1, bottom
			s.move(0, 0)
		}
	case 'L':
		s.scroll(y, -n)
	case 'M':
		s.scroll(y, n)
	case 'S':
		s.scroll(s.top, n)
	case 'T':
		s.scroll(s.top, -n)
	case '@':
		s.grid.InsertCell(x, y, n, nil)
	case 'P':
		s.grid.DeleteCell(x, y, n, nil)
	case 'X':
		s.grid.ClearArea(uv.Rect(x, y, min(n, w-x), 1))
	case 's':
		s.saved = s.position
	case 'u':
		s.move(s.saved.X, s.saved.Y)
	case 'n':
		if s.reply != nil && mode == 6 {
			s.reply(fmt.Sprintf("\x1b[%d;%dR", y+1, x+1))
		}
	case 'c':
		if s.reply != nil {
			s.reply("\x1b[?1;2c")
		}
	}
}

// scroll moves the rows from top to the bottom margin up by n, or down when n
// is negative, and blanks the rows it uncovers. Rotating whole rows keeps a
// scroll proportional to the width instead of the whole region.
func (s *Screen) scroll(top, n int) {
	if top < s.top || top >= s.bottom || n == 0 {
		return
	}
	rows := s.grid.Lines[top:s.bottom]
	count := min(max(n, -n), len(rows))
	shift := count
	if n < 0 {
		shift = len(rows) - count
	}
	slices.Reverse(rows[:shift])
	slices.Reverse(rows[shift:])
	slices.Reverse(rows)
	blank := rows[len(rows)-count:]
	if n < 0 {
		blank = rows[:count]
	}
	for _, row := range blank {
		for x := range row {
			row[x] = uv.EmptyCell
		}
	}
}
