package components

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// TransferStatus is the state of a file transfer in progress. Total is 0
// while the size is unknown.
type TransferStatus struct {
	Activity    string // the animated activity icon
	Name        string
	Upload      bool
	Done, Total int64
	Elapsed     time.Duration
	Waiting     int // transfers queued behind this one
}

// TransferToast draws a transfer's progress in textWidth columns: the file,
// a bar with the percentage when the size is known, and the amount copied
// with the speed and the time left.
func TransferToast(p theme.Palette, s TransferStatus, textWidth int) string {
	textWidth = max(12, textWidth)
	verb := "Downloading "
	if s.Upload {
		verb = "Uploading "
	}
	muted := theme.Style(p.Muted)
	lines := []string{Clip(s.Activity+" "+verb+SafeLine(s.Name), textWidth)}

	done := max(0, s.Done)
	amount := filelist.Size(uint64(done))
	if s.Total > 0 {
		done = min(done, s.Total)
		lines = append(lines, transferBar(p, textWidth).ViewAs(float64(done)/float64(s.Total)))
		amount += " of " + filelist.Size(uint64(s.Total))
	}

	details := []string{amount}
	// The average speed since the start steadies after the first second.
	if s.Elapsed >= time.Second && done > 0 {
		perSecond := float64(done) / s.Elapsed.Seconds()
		details = append(details, filelist.Size(uint64(perSecond))+"/s")
		if s.Total > 0 && done < s.Total {
			left := time.Duration(float64(s.Total-done) / perSecond * float64(time.Second))
			details = append(details, Duration(left)+" left")
		}
	}
	// The count of waiting transfers ends the first line of details, leaving
	// the title to the file's name.
	queued, room := "", textWidth
	if s.Waiting > 0 {
		queued = fmt.Sprintf("+%d queued", s.Waiting)
		room -= len(queued) + 2
	}
	// When they do not fit, the speed and the time left go below the amount.
	first, rest := strings.Join(details, " · "), ""
	if ansi.StringWidth(first) > room && len(details) > 1 {
		first, rest = details[0], strings.Join(details[1:], " · ")
	}
	line := muted.Render(Clip(first, max(1, room)))
	if queued != "" {
		line = Align(line, muted.Render(queued), textWidth)
	}
	lines = append(lines, line)
	if rest != "" {
		lines = append(lines, muted.Render(Clip(rest, textWidth)))
	}

	// A fixed width keeps the toast still while the numbers change.
	for i, line := range lines {
		lines[i] = line + strings.Repeat(" ", max(0, textWidth-ansi.StringWidth(line)))
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	if p.Accent != nil {
		box = box.BorderForeground(p.Accent)
	}
	return box.Render(strings.Join(lines, "\n"))
}

// Duration writes d the short way, rounded up to the second: 7s, 3m 12s or 1h 4m.
func Duration(d time.Duration) string {
	seconds := int64((d + time.Second - 1) / time.Second)
	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dm %ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh %dm", seconds/3600, seconds%3600/60)
}

// transferBar fills from the muted color to the accent at its leading edge,
// or in the accent alone for themes that keep the terminal's own colors.
func transferBar(p theme.Palette, width int) progress.Model {
	colors := progress.WithColors(p.Accent)
	if p.Accent != nil && p.Muted != nil {
		colors = progress.WithColors(p.Muted, p.Accent)
	}
	bar := progress.New(progress.WithWidth(width), progress.WithFillCharacters('█', '░'), progress.WithScaled(true), colors)
	bar.EmptyColor = p.Muted
	return bar
}
