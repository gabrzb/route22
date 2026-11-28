package tui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"golang.org/x/crypto/argon2"

	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// lockSetting is the settings key of the lock password's hash. The lock hides
// the app from someone at the keyboard; saved passwords are protected by the
// system keychain, not by it.
const lockSetting = "lock_password"

// Argon2id parameters, as RFC 9106 recommends for interactive logins.
const (
	lockTime    = 1
	lockMemory  = 64 * 1024 // KiB
	lockThreads = 4
	lockKeyLen  = 32
)

func hashLock(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, lockTime, lockMemory, lockThreads, lockKeyLen)
	return "argon2id$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func checkLock(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[1])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, lockTime, lockMemory, lockThreads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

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

func (m *Model) lockKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "enter":
		if checkLock(m.lockHash, m.lockInput.Value()) {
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
