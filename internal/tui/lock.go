package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/lockpass"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// lockSetting is the settings key of the lock password's hash. The lock hides
// the app from someone at the keyboard; saved passwords are protected by the
// system keychain, not by it.
const lockSetting = "lock_password"

// lock hides the app until the lock password is typed. Connections, terminals
// and transfers keep running behind it.
func (m *Model) lock() tea.Cmd {
	m.locked, m.lockErr = true, ""
	m.lockInput = textinput.New()
	m.lockInput.Prompt = ""
	m.lockInput.EchoMode = textinput.EchoPassword
	m.lockInput.CharLimit = 1024
	m.lockInput.SetWidth(32)
	m.lockInput.SetStyles(theme.InputStyles(m.colors()))
	return m.lockInput.Focus()
}

// lockNow locks when asked, which needs a lock password.
func (m *Model) lockNow() tea.Cmd {
	if m.lockHash == "" {
		m.settingsNotice = newNotice("Set a lock password in the preferences (o) first", nil)
		return nil
	}
	return m.lock()
}

func (m *Model) lockKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "enter":
		if lockpass.Check(m.lockHash, m.lockInput.Value()) {
			m.locked, m.lockErr = false, ""
			m.lockInput.Reset()
			return nil
		}
		m.lockInput.Reset()
		m.lockErr = "Wrong password"
		return nil
	}
	var cmd tea.Cmd
	m.lockInput, cmd = m.lockInput.Update(msg)
	return cmd
}

func (m *Model) lockView() string {
	p := m.colors()
	lines := []string{components.Heading(p, AppName+" is locked", true), "", "Password  " + m.lockInput.View()}
	if m.lockErr != "" {
		lines = append(lines, "", theme.Style(p.Error).Bold(true).Render(m.lockErr))
	}
	lines = append(lines, "", theme.Style(p.Muted).Render("Enter unlocks · Ctrl+C quits"))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 3).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

// idleElapsed wakes the app to see whether it has been idle long enough to lock.
type idleElapsed struct{}

// noteInput remembers when the user last did something.
func (m *Model) noteInput(msg tea.Msg) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseMsg:
		m.lastInput = time.Now()
	}
}

// idleTimer waits until the app may have to lock, with one timer at a time.
// It wakes at least each minute, so a shorter time set later is followed.
func (m *Model) idleTimer() tea.Cmd {
	if m.idleWaiting || m.locked || m.lockHash == "" || m.prefs.autoLock == 0 {
		return nil
	}
	if m.lastInput.IsZero() {
		m.lastInput = time.Now()
	}
	m.idleWaiting = true
	wait := max(0, min(time.Minute, m.prefs.autoLock-time.Since(m.lastInput)))
	return tea.Tick(wait, func(time.Time) tea.Msg { return idleElapsed{} })
}

// lockIfIdle locks the app once nothing was typed or clicked for long enough.
func (m *Model) lockIfIdle() tea.Cmd {
	m.idleWaiting = false
	if m.locked || m.lockHash == "" || m.prefs.autoLock == 0 || time.Since(m.lastInput) < m.prefs.autoLock {
		return nil
	}
	return m.lock()
}
