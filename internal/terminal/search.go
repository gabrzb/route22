package terminal

import (
	"image"
	"strings"
	"unicode"
)

// Match is text found by Search: its row, counted from the oldest row of the
// history through the screen, and the columns it takes, both included.
type Match struct{ Row, Start, End int }

// Rows is how many rows Search looks through: the history, then the screen.
func (s *Screen) Rows() int { return s.History() + s.grid.Height() }

// row is the text of each cell of row i, "" for the second column of a wide character.
func (s *Screen) row(i int) []string {
	cells := s.grid.Lines[max(0, i-s.History())]
	if i < s.History() {
		cells = s.history[len(s.history)-s.History()+i]
	}
	line := make([]string, len(cells))
	for x, cell := range cells {
		if cell.Width != 0 || cell.Content != "" {
			line[x] = cellText(cell)
		}
	}
	return line
}

// Search finds query, ignoring case, in the rows before from when backward is
// set, from the newest, or after it otherwise. Rows are searched one by one,
// so a match never spans two rows.
func (s *Screen) Search(query string, from int, backward bool) (Match, bool) {
	query = strings.ToLower(query)
	if query == "" {
		return Match{}, false
	}
	step := 1
	if backward {
		step = -1
	}
	for i := from + step; i >= 0 && i < s.Rows(); i += step {
		cells := s.row(i)
		// Columns of each byte of the row's text, to map a match back to cells.
		var text strings.Builder
		var column []int
		for x, c := range cells {
			if c == "" {
				continue
			}
			lower := strings.Map(unicode.ToLower, c)
			text.WriteString(lower)
			for range len(lower) {
				column = append(column, x)
			}
		}
		find := strings.Index
		if backward {
			find = strings.LastIndex
		}
		if at := find(text.String(), query); at >= 0 {
			return Match{Row: i, Start: column[at], End: column[at+len(query)-1]}, true
		}
	}
	return Match{}, false
}

// Reveal returns the scroll offset that shows the match, at the top of the
// view when it is in the history, and its selection in that view.
func (s *Screen) Reveal(m Match) (offset int, sel Selection) {
	offset = max(0, s.History()-m.Row)
	y := m.Row - (s.History() - offset)
	return offset, Selection{Start: image.Pt(m.Start, y), End: image.Pt(m.End, y)}
}
