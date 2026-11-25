package tui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/terminal"
)

// remoteMouse passes the mouse to the program in the terminal shown when it
// asked for it, as vim and htop do. Holding Shift keeps the mouse local, to
// select text, as in other terminals. It reports whether the event was sent.
func (m *Model) remoteMouse(msg tea.MouseMsg) bool {
	t := m.current()
	if t == nil || !t.showShell || t.shell() == nil {
		return false
	}
	pane := t.shell()
	mouse := msg.Mouse()
	if pane.screen == nil || pane.stream == nil || pane.screen.Mouse() == terminal.MouseOff ||
		pane.scroll > 0 || mouse.Mod&tea.ModShift != 0 {
		return false
	}
	cell, inside := m.terminalCell(image.Pt(mouse.X, mouse.Y))
	width, height := m.shellSize()
	cell = image.Pt(max(0, min(cell.X, width-1)), max(0, min(cell.Y, height-1)))
	e := terminal.MouseEvent{X: cell.X, Y: cell.Y, Button: mouseButton(mouse.Button),
		Alt: mouse.Mod&tea.ModAlt != 0, Ctrl: mouse.Mod&tea.ModCtrl != 0}
	switch msg.(type) {
	case tea.MouseClickMsg:
		if !inside {
			return false
		}
		m.focus, m.mouseHeld = shellFocus, e.Button+1
	case tea.MouseReleaseMsg:
		if m.mouseHeld == 0 {
			return false
		}
		e.Button, e.Release, m.mouseHeld = m.mouseHeld-1, true, 0
	case tea.MouseMotionMsg:
		e.Motion, e.Button = true, terminal.ButtonNone
		if m.mouseHeld > 0 {
			e.Button = m.mouseHeld - 1
		}
	case tea.MouseWheelMsg:
		if !inside {
			return false
		}
	}
	if text := pane.screen.EncodeMouse(e); text != "" {
		_ = pane.stream.Send(text)
	}
	return true
}

func mouseButton(b tea.MouseButton) int {
	switch b {
	case tea.MouseMiddle:
		return terminal.ButtonMiddle
	case tea.MouseRight:
		return terminal.ButtonRight
	case tea.MouseWheelUp:
		return terminal.ButtonWheelUp
	case tea.MouseWheelDown:
		return terminal.ButtonWheelDown
	case tea.MouseLeft:
		return terminal.ButtonLeft
	}
	return terminal.ButtonNone
}

// toggleLog starts or stops writing the terminal to a file in the logs folder.
func (m *Model) toggleLog(t *tab, pane *shellPane) {
	if pane.log != nil {
		path := pane.log.Name()
		if err := stopLog(pane); err != nil {
			t.report("", fmt.Errorf("the log %s may be incomplete: %w", path, err))
			return
		}
		t.report("Log saved to "+path, nil)
		return
	}
	if m.store == nil || m.store.LogsDir() == "" {
		t.report("", errors.New("logs need the settings folder"))
		return
	}
	dir := m.store.LogsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.report("", err)
		return
	}
	name := logName(t.name) + "-" + time.Now().Format("20060102-150405") + ".log"
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.report("", err)
		return
	}
	pane.log = file
	_ = pane.screen.SetLog(file)
	t.report("Logging to "+file.Name(), nil)
}

// stopLog writes what is left on screen and closes the pane's log.
func stopLog(pane *shellPane) error {
	if pane.log == nil {
		return nil
	}
	var err error
	if pane.screen != nil {
		err = errors.Join(pane.screen.LogErr(), pane.screen.SetLog(nil))
	}
	err = errors.Join(err, pane.log.Close())
	pane.log = nil
	return err
}

// logName keeps the letters, digits, dots and dashes of a session's name.
func logName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '-'
	}, name)
	if name = strings.Trim(name, "-."); name == "" {
		return "terminal"
	}
	return name
}

// broadcastTargets are the terminals typing reaches: every open terminal of
// every connected session while broadcasting, or only the one shown.
func (m *Model) broadcastTargets() []*shellPane {
	if !m.broadcast {
		return []*shellPane{m.current().shell()}
	}
	var panes []*shellPane
	for _, t := range m.tabs {
		if t.conn == nil {
			continue
		}
		for _, pane := range t.shells {
			if pane.stream != nil {
				panes = append(panes, pane)
			}
		}
	}
	return panes
}

// runStartup types the profile's startup command into the first terminal a
// connection opens.
func (t *tab) runStartup(stream *remote.Shell) {
	if t.startup {
		t.startup = false
		_ = stream.Send(t.profile.Command + "\r")
	}
}
