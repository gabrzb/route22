package tui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
)

func (m *Model) keyPress(msg tea.KeyPressMsg) tea.Cmd {
	if m.locked {
		m.launchFrame = 0
		return m.lockKey(msg)
	}
	if m.launchFrame != 0 {
		m.launchFrame = 0
		if msg.String() == "esc" {
			return nil
		}
	}
	if m.shellFocused() {
		return m.shellKey(msg)
	}
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	if !m.fitsTerminal() && msg.String() != "esc" {
		if msg.String() == "q" && !m.hasOverlay() {
			return tea.Quit
		}
		return nil
	}
	top := m.topOverlay()
	if top == helpOverlay {
		if msg.String() == "esc" || msg.String() == "?" || msg.String() == "f1" || msg.String() == "q" {
			m.help = nil
			return nil
		}
		var cmd tea.Cmd
		*m.help, cmd = m.help.Update(msg)
		return cmd
	}
	// Forms take ? as text, so they open help with F1.
	if (top == formOverlay && msg.String() == "f1") || (top != formOverlay && msg.String() == "?") {
		m.openHelp()
		return nil
	}
	switch top {
	case formOverlay:
		return m.formKey(msg)
	case previewOverlay:
		if msg.String() == "esc" || msg.String() == "q" {
			m.preview = nil
			return nil
		}
		var cmd tea.Cmd
		*m.preview, cmd = m.preview.Update(msg)
		return cmd
	case themeEditorOverlay:
		return m.themeEditorKey(msg.String())
	case themesOverlay:
		return m.themeKey(msg.String())
	case profilesOverlay:
		return m.profileKey(msg)
	case snippetsOverlay:
		return m.snippetKey(msg)
	case tunnelsOverlay:
		return m.tunnelListKey(msg)
	case knownHostsOverlay:
		return m.knownHostsKey(msg)
	}
	return m.key(msg.String())
}

// mouseEvent receives clicks and wheel moves.
func (m *Model) mouseEvent(msg tea.MouseMsg) tea.Cmd {
	if m.locked {
		return nil
	}
	// A terminal command waits for a key; the mouse cancels it.
	m.shellCommand, m.shellScrolling = false, false
	top := m.topOverlay()
	if top == helpOverlay {
		var cmd tea.Cmd
		*m.help, cmd = m.help.Update(msg)
		return cmd
	}
	if click, ok := msg.(tea.MouseClickMsg); ok {
		if m.footerHelpClicked(click.Mouse()) {
			m.openHelp()
			return nil
		}
		if top == formOverlay {
			return m.dialogClick(click.Mouse())
		}
	}
	if top == noOverlay {
		return m.mouse(msg)
	}
	return nil
}

// paste goes to the topmost overlay that takes text, starting at the top.
func (m *Model) paste(msg tea.PasteMsg) tea.Cmd {
	if m.locked {
		var cmd tea.Cmd
		m.lockInput, cmd = m.lockInput.Update(msg)
		return cmd
	}
	top := m.topOverlay()
	if top == helpOverlay {
		return nil
	}
	if m.shellFocused() {
		m.pasteShell(msg.Content)
		return nil
	}
	for o := top; o != noOverlay; o = m.overlayBelow(o) {
		switch o {
		case formOverlay:
			if cmd, handled := m.form.Paste(msg); handled {
				return cmd
			}
		case previewOverlay, themeEditorOverlay, themesOverlay:
			return nil
		case profilesOverlay:
			return m.updateProfileSearch(msg)
		case snippetsOverlay:
			return updateSearch(&m.snippets.search, &m.snippets.index, msg)
		case tunnelsOverlay:
			return updateSearch(&m.tunnelList.search, &m.tunnelList.index, msg)
		case knownHostsOverlay:
			return updateSearch(&m.knownHosts.search, &m.knownHosts.index, msg)
		}
	}
	return nil
}

func (m *Model) key(key string) tea.Cmd {
	t := m.current()
	switch key {
	case "n":
		return m.connectForm(settings.Profile{})
	case "p":
		return m.openProfiles()
	case "q":
		return m.confirmQuit()
	case "t":
		return m.openThemes()
	case "o":
		return m.preferencesForm()
	case "K":
		return m.openKnownHosts()
	case "ctrl+l":
		if m.lockHash == "" {
			m.settingsNotice = newNotice("Set a lock password in the preferences (o) first", nil)
			return nil
		}
		return m.lock()
	case "tab", "shift+tab", "[", "]":
		if t != nil {
			delta := 1
			if key == "[" || key == "shift+tab" {
				delta = len(m.tabs) - 1
			}
			m.active = (m.active + delta) % len(m.tabs)
			m.focus = sessionPane
		}
	case "f":
		return m.openSFTP(t)
	case "e":
		if t != nil && !t.busy {
			return m.editSession(t)
		}
	case "esc":
		if t != nil && t.showShell {
			t.showShell = false
			m.focus = sessionPane
		} else if t != nil && t.showSFTP {
			t.showSFTP = false
			m.focus = sessionPane
		} else if m.focus == sessionActionsFocus {
			m.focus = sessionPane
		}
	case "f6":
		if m.browsing() {
			m.focus = sftpPanes[(slices.Index(sftpPanes, m.focus)+1)%len(sftpPanes)]
		} else if t == nil || !t.showShell {
			if m.focus == sessionActionsFocus {
				m.focus = sessionPane
			} else {
				m.focus, m.actionKey = sessionActionsFocus, ""
			}
		}
	case "1":
		m.focus = sessionPane
	case "2":
		if m.browsing() {
			m.focus = localPane
		}
	case "3":
		if m.browsing() {
			m.focus = remotePane
		}
	case "x":
		if t != nil && t.reconnect.waiting != 0 {
			t.disconnect()
			t.report("Reconnection stopped", nil)
			return nil
		}
		if t != nil && (t.conn != nil || t.busy) {
			return m.start(&form.Form{Title: "Disconnect session",
				OnSubmit: func([]string) (tea.Cmd, error) {
					t.disconnect()
					t.report("Session disconnected", nil)
					return nil, nil
				}})
		}
	case "s":
		return m.openShell(t)
	case "c":
		return m.newShell(t)
	case "l":
		return m.openTunnelList(t)
	case "ctrl+x":
		return m.cancelTransfer(t)
	default:
		if !m.browsing() {
			return m.sessionScreenKey(t, key)
		}
		switch m.focus {
		case sessionPane:
			return m.sessionKey(t, key)
		case localPane:
			return m.localKey(key)
		case remotePane:
			switch {
			case t == nil || t.conn == nil || t.conn.Files == nil:
			case !t.busy:
				return m.fileKey(t, key)
			case t.transfer != nil:
				// The listing stays in place while files transfer, so files
				// can be selected and queued; anything else waits.
				return m.queueKey(t, key)
			}
		}
	}
	return nil
}

func (m *Model) sessionKey(t *tab, key string) tea.Cmd {
	if t == nil {
		return nil
	}
	if cursor, ok := moveCursor(key, m.active, len(m.tabs), components.SidebarRows(m.layout().sidebar)); ok {
		m.active = cursor
		return nil
	}
	switch key {
	case "enter":
		return m.resumeSession(t)
	case "delete":
		return m.start(&form.Form{Title: "Delete session and saved profile",
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := m.store.DeleteSession(settings.Session{ID: t.savedID, Profile: t.profile}); err != nil {
					return nil, err
				}
				m.closeTab(t)
				return m.forgetSecret(t.profile), nil
			}})
	}
	return nil
}

// confirmQuit asks before quitting, since quitting closes every connection,
// terminal and tunnel. Ctrl+C still quits at once.
func (m *Model) confirmQuit() tea.Cmd {
	title := "Quit " + AppName
	connected := 0
	for _, t := range m.tabs {
		if t.conn != nil {
			connected++
		}
	}
	switch connected {
	case 0:
	case 1:
		title += " and close 1 connection"
	default:
		title += fmt.Sprintf(" and close %d connections", connected)
	}
	return m.start(&form.Form{Title: title, OnSubmit: func([]string) (tea.Cmd, error) { return tea.Quit, nil }})
}
