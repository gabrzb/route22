package terminal

import (
	"io"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// SetLog writes to w, as plain text, every row that scrolls off the main
// screen from now on. SetLog(nil) stops, first writing the rows still on the
// main screen, so the log ends where the terminal does. Full-screen programs
// draw on the alternate screen, which is not logged, as it has no rows that
// scroll off.
func (s *Screen) SetLog(w io.Writer) error {
	var err error
	if w == nil && s.log != nil && s.logErr == nil {
		main := s.grid
		if s.primary != nil {
			main = s.primary
		}
		rows := make([]string, len(main.Lines))
		for i, row := range main.Lines {
			rows[i] = rowText(row)
		}
		if text := strings.TrimRight(strings.Join(rows, "\n"), "\n "); text != "" {
			_, err = io.WriteString(s.log, text+"\n")
		}
	}
	s.log, s.logErr = w, nil
	return err
}

// LogErr is the error that stopped the log, if writing failed.
func (s *Screen) LogErr() error { return s.logErr }

func (s *Screen) logRow(row uv.Line) {
	if s.log == nil || s.logErr != nil {
		return
	}
	_, s.logErr = io.WriteString(s.log, rowText(row)+"\n")
}

// rowText is a row as text, without the trailing spaces.
func rowText(row uv.Line) string {
	var b strings.Builder
	for _, cell := range row {
		if cell.Width != 0 || cell.Content != "" {
			b.WriteString(cellText(cell))
		}
	}
	return strings.TrimRight(b.String(), " ")
}
