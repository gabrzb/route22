package tui

import (
	"image"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
)

func TestDraggingInTheTerminalCopiesTheText(t *testing.T) {
	session := &tab{conn: new(remote.Connection), showShell: true}
	m := &Model{width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	screen.Write([]byte("deploy$ uptime"))
	pane := &shellPane{screen: screen}
	session.shells = []*shellPane{pane}
	origin := m.layout().main.Min.Add(image.Pt(2, components.TerminalTabBarHeight))
	at := func(x int) tea.Mouse { return tea.Mouse{X: origin.X + x, Y: origin.Y, Button: tea.MouseLeft} }

	m.Update(tea.MouseClickMsg(at(8)))
	m.Update(tea.MouseMotionMsg(at(13)))
	if pane.selection == nil || screen.Text(0, *pane.selection) != "uptime" {
		t.Fatalf("selection = %+v", pane.selection)
	}
	_, cmd := m.Update(tea.MouseReleaseMsg(at(13)))
	if cmd == nil || m.settingsNotice.text != "Copied 6 characters" {
		t.Fatalf("releasing should copy, notice = %q", m.settingsNotice.text)
	}

	// A double click selects the word.
	m.Update(tea.MouseClickMsg(at(2)))
	m.Update(tea.MouseReleaseMsg(at(2)))
	m.Update(tea.MouseClickMsg(at(2)))
	if pane.selection == nil || screen.Text(0, *pane.selection) != "deploy$" {
		t.Fatalf("double click selection = %+v", pane.selection)
	}

	m.lastClick = m.lastClick.Add(-doubleClick) // a later, single click
	m.Update(tea.MouseClickMsg(at(5)))
	m.Update(tea.MouseReleaseMsg(at(5)))
	if pane.selection != nil {
		t.Fatal("a click without dragging should clear the selection")
	}
}

func TestRemoteCopyReachesTheLocalClipboard(t *testing.T) {
	session := &tab{conn: new(remote.Connection), generation: 1}
	m := &Model{width: 96, height: 24, tabs: []*tab{session}}
	pane := &shellPane{screen: terminal.New(20, 5, nil)}
	pane.screen.Clipboard = func(text string) { pane.copied = text }
	session.shells = []*shellPane{pane}
	cmd := m.updateShell(shellOutput{id: 1, pane: pane, data: []byte("\x1b]52;c;aGk=\x07")})
	if cmd == nil || pane.copied != "" {
		t.Fatal("text copied by a remote program should be sent to the clipboard")
	}
}

func TestScrollingWhileDraggingDoesNotCrash(t *testing.T) {
	session := &tab{conn: new(remote.Connection), showShell: true}
	m := &Model{width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	for range 3 * h {
		screen.Write([]byte("line\r\n"))
	}
	pane := &shellPane{screen: screen}
	session.shells = []*shellPane{pane}
	origin := m.layout().main.Min.Add(image.Pt(2, components.TerminalTabBarHeight))
	at := func(y int) tea.Mouse { return tea.Mouse{X: origin.X + 2, Y: origin.Y + y, Button: tea.MouseLeft} }

	m.Update(tea.MouseClickMsg(at(5)))
	m.Update(tea.MouseMotionMsg(at(0)))
	m.Update(tea.MouseWheelMsg(tea.Mouse{X: origin.X + 2, Y: origin.Y, Button: tea.MouseWheelUp}))
	m.Update(tea.MouseMotionMsg(at(-1)))
	m.Update(tea.MouseReleaseMsg(at(-1)))
	if pane.selection != nil || pane.selecting {
		t.Fatalf("scrolling should end the selection, selection = %+v, selecting = %v", pane.selection, pane.selecting)
	}
}
