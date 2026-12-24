package tui

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/shellkeys"
)

// maxShells is how many terminals a session may open. OpenSSH allows 10
// sessions per connection by default, and SFTP takes one of them.
const maxShells = 9

// shellPane is one terminal of a session, on its own SSH channel.
type shellPane struct {
	stream *remote.Shell
	screen *terminal.Screen // nil until the shell opens
	unread bool             // output arrived while another terminal was shown
	scroll int              // rows scrolled back into the history; 0 shows the live screen
	// selection is the text selected with the mouse, shown until the next key or click.
	selection *terminal.Selection
	selecting bool   // the mouse button is still down
	copied    string // text a remote program copied with OSC 52, not yet sent on
	search    string // what Ctrl+] / looks for, while its match is shown
	match     terminal.Match
	log       *os.File // where Ctrl+] l writes the terminal, while logging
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

// shellSize is the size of the terminal being typed into.
func (m *Model) shellSize() (width, height int) { return terminalSize(m.activeRect(m.current())) }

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
	cmd := m.addShell(t)
	t.activeShell = len(t.shells) - 1
	t.showShell = true
	m.focus = shellFocus
	t.report("Opening SSH terminal…", nil)
	return cmd
}

// addShell opens another terminal on the session without showing it.
func (m *Model) addShell(t *tab) tea.Cmd {
	pane := &shellPane{}
	t.shells = append(t.shells, pane)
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
		// The terminal was closed while it opened.
		if msg.stream != nil {
			msg.stream.Close()
		}
		return nil
	}
	if msg.err != nil {
		m.finishShell(t, msg.pane, msg.err)
		return nil
	}
	pane := msg.pane
	pane.stream = msg.stream
	width, height := m.sizeFor(t, pane)
	pane.screen = terminal.New(width, height, func(text string) {
		_ = msg.stream.Send(text)
	})
	pane.screen.Clipboard = func(text string) { pane.copied = text }
	if m.prefs.history > 0 {
		pane.screen.SetHistoryLimit(m.prefs.history)
	}
	msg.stream.Resize(width, height)
	t.report("", nil)
	t.runStartup(msg.stream)
	return readShell(msg.id, pane, msg.stream)
}

func (m *Model) updateShell(msg shellOutput) tea.Cmd {
	t := m.find(msg.id)
	if t == nil || !slices.Contains(t.shells, msg.pane) || msg.pane.stream != msg.stream {
		return nil
	}
	pushed := msg.pane.screen.Pushed()
	msg.pane.screen.Write(msg.data)
	if msg.pane.log != nil && msg.pane.screen.LogErr() != nil {
		err := msg.pane.screen.LogErr()
		_ = stopLog(msg.pane)
		t.report("", fmt.Errorf("logging stopped: %w", err))
	}
	if msg.pane.scroll > 0 {
		// Keep the rows being read still while new output arrives.
		msg.pane.scroll = min(msg.pane.scroll+msg.pane.screen.Pushed()-pushed, msg.pane.screen.History())
	}
	if len(msg.data) > 0 && (!t.showShell || msg.pane != t.shell()) {
		msg.pane.unread = true
	}
	var copy tea.Cmd
	if msg.pane.copied != "" {
		// Said aloud, since a server could swap a command the user is about to paste.
		m.settingsNotice = newNotice(fmt.Sprintf("%s copied %d characters to your clipboard", t.name, utf8.RuneCountInString(msg.pane.copied)), nil)
		copy, msg.pane.copied = tea.SetClipboard(msg.pane.copied), ""
	}
	if msg.err != nil {
		m.finishShell(t, msg.pane, msg.err)
		return copy
	}
	return tea.Batch(copy, readShell(msg.id, msg.pane, msg.stream))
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
	if err := stopLog(pane); err != nil {
		t.report("", fmt.Errorf("the terminal log may be incomplete: %w", err))
	}
	t.shells = slices.Delete(t.shells, i, i+1)
	if i < t.activeShell || t.activeShell >= len(t.shells) {
		t.activeShell = max(0, t.activeShell-1)
	}
	if i < t.other || t.other >= len(t.shells) {
		t.other = max(0, t.other-1)
	}
	if t.split {
		// The terminal that takes the closed one's side gets its size.
		t.split = len(t.shells) >= 2 && t.other != t.activeShell
		m.resizeShells()
	}
	if len(t.shells) > 0 {
		t.shell().unread = false
		t.report("Terminal ended", err)
		return
	}
	if m.current() == t && m.focus == shellFocus {
		m.focus, m.shellCommand, m.shellScrolling = sessionPane, false, false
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
	for _, t := range m.tabs {
		for _, pane := range t.shells {
			if pane.screen != nil {
				width, height := m.sizeFor(t, pane)
				pane.screen.Resize(width, height)
				if pane.stream != nil {
					pane.stream.Resize(width, height)
				}
			}
		}
	}
}

func (m *Model) shellFocused() bool {
	t := m.current()
	return t != nil && t.showShell && m.focus == shellFocus && !m.hasOverlay()
}

// shellKey sends keys to the remote shell, except Ctrl+], which starts a
// terminal command: the next key opens, switches or closes terminals.
func (m *Model) shellKey(key tea.KeyPressMsg) tea.Cmd {
	t := m.current()
	if m.shellCommand {
		m.shellCommand = false
		return m.shellCommandKey(t, key.String())
	}
	if m.shellScrolling && m.scrollKey(t.shell(), key.String()) {
		return nil
	}
	if key.String() == "ctrl+]" {
		m.shellCommand = true
		return nil
	}
	if screen := t.shell().screen; screen != nil && m.fitsTerminal() {
		t.shell().scroll = 0 // typing returns to the live screen, as in any terminal
		t.shell().clearSelection()
		m.sendShell(shellkeys.Encode(key.Key(), screen.ApplicationCursor))
	}
	return nil
}

func (m *Model) shellCommandKey(t *tab, key string) tea.Cmd {
	switch key {
	case "c":
		return m.newShell(t)
	case "n", "right":
		m.selectShell(t, (t.activeShell+1)%len(t.shells))
	case "p", "left":
		m.selectShell(t, (t.activeShell+len(t.shells)-1)%len(t.shells))
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if i := int(key[0] - '1'); i < len(t.shells) {
			m.selectShell(t, i)
		}
	case "[":
		if pane := t.shell(); pane.screen != nil && pane.screen.History() > 0 {
			m.shellScrolling = true
		}
	case "/":
		if pane := t.shell(); pane.screen != nil {
			return m.searchForm(pane)
		}
	case "l":
		if pane := t.shell(); pane.screen != nil {
			m.toggleLog(t, pane)
		}
	case "b":
		m.broadcast = !m.broadcast
		if m.broadcast {
			m.settingsNotice = newNotice("Broadcast on: typing reaches every open terminal of every session", nil)
		} else {
			m.settingsNotice = newNotice("Broadcast off", nil)
		}
	case "s":
		return m.openSnippets()
	case "|":
		return m.toggleSplit(t)
	case "o":
		m.swapSplit(t)
	case "x":
		return m.confirmCloseShell(t, t.shell())
	case "esc":
		t.showShell = false
		m.focus = sessionPane
	case "ctrl+l":
		return m.lockNow()
	case "ctrl+]":
		m.sendShell("")
	}
	return nil
}

func (m *Model) selectShell(t *tab, i int) {
	if t.split && i == t.other {
		t.other = t.activeShell // the two terminals of the split trade places
	}
	t.activeShell = i
	t.shell().unread = false
}

// confirmCloseShell asks before ending a terminal, since its processes end with it.
func (m *Model) confirmCloseShell(t *tab, pane *shellPane) tea.Cmd {
	number := slices.Index(t.shells, pane) + 1
	return m.start(&form.Form{Title: fmt.Sprintf("Close terminal %d", number),
		OnSubmit: func([]string) (tea.Cmd, error) {
			if pane.stream != nil {
				pane.stream.Close()
			}
			m.finishShell(t, pane, nil)
			return nil, nil
		}})
}

// pasteShell pastes into the terminal. A program without bracketed paste, such
// as an older shell, runs each line as it arrives, so those ask first.
func (m *Model) pasteShell(text string) tea.Cmd {
	t := m.current()
	screen := t.shell().screen
	if screen == nil || !m.fitsTerminal() {
		return nil
	}
	if len(text) > 64<<10 {
		t.report("", errors.New("the text to paste into the terminal exceeds 64 KiB"))
		return nil
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text) // terminals send either
	targets := m.broadcastTargets()
	runs := slices.ContainsFunc(targets, func(p *shellPane) bool { return p.screen != nil && !p.screen.BracketedPaste })
	if lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1; runs && strings.Contains(text, "\n") {
		title := "Paste a line that runs at once"
		if lines > 1 {
			title = fmt.Sprintf("Paste %d lines that run at once", lines)
		}
		return m.start(&form.Form{Title: title, Details: strings.Split(text, "\n"),
			OnSubmit: func([]string) (tea.Cmd, error) {
				sendPaste(t, targets, text)
				return nil, nil
			}})
	}
	sendPaste(t, targets, text)
	return nil
}

// sendPaste pastes text into each terminal, reporting failures on t.
func sendPaste(t *tab, targets []*shellPane, text string) {
	for _, pane := range targets {
		if pane.screen == nil {
			continue
		}
		if err := pane.stream.Send(pastedText(text, pane.screen.BracketedPaste)); err != nil {
			t.report("", err)
		}
	}
}

// pastedText is what a terminal sends for a paste: line breaks as Enter and no
// Esc, with which text copied from a web page could end the bracketed paste
// early and run commands.
func pastedText(text string, bracketed bool) string {
	text = strings.NewReplacer("\r\n", "\r", "\n", "\r", "\x1b", "").Replace(text)
	if bracketed {
		return "\x1b[200~" + text + "\x1b[201~"
	}
	return text
}

func (m *Model) sendShell(text string) {
	t := m.current()
	for _, pane := range m.broadcastTargets() {
		if err := pane.stream.Send(text); err != nil {
			t.report("", err)
		}
	}
}

func (m *Model) shellTabs(t *tab) []components.TerminalTab {
	tabs := make([]components.TerminalTab, len(t.shells))
	for i, pane := range t.shells {
		// The title the shell or the program running in it set, such as user@host: ~/dir.
		label := "shell"
		if pane.screen != nil && pane.screen.Title() != "" {
			label = pane.screen.Title()
		}
		tabs[i] = components.TerminalTab{Label: label, Unread: pane.unread}
	}
	return tabs
}

// shellStatus is shown at the end of the tab bar: whether typing reaches
// every terminal, whether the terminal is logged and how far it is scrolled.
func (m *Model) shellStatus(pane *shellPane) string {
	var status []string
	if m.broadcast {
		status = append(status, "BROADCAST")
	}
	if pane.log != nil {
		status = append(status, "● REC")
	}
	if pane.screen != nil && pane.scroll > 0 {
		status = append(status, fmt.Sprintf("↑ %d/%d", min(pane.scroll, pane.screen.History()), pane.screen.History()))
	}
	return strings.Join(status, " · ")
}

func (m *Model) shellView(t *tab, rect image.Rectangle) string {
	if m.splitShown(t) {
		return m.splitView(t)
	}
	return m.terminalView(t, t.shell(), rect, t.activeShell, m.shellFocused())
}

// terminalView draws one terminal of the session with the tab bar, which marks index.
func (m *Model) terminalView(t *tab, pane *shellPane, rect image.Rectangle, index int, focused bool) string {
	screen, ready := "", pane.screen != nil
	if ready {
		screen = pane.screen.RenderView(pane.scroll, pane.selection)
	}
	return components.TerminalPane(m.colors(), rect, m.shellTabs(t), index, m.shellStatus(pane), screen, ready, m.activityIcon(), focused)
}

// shellTabClick switches to the clicked terminal tab or opens a terminal with
// the + button. The bar takes the first rows of the pane, in place of its top border.
func (m *Model) shellTabClick(pane image.Rectangle, point image.Point, focused bool) tea.Cmd {
	t := m.current()
	if point.Y < pane.Min.Y || point.Y >= pane.Min.Y+components.TerminalTabBarHeight {
		return nil
	}
	_, hits := components.TerminalTabBar(m.colors(), m.shellTabs(t), t.activeShell, pane.Dx(), focused, m.shellStatus(t.shell()))
	x, labels := point.X-pane.Min.X, point.Y == pane.Min.Y+1
	for _, hit := range hits {
		if x < hit.Start || x >= hit.End || hit.Close && !labels {
			continue
		}
		switch {
		case hit.Index == components.NewTerminalTab:
			return m.newShell(t)
		case hit.Close:
			// Asks first, as Ctrl+] x does, since the terminal's processes end with it.
			return m.confirmCloseShell(t, t.shells[hit.Index])
		}
		m.selectShell(t, hit.Index)
		return nil
	}
	return nil
}

// scrollKey moves through the history while scrolling with Ctrl+] [. It
// reports false for keys that end scrolling and should reach the shell.
func (m *Model) scrollKey(pane *shellPane, key string) bool {
	history := pane.screen.History()
	_, page := m.shellSize()
	switch key {
	case "up", "k":
		pane.scroll = min(history, pane.scroll+1)
	case "down", "j":
		pane.scroll = max(0, pane.scroll-1)
	case "pgup":
		pane.scroll = min(history, pane.scroll+max(1, page-1))
	case "pgdown":
		pane.scroll = max(0, pane.scroll-max(1, page-1))
	case "home":
		pane.scroll = history
	case "n", "N":
		if pane.search == "" {
			m.shellScrolling = false
			return false
		}
		m.findNext(pane, key == "n")
	case "end", "esc", "q":
		pane.scroll, m.shellScrolling = 0, false
		pane.search = ""
		pane.clearSelection()
	default:
		m.shellScrolling = false
		return false
	}
	return true
}

// scrollWheel scrolls the shown terminal's history with the mouse wheel.
func (m *Model) scrollWheel(up bool) {
	pane := m.current().shell()
	if pane == nil || pane.screen == nil {
		return
	}
	if up {
		pane.scroll = min(pane.screen.History(), pane.scroll+3)
	} else {
		pane.scroll = max(0, pane.scroll-3)
	}
}

// searchForm asks what to look for in the terminal's history and screen.
func (m *Model) searchForm(pane *shellPane) tea.Cmd {
	return m.start(&form.Form{Title: "Search the terminal", SubmitLabel: "Search",
		Fields: []form.Field{form.Input("Text", pane.search, false)},
		OnSubmit: form.OneValue(func(query string) (tea.Cmd, error) {
			pane.search = query
			pane.match = terminal.Match{Row: pane.screen.Rows()}
			if !m.findNext(pane, true) {
				pane.search = ""
				return nil, fmt.Errorf("%q is not in the terminal", query)
			}
			return nil, nil
		})})
}

// findNext shows the next match of the pane's search, older when backward,
// and keeps the terminal scrolling so n and N move between matches.
func (m *Model) findNext(pane *shellPane, backward bool) bool {
	match, ok := pane.screen.Search(pane.search, pane.match.Row, backward)
	if !ok {
		m.settingsNotice = newNotice("No more matches for "+strconv.Quote(pane.search), nil)
		return false
	}
	offset, sel := pane.screen.Reveal(match)
	pane.match, pane.scroll, pane.selection = match, offset, &sel
	m.shellScrolling = true
	return true
}
