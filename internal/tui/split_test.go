package tui

import (
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
)

func TestSplitShowsTwoTerminalsSideBySide(t *testing.T) {
	session := &tab{conn: new(remote.Connection), showShell: true, generation: 1}
	m := &Model{width: 120, height: 30, focus: shellFocus, tabs: []*tab{session}}
	fullWidth, _ := m.shellSize()
	panes := []*shellPane{{screen: terminal.New(fullWidth, 5, nil)}, {screen: terminal.New(fullWidth, 5, nil)}}
	panes[0].screen.Write([]byte("left side"))
	panes[1].screen.Write([]byte("right side"))
	session.shells = panes

	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: '|', Text: "|"}))
	if !m.splitShown(session) || session.other != 1 {
		t.Fatal("Ctrl+] | should show the next terminal beside the active one")
	}
	half, _ := m.shellSize()
	if w, _ := m.sizeFor(session, panes[1]); half >= fullWidth || w != half {
		t.Fatalf("each side should get half the width: %d and %d of %d", half, w, fullWidth)
	}
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "left side") || !strings.Contains(view, "right side") {
		t.Fatalf("both terminals should show:\n%s", view)
	}

	// A click on the right side types into it.
	right := m.otherRect(session)
	m.Update(tea.MouseClickMsg(tea.Mouse{X: right.Min.X + 3, Y: right.Min.Y + components.TerminalTabBarHeight, Button: tea.MouseLeft}))
	if session.shell() != panes[1] || !m.activeRect(session).Eq(right) {
		t.Fatal("clicking the other side should focus it")
	}
	if cell, ok := m.terminalCell(image.Pt(right.Min.X+3, right.Min.Y+components.TerminalTabBarHeight)); !ok || cell != image.Pt(1, 0) {
		t.Fatalf("cells should count from the focused side, got %v", cell)
	}

	m.finishShell(session, panes[0], nil)
	if session.split {
		t.Fatal("closing one side should end the split")
	}
	if w, _ := m.sizeFor(session, panes[1]); w != fullWidth {
		t.Fatal("the terminal left should take the whole pane again")
	}
}
