package tui

import (
	"errors"
	"image"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/terminal"
	"ssh-client/internal/tui/shellkeys"
)

type shellPane struct {
	stream *remote.Shell
	screen *terminal.Screen
}

type shellOpened struct {
	id     int
	stream *remote.Shell
	err    error
}

type shellOutput struct {
	id     int
	stream *remote.Shell
	data   []byte
	err    error
}

func (m *Model) shellSize() (width, height int) {
	main := m.layout().main
	return main.Dx() - 4, main.Dy() - 3
}

func (m *Model) openShell(t *tab) tea.Cmd {
	if t == nil || t.conn == nil {
		return nil
	}
	if t.shell != nil {
		t.showShell = true
		m.focus = shellFocus
		return nil
	}
	if t.busy {
		return nil
	}
	t.shell = &shellPane{}
	t.showShell, t.busy = true, true
	t.report("Opening SSH terminal…", nil)
	m.focus = shellFocus
	id, conn, ctx := t.generation, t.conn, t.ctx
	width, height := m.shellSize()
	return func() tea.Msg {
		stream, err := conn.OpenShell(ctx, width, height)
		return shellOpened{id: id, stream: stream, err: err}
	}
}

func readShell(id int, stream *remote.Shell) tea.Cmd {
	return func() tea.Msg {
		data := make([]byte, 8192)
		n, err := stream.Read(data)
		return shellOutput{id: id, stream: stream, data: data[:n], err: err}
	}
}

func (m *Model) finishShellOpen(msg shellOpened) tea.Cmd {
	t := m.find(msg.id)
	if t == nil || t.shell == nil {
		return nil
	}
	t.busy = false
	if msg.err != nil {
		m.finishShell(t, msg.err)
		return nil
	}
	t.shell.stream = msg.stream
	width, height := m.shellSize()
	t.shell.screen = terminal.New(width, height, func(text string) {
		_ = msg.stream.Send(text)
	})
	msg.stream.Resize(width, height)
	t.report("", nil)
	return readShell(msg.id, msg.stream)
}

func (m *Model) updateShell(msg shellOutput) tea.Cmd {
	t := m.find(msg.id)
	if t == nil || t.shell == nil || t.shell.stream != msg.stream {
		return nil
	}
	t.shell.screen.Write(msg.data)
	if msg.err != nil {
		m.finishShell(t, msg.err)
		return nil
	}
	return readShell(msg.id, msg.stream)
}

func (m *Model) finishShell(t *tab, err error) {
	if errors.Is(err, io.EOF) {
		err = nil
	}
	if m.current() == t && m.focus == shellFocus {
		m.focus = sessionPane
	}
	t.shell, t.showShell = nil, false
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
		if t.shell != nil && t.shell.screen != nil {
			t.shell.screen.Resize(width, height)
			t.shell.stream.Resize(width, height)
		}
	}
}

func (m *Model) shellFocused() bool {
	t := m.current()
	return t != nil && t.showShell && m.focus == shellFocus && !m.overlay()
}

func (m *Model) shellKey(key tea.KeyPressMsg) {
	t := m.current()
	if key.String() == "ctrl+]" {
		t.showShell = false
		m.focus = sessionPane
		return
	}
	if t.shell.screen != nil && m.fitsTerminal() {
		m.sendShell(shellkeys.Encode(key.Key(), t.shell.screen.ApplicationCursor))
	}
}

func (m *Model) pasteShell(text string) {
	t := m.current()
	if t.shell.screen == nil || !m.fitsTerminal() {
		return
	}
	if len(text) > 64<<10 {
		t.report("", errors.New("the text to paste into the terminal exceeds 64 KiB"))
		return
	}
	if t.shell.screen.BracketedPaste {
		text = "\x1b[200~" + strings.ReplaceAll(text, "\x1b[201~", "") + "\x1b[201~"
	}
	m.sendShell(text)
}

func (m *Model) sendShell(text string) {
	t := m.current()
	if err := t.shell.stream.Send(text); err != nil {
		t.report("", err)
	}
}

func (m *Model) shellView(t *tab, rect image.Rectangle) string {
	lines := []string{m.heading("SSH terminal", m.shellFocused())}
	if t.shell.screen != nil {
		lines = append(lines, strings.Split(t.shell.screen.Render(), "\n")...)
	} else {
		lines = append(lines, m.activityIcon()+" Opening terminal…")
	}
	return m.box(rect, lines, m.shellFocused())
}
