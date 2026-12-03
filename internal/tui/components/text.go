// Package components draws the pieces of the interface: panels, lists, the
// sidebar, file panes, dialogs, the footer, toasts and the launch animation.
//
// Components receive plain data and the theme palette and return rendered
// strings or layers. They never import the tui package, which owns the state
// and decides what each component shows.
package components

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Clip truncates s to width columns, ending with an ellipsis when it is cut.
func Clip(s string, width int) string { return ansi.Truncate(s, max(1, width), "…") }

// WrapMessage wraps a message to width in at most maxLines, ending with "…"
// when it is longer.
func WrapMessage(text string, width, maxLines int) []string {
	width = max(1, width)
	// Errors of commands and servers can span lines: they read as one sentence.
	text = strings.Join(strings.Fields(text), " ")
	// Long paths break after a slash rather than leaving a word alone on a line.
	lines := strings.Split(ansi.Wrap(SafeLine(text), width, `/\`), "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = Clip(lines[maxLines-1]+" …", width)
	}
	return lines
}

// PathLine keeps the end of a path, which is the part that identifies it.
func PathLine(s string, width int) string {
	if length := ansi.StringWidth(s); length > width {
		return ansi.TruncateLeft(s, length-width+1, "…")
	}
	return s
}

// Align places right at the end of a line of the given width, clipping left
// so at least one space separates them.
func Align(left, right string, width int) string {
	left = Clip(left, width-ansi.StringWidth(right)-1)
	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}

// SafeLine replaces control and bidirectional formatting characters, so text
// from servers and file names cannot move the cursor or reorder the screen.
func SafeLine(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 32, r >= 127 && r <= 159:
			return '�'
		case r == 0x061c, r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return '�'
		default:
			return r
		}
	}, s)
}

// SafePreview applies SafeLine to each line of a text file and expands tabs.
func SafePreview(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = SafeLine(strings.ReplaceAll(line, "\t", "    "))
	}
	return strings.Join(lines, "\n")
}
