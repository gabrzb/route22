// Package terminal renders remote terminal output within a bounded cell grid.
package terminal

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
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
	saved                             savedCursor
	main                              image.Point
	noWrap                            bool // DECAWM off: text past the last column overwrites it
	top, bottom                       int
	wrap, hidden                      bool
	last                              rune    // the last character printed, which CSI b repeats
	drawing                           [2]bool // whether G0 and G1 hold the line-drawing set
	charset                           int     // which of them is in use
	ApplicationCursor, BracketedPaste bool
	mouse                             MouseMode // what mouse events the remote program asked for
	mouseSGR                          bool      // and whether it reads them in the SGR encoding
	reply                             func(string)
	// Clipboard receives text a remote program copies with OSC 52, such as a
	// yank in vim or tmux. Reading the clipboard is never allowed.
	Clipboard func(string)
	// history holds the rows that scrolled off the top of the main screen,
	// oldest first. pushed counts every row ever added, including dropped ones.
	history      []uv.Line
	pushed       int
	historyLimit int
	title        string
	log          io.Writer // receives rows as they scroll off, while logging
	logErr       error
}

// savedCursor is what ESC 7 saves and ESC 8 restores.
type savedCursor struct {
	position image.Point
	style    uv.Style
	drawing  [2]bool
	charset  int
}

// titleLimit is how many runes of a window title a screen keeps.
const titleLimit = 256

// HistoryLimit is how many rows a screen keeps after they scroll off, unless
// SetHistoryLimit changes it.
const HistoryLimit = 1000

func New(width, height int, reply func(string)) *Screen {
	s := &Screen{grid: uv.NewBuffer(width, height), bottom: height, parser: ansi.NewParser(), reply: reply, historyLimit: HistoryLimit}
	s.parser.SetHandler(ansi.Handler{
		Print: s.print, Execute: s.execute, HandleCsi: s.csi, HandleEsc: s.escape, HandleOsc: s.osc,
	})
	return s
}

func (s *Screen) Write(data []byte) { s.parser.Parse(data) }
func (s *Screen) Render() string    { return s.grid.Render() }

// Title is the window title the remote program last set with OSC 0 or 2, with
// control characters removed, or "" when none was set.
func (s *Screen) Title() string { return s.title }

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

func (s *Screen) saveCursor() {
	s.saved = savedCursor{s.position, s.style, s.drawing, s.charset}
}

func (s *Screen) restoreCursor() {
	s.style, s.drawing, s.charset = s.saved.style, s.saved.drawing, s.saved.charset
	s.move(s.saved.position.X, s.saved.position.Y)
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

// lineDrawing is the DEC special character set from ` to ~, with which programs
// such as dialog and mc draw boxes.
var lineDrawing = []rune("◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·")

func (s *Screen) print(r rune) {
	if !unicode.IsPrint(r) {
		return
	}
	if s.drawing[s.charset] && r >= '`' && r <= '~' {
		r = lineDrawing[r-'`']
	}
	s.last = r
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
	if s.noWrap {
		s.position.X = min(s.position.X, s.grid.Width()-width)
	} else if s.wrap || s.position.X+width > s.grid.Width() {
		s.position.X = 0
		s.linefeed()
	}
	cell := uv.Cell{Content: text, Width: width, Style: s.style}
	s.grid.SetCell(s.position.X, s.position.Y, &cell)
	s.wrap = !s.noWrap && s.position.X+width == s.grid.Width()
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
	case 0x0e, 0x0f: // shift out to G1, shift in to G0
		s.charset = int(0x0f - b)
	}
}

func (s *Screen) escape(cmd ansi.Cmd) {
	switch cmd.Intermediate() {
	case '(':
		s.drawing[0] = cmd.Final() == '0'
	case ')':
		s.drawing[1] = cmd.Final() == '0'
	}
	if cmd.Intermediate() != 0 {
		return
	}
	switch cmd.Final() {
	case '7':
		s.saveCursor()
	case '8':
		s.restoreCursor()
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
		s.mouse, s.mouseSGR = 0, false
		s.drawing, s.charset = [2]bool{}, 0
		s.noWrap, s.saved = false, savedCursor{}
		s.move(0, 0)
	}
}

func (s *Screen) osc(cmd int, data []byte) {
	if cmd == 52 {
		s.copyRequest(data)
		return
	}
	if cmd != 0 && cmd != 2 {
		return
	}
	_, text, _ := strings.Cut(string(data), ";")
	title := make([]rune, 0, min(len(text), titleLimit))
	for _, r := range text {
		if len(title) == titleLimit {
			break
		}
		if r != utf8.RuneError && !unicode.IsControl(r) {
			title = append(title, r)
		}
	}
	s.title = strings.TrimSpace(string(title))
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
			case 7:
				s.noWrap = !on
				s.wrap = s.wrap && on
			case 25:
				s.hidden = !on
			case 47, 1047, 1049:
				s.alternate(on)
			case 2004:
				s.BracketedPaste = on
			case 1000, 1002, 1003:
				s.mouse = MouseMode(0)
				if on {
					s.mouse = MouseMode(param.Param(0))
				}
			case 1006:
				s.mouseSGR = on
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
		case 3: // the history, as clear(1) asks after clearing the screen
			s.history = nil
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
	case 'b':
		if s.last != 0 {
			drawing := s.drawing
			s.drawing = [2]bool{} // last is already translated
			for range n {
				s.print(s.last)
			}
			s.drawing = drawing
		}
	case 's':
		s.saveCursor()
	case 'u':
		s.restoreCursor()
	case 'n':
		if s.reply != nil && mode == 5 {
			s.reply("\x1b[0n")
		}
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
	if n > 0 && top == 0 && s.primary == nil {
		s.keep(rows[:count])
	}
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

// keep saves rows that are about to scroll off the top of the main screen.
// The alternate screen, used by full-screen programs, keeps no history.
func (s *Screen) keep(rows []uv.Line) {
	for _, row := range rows {
		s.history = append(s.history, slices.Clone(row[:usedWidth(row)]))
		s.logRow(row)
	}
	s.pushed += len(rows)
	if extra := len(s.history) - s.historyLimit; extra > 0 {
		// Slicing off the front, instead of shifting every row on each line of
		// output, keeps a full history cheap; append later drops the old array.
		clear(s.history[:extra])
		s.history = s.history[extra:]
	}
}

// usedWidth is the length of row without its trailing blank cells. Each cell
// takes over a hundred bytes, and most rows end well before the screen does.
func usedWidth(row uv.Line) int {
	end := len(row)
	for end > 0 {
		// Cell.Equal compares colors one by one and took a third of the time spent on output.
		c := &row[end-1]
		if c.Content != " " || c.Width != 1 || !c.Style.IsZero() || !c.Link.IsZero() {
			break
		}
		end--
	}
	return end
}

// SetHistoryLimit changes how many rows the history keeps, dropping the
// oldest when it shrinks.
func (s *Screen) SetHistoryLimit(rows int) {
	s.historyLimit = max(0, rows)
	if extra := len(s.history) - s.historyLimit; extra > 0 {
		s.history = slices.Delete(s.history, 0, extra)
	}
}

// History is how many rows can be scrolled back to. It is 0 on the alternate
// screen, whose programs draw the whole screen themselves.
func (s *Screen) History() int {
	if s.primary != nil {
		return 0
	}
	return len(s.history)
}

// Pushed counts the rows that ever scrolled into the history, so a reader can
// tell how far new output moved what was on screen.
func (s *Screen) Pushed() int { return s.pushed }

// RenderScrolled renders the screen moved back by offset rows into the
// history. An offset of 0 renders the live screen.
func (s *Screen) RenderScrolled(offset int) string { return s.RenderView(offset, nil) }

// RenderView renders the screen moved back by offset rows, with the cells of
// sel, when set, in reverse video.
func (s *Screen) RenderView(offset int, sel *Selection) string {
	offset = min(max(0, offset), s.History())
	if offset == 0 && sel == nil {
		return s.Render()
	}
	width, height := s.grid.Width(), s.grid.Height()
	view := uv.NewBuffer(width, height)
	for y := range height {
		row := s.viewLine(offset, y)
		// Rows kept before a resize may be narrower or wider than the screen.
		copy(view.Lines[y], row[:min(len(row), width)])
		if sel == nil {
			continue
		}
		for x := range view.Lines[y] {
			if sel.Contains(x, y) {
				view.Lines[y][x].Style.Attrs ^= uv.AttrReverse
			}
		}
	}
	return view.Render()
}

// viewLine is row y of the screen moved back by offset rows into the history.
func (s *Screen) viewLine(offset, y int) uv.Line {
	offset = min(max(0, offset), s.History())
	if i := len(s.history) - offset + y; i < len(s.history) {
		return s.history[i]
	} else if y := i - len(s.history); y >= 0 && y < s.grid.Height() {
		return s.grid.Lines[y]
	}
	return nil
}
