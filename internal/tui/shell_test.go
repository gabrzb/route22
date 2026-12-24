package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/terminal"
)

func TestSSHOutputRendersInsideTheWorkspace(t *testing.T) {
	session := &tab{name: "deploy@server.test:22", conn: new(remote.Connection), showShell: true}
	m := &Model{width: 96, height: 24, focus: shellFocus, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	session.shells = []*shellPane{{screen: screen}}
	screen.Write([]byte("old line\r\x1b[2K\x1b[32mdeploy$ \x1b[0m\x1b]52;c;"))
	screen.Write([]byte("MALICIOUS\a"))
	view := m.View()
	plain := ansi.Strip(view.Content)
	if !strings.Contains(plain, "Sessions") || !strings.Contains(plain, "│ 1 shell × │ + ") ||
		!strings.Contains(plain, "deploy$") || view.Cursor == nil {
		t.Fatalf("the shell output or cursor is missing from the workspace:\n%s", plain)
	}
	if strings.Contains(plain, "old line") || strings.Contains(view.Content, "MALICIOUS") ||
		strings.Contains(view.Content, "\x1b]52") {
		t.Fatal("terminal controls were not contained inside the shell pane")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
	if !m.shellFocused() || !m.shellCommand {
		t.Fatal("Ctrl+] alone should wait for a terminal command")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if m.shellFocused() || m.shellCommand || session.shell().screen != screen {
		t.Fatal("leaving the pane should keep its running shell")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if !m.shellFocused() || session.shell().screen != screen || m.form != nil {
		t.Fatal("opening the terminal should resume the existing shell")
	}
}

func TestSessionKeepsSeveralTerminals(t *testing.T) {
	session := &tab{name: "deploy@server.test:22", conn: new(remote.Connection), generation: 1}
	m := &Model{width: 96, height: 24, tabs: []*tab{session}}
	w, h := m.shellSize()
	panes := make([]*shellPane, 3)
	for i := range panes {
		panes[i] = &shellPane{screen: terminal.New(w, h, nil)}
	}
	session.shells, session.activeShell, session.showShell = slices.Clone(panes), 1, true
	m.focus = shellFocus

	m.Update(shellOutput{id: 1, pane: panes[0], data: []byte("in the background")})
	m.Update(shellOutput{id: 1, pane: panes[1], data: []byte("in front")})
	if !panes[0].unread || panes[1].unread {
		t.Fatal("only output of a terminal in the background should be marked unread")
	}

	m.finishShell(session, panes[1], nil)
	if session.shell() != panes[2] || !m.shellFocused() {
		t.Fatal("closing the shown terminal should show the next one")
	}
	m.finishShell(session, panes[2], nil)
	if session.shell() != panes[0] || panes[0].unread {
		t.Fatal("closing the last terminal in the list should show the previous one, now read")
	}
	m.finishShell(session, panes[0], nil)
	if len(session.shells) != 0 || session.showShell || m.focus != sessionPane {
		t.Fatal("closing the only terminal should return to the session screen")
	}

	session.shells = nil
	for range maxShells {
		session.shells = append(session.shells, &shellPane{})
	}
	if m.newShell(session) != nil || len(session.shells) != maxShells || session.notice.text == "" {
		t.Fatal("a session should refuse a terminal beyond the limit and say why")
	}
}

func TestTerminalCommandsAndTabClicks(t *testing.T) {
	session := &tab{name: "deploy@server.test:22", conn: new(remote.Connection), generation: 1}
	m := &Model{width: 96, height: 24, tabs: []*tab{session}}
	w, h := m.shellSize()
	session.shells = []*shellPane{{screen: terminal.New(w, h, nil)}}
	session.showShell, m.focus = true, shellFocus
	command := func(key tea.Key) tea.Cmd {
		m.Update(tea.KeyPressMsg(tea.Key{Code: ']', Mod: tea.ModCtrl}))
		_, cmd := m.Update(tea.KeyPressMsg(key))
		return cmd
	}

	if cmd := command(tea.Key{Code: 'c', Text: "c"}); cmd == nil || len(session.shells) != 2 || session.activeShell != 1 {
		t.Fatal("Ctrl+] c should open and show a second terminal")
	}
	session.shells[1].screen = terminal.New(w, h, nil) // as if it had opened
	command(tea.Key{Code: 'n', Text: "n"})
	if session.activeShell != 0 {
		t.Fatal("Ctrl+] n should wrap to the first terminal")
	}
	command(tea.Key{Code: 'p', Text: "p"})
	command(tea.Key{Code: '1', Text: "1"})
	if session.activeShell != 0 {
		t.Fatal("Ctrl+] 1 should go to the first terminal")
	}
	command(tea.Key{Code: '9', Text: "9"})
	if session.activeShell != 0 {
		t.Fatal("a number without a terminal should change nothing")
	}

	main := m.layout().main
	labels := main.Min.Y + 1 // the tab labels sit on the middle row of the bar
	m.Update(tea.MouseClickMsg(tea.Mouse{X: main.Min.X + ansi.StringWidth("│ 1 shell × │"), Y: labels, Button: tea.MouseLeft}))
	if session.activeShell != 1 {
		t.Fatal("clicking the second tab should show it")
	}

	command(tea.Key{Code: 'x', Text: "x"})
	if m.form == nil || m.form.Title != "Close terminal 2" || len(session.shells) != 2 {
		t.Fatal("Ctrl+] x should ask before closing the terminal")
	}
	clickModalButton(t, m, "Yes")
	if m.form != nil || len(session.shells) != 1 || !m.shellFocused() {
		t.Fatalf("confirming should close only that terminal and keep the other in focus")
	}

	// The button covers the rows above and below the +.
	plus := main.Min.X + ansi.StringWidth("│ 1 shell × ││")
	_, cmd := m.Update(tea.MouseClickMsg(tea.Mouse{X: plus, Y: main.Min.Y, Button: tea.MouseLeft}))
	if cmd == nil || len(session.shells) != 2 || session.activeShell != 1 {
		t.Fatal("clicking + should open a terminal")
	}

	// Only the active tab has a ×; a click first shows the tab. Above the label
	// row the × is part of the tab, so it closes nothing there.
	first, second := session.shells[0], session.shells[1]
	closeX := main.Min.X + ansi.StringWidth("│ 1 shell ")
	m.Update(tea.MouseClickMsg(tea.Mouse{X: closeX, Y: main.Min.Y, Button: tea.MouseLeft}))
	if m.form != nil || session.activeShell != 0 {
		t.Fatal("clicking the top border over the × should show the tab, not close it")
	}
	m.Update(tea.MouseClickMsg(tea.Mouse{X: closeX, Y: labels, Button: tea.MouseLeft}))
	if m.form == nil || m.form.Title != "Close terminal 1" || len(session.shells) != 2 {
		t.Fatal("clicking × should ask before closing that terminal")
	}
	clickModalButton(t, m, "Yes")
	if len(session.shells) != 1 || session.shells[0] != second || slices.Contains(session.shells, first) {
		t.Fatal("confirming should close the terminal whose × was clicked")
	}
}

func TestTerminalHistoryScrollsBack(t *testing.T) {
	session := &tab{name: "vps", conn: new(remote.Connection), generation: 1}
	m := &Model{width: 96, height: 24, tabs: []*tab{session}}
	w, h := m.shellSize()
	screen := terminal.New(w, h, nil)
	pane := &shellPane{screen: screen}
	session.shells, session.showShell, m.focus = []*shellPane{pane}, true, shellFocus
	output := func(from, to int) {
		var b strings.Builder
		for i := from; i <= to; i++ {
			fmt.Fprintf(&b, "line %d\r\n", i)
		}
		m.Update(shellOutput{id: 1, pane: pane, data: []byte(b.String())})
	}
	output(1, 60)
	history := screen.History()
	if history == 0 {
		t.Fatal("output longer than the pane should leave history")
	}

	main := m.layout().main
	m.Update(tea.MouseWheelMsg(tea.Mouse{X: main.Min.X + 5, Y: main.Min.Y + 5, Button: tea.MouseWheelUp}))
	view := m.View()
	if pane.scroll != 3 || view.Cursor != nil || !strings.Contains(ansi.Strip(view.Content), fmt.Sprintf("↑ 3/%d", history)) {
		t.Fatalf("the wheel should scroll back 3 rows, hide the cursor and say so: scroll=%d", pane.scroll)
	}

	before := ansi.Strip(screen.RenderScrolled(pane.scroll))
	output(61, 65)
	if after := ansi.Strip(screen.RenderScrolled(pane.scroll)); after != before {
		t.Fatal("new output should not move the rows being read")
	}

	press := func(key tea.Key) { m.Update(tea.KeyPressMsg(key)) }
	press(tea.Key{Code: ']', Mod: tea.ModCtrl})
	press(tea.Key{Code: '[', Text: "["})
	if !m.shellScrolling {
		t.Fatal("Ctrl+] [ should start scrolling with the keyboard")
	}
	press(tea.Key{Code: tea.KeyHome})
	if pane.scroll != screen.History() {
		t.Fatal("Home should go to the oldest row")
	}
	press(tea.Key{Code: tea.KeyPgDown})
	if pane.scroll >= screen.History() || pane.scroll == 0 {
		t.Fatalf("PgDown should move a page toward the live screen: %d", pane.scroll)
	}
	press(tea.Key{Code: tea.KeyEscape})
	if pane.scroll != 0 || m.shellScrolling || m.View().Cursor == nil {
		t.Fatal("Esc should return to the live screen and its cursor")
	}
}

func TestRemoteCopiesAreAnnounced(t *testing.T) {
	m, session, pane := shellModel(t)
	pane.screen.Clipboard = func(text string) { pane.copied = text }
	m.Update(shellOutput{id: 1, pane: pane, stream: pane.stream, data: []byte("\x1b]52;c;b2zDoQ==\a")}) // "olá"
	if want := session.name + " copied 3 characters to your clipboard"; m.settingsNotice.text != want {
		t.Fatalf("notice = %q, want %q", m.settingsNotice.text, want)
	}
}
