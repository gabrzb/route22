package tui

import (
	"errors"
	"image"
	"io"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/terminal"
	"ssh-client/internal/tui/components"
	"ssh-client/internal/tui/shellkeys"
)

// maxShells is how many terminals a session may open. OpenSSH allows 10
// sessions per connection by default, and SFTP takes one of them.
const maxShells = 9

// shellPane is one terminal of a session, on its own SSH channel.
type shellPane struct {
	stream *remote.Shell
	screen *terminal.Screen // nil until the shell opens
	unread bool             // output arrived while another terminal was shown
}

type shellOpened struct {
	id     int
	pane   *shellPane
	stream *remote.Shell
	err    error
}

type shellOutput struct {
	id     int
	pane   *shellPane
	stream *remote.Shell
	data   []byte
	err    error
}

// shell returns the terminal shown for the session, or nil without one.
func (t *tab) shell() *shellPane {
	if t.activeShell < len(t.shells) {
		return t.shells[t.activeShell]
	}
	return nil
}

// openingShell reports whether a terminal of the session is still opening.
func (t *tab) openingShell() bool {
	return slices.ContainsFunc(t.shells, func(p *shellPane) bool { return p.screen == nil })
}

func (m *Model) shellSize() (width, height int) {
	main := m.layout().main
	return main.Dx() - 4, main.Dy() - 3
}

// openShell shows the session's terminals, opening the first one if needed.
func (m *Model) openShell(t *tab) tea.Cmd {
	if t == nil || t.conn == nil {
		return nil
	}
	if len(t.shells) > 0 {
		t.showShell = true
		m.focus = shellFocus
		return nil
	}
	return m.newShell(t)
}

// newShell opens another terminal over the session's connection and shows it.
func (m *Model) newShell(t *tab) tea.Cmd {
	if t == nil || t.conn == nil {
		return nil
	}
	if len(t.shells) >= maxShells {
		t.report("", errors.New("a session can have up to 9 terminals"))
		return nil
	}
	pane := &shellPane{}
	t.shells = append(t.shells, pane)
	t.activeShell = len(t.shells) - 1
	t.showShell = true
	m.focus = shellFocus
	t.report("Opening SSH terminal…", nil)
	id, conn, ctx := t.generation, t.conn, t.ctx
	width, height := m.shellSize()
	return func() tea.Msg {
		stream, err := conn.OpenShell(ctx, width, height)
		return shellOpened{id: id, pane: pane, stream: stream, err: err}
	}
}

func readShell(id int, pane *shellPane, stream *remote.Shell) tea.Cmd {
	return func() tea.Msg {
		data := make([]byte, 8192)
		n, err := stream.Read(data)
		return shellOutput{id: id, pane: pane, stream: stream, data: data[:n], err: err}
	}
}

func (m *Model) finishShellOpen(msg shellOpened) tea.Cmd {
	t := m.find(msg.id)
	if t == nil || !slices.Contains(t.shells, msg.pane) {
		return nil
	}
	if msg.err != nil {
		m.finishShell(t, msg.pane, msg.err)
		return nil
	}
	pane := msg.pane
	pane.stream = msg.stream
	width, height := m.shellSize()
	pane.screen = terminal.New(width, height, func(text string) {
		_ = msg.stream.Send(text)
	})
	msg.stream.Resize(width, height)
	t.report("", nil)
	return readShell(msg.id, pane, msg.stream)
}

func (m *Model) updateShell(msg shellOutput) tea.Cmd {
	t := m.find(msg.id)
	if t == nil || !slices.Contains(t.shells, msg.pane) || msg.pane.stream != msg.stream {
		return nil
	}
	msg.pane.screen.Write(msg.data)
	if len(msg.data) > 0 && (!t.showShell || msg.pane != t.shell()) {
		msg.pane.unread = true
	}
	if msg.err != nil {
		m.finishShell(t, msg.pane, msg.err)
		return nil
	}
	return readShell(msg.id, msg.pane, msg.stream)
}

// finishShell removes a terminal that ended. The session keeps showing its
// other terminals and returns to the session screen after the last one.
func (m *Model) finishShell(t *tab, pane *shellPane, err error) {
	i := slices.Index(t.shells, pane)
	if i < 0 {
		return
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	t.shells = slices.Delete(t.shells, i, i+1)
	if i < t.activeShell || t.activeShell >= len(t.shells) {
		t.activeShell = max(0, t.activeShell-1)
	}
	if len(t.shells) > 0 {
		t.shell().unread = false
		t.report("Terminal ended", err)
		return
	}
	if m.current() == t && m.focus == shellFocus {
		m.focus = sessionPane
	}
	t.showShell = false
	if !t.busy {
		t.report("Terminal session ended", err)
	}
}

func (m *Model) resizeShells() {
	if !m.fitsTerminal() {
		return
	}
	width, height := m.shellSize()
	for _, t := range m.tabs {
		for _, pane := range t.shells {
			if pane.screen != nil {
				pane.screen.Resize(width, height)
				pane.stream.Resize(width, height)
			}
		}
	}
}

func (m *Model) shellFocused() bool {
	t := m.current()
	return t != nil && t.showShell && m.focus == shellFocus && !m.hasOverlay()
}

func (m *Model) shellKey(key tea.KeyPressMsg) {
	t := m.current()
	if key.String() == "ctrl+]" {
		t.showShell = false
		m.focus = sessionPane
		return
	}
	if screen := t.shell().screen; screen != nil && m.fitsTerminal() {
		m.sendShell(shellkeys.Encode(key.Key(), screen.ApplicationCursor))
	}
}

func (m *Model) pasteShell(text string) {
	t := m.current()
	screen := t.shell().screen
	if screen == nil || !m.fitsTerminal() {
		return
	}
	if len(text) > 64<<10 {
		t.report("", errors.New("the text to paste into the terminal exceeds 64 KiB"))
		return
	}
	if screen.BracketedPaste {
		text = "\x1b[200~" + strings.ReplaceAll(text, "\x1b[201~", "") + "\x1b[201~"
	}
	m.sendShell(text)
}

func (m *Model) sendShell(text string) {
	t := m.current()
	if err := t.shell().stream.Send(text); err != nil {
		t.report("", err)
	}
}

func (m *Model) shellView(t *tab, rect image.Rectangle) string {
	pane := t.shell()
	screen, ready := "", pane.screen != nil
	if ready {
		screen = pane.screen.Render()
	}
	return components.TerminalPane(m.colors(), rect, screen, ready, m.activityIcon(), m.shellFocused())
}
