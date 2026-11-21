package terminal

import (
	"encoding/base64"
	"image"
	"strings"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
)

// Selection is a span of cells of a view, from Start to End in reading order,
// both included. Points are in view coordinates: column, then row.
type Selection struct{ Start, End image.Point }

// ordered returns the ends of the selection in reading order.
func (sel Selection) ordered() (first, last image.Point) {
	if sel.End.Y < sel.Start.Y || sel.End.Y == sel.Start.Y && sel.End.X < sel.Start.X {
		return sel.End, sel.Start
	}
	return sel.Start, sel.End
}

// Contains reports whether the cell at x, y is selected.
func (sel Selection) Contains(x, y int) bool {
	first, last := sel.ordered()
	switch {
	case y < first.Y || y > last.Y:
		return false
	case y == first.Y && x < first.X:
		return false
	case y == last.Y && x > last.X:
		return false
	}
	return true
}

// Text returns the selected text of the view moved back by offset rows. Rows
// end in a newline and lose their trailing spaces, as terminals copy them.
func (s *Screen) Text(offset int, sel Selection) string {
	first, last := sel.ordered()
	var rows []string
	for y := first.Y; y <= last.Y; y++ {
		var b strings.Builder
		for x, cell := range s.viewLine(offset, y) {
			if cell.Width == 0 && cell.Content == "" {
				continue // the second column of a wide character
			}
			if sel.Contains(x, y) {
				b.WriteString(cellText(cell))
			}
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return strings.Join(rows, "\n")
}

func cellText(cell uv.Cell) string {
	if cell.Content == "" {
		return " "
	}
	return cell.Content
}

// WordAt selects the word under p: the run of characters that are not spaces
// around it, or the single cell when p is on a space.
func (s *Screen) WordAt(offset int, p image.Point) Selection {
	row := s.viewLine(offset, p.Y)
	inWord := func(x int) bool {
		if x < 0 || x >= len(row) {
			return false
		}
		text := cellText(row[x])
		return text != " " && !strings.ContainsFunc(text, unicode.IsSpace)
	}
	if !inWord(p.X) {
		return Selection{p, p}
	}
	start, end := p.X, p.X
	for inWord(start - 1) {
		start--
	}
	for inWord(end + 1) {
		end++
	}
	return Selection{image.Pt(start, p.Y), image.Pt(end, p.Y)}
}

// clipboardLimit is the most text a remote program may copy at once.
const clipboardLimit = 64 << 10

// copyRequest handles OSC 52, "52;<targets>;<base64>", which sets the
// clipboard. A "?" asks to read it, which is refused so remote programs cannot
// see what was copied.
func (s *Screen) copyRequest(data []byte) {
	parts := strings.SplitN(string(data), ";", 3)
	if len(parts) != 3 {
		return
	}
	payload := parts[2]
	if s.Clipboard == nil || payload == "?" || base64.StdEncoding.DecodedLen(len(payload)) > clipboardLimit {
		return
	}
	text, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return
	}
	s.Clipboard(string(text))
}
