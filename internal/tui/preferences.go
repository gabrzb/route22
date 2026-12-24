package tui

import (
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/lockpass"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/terminal"
	"github.com/gabrzb/route22/internal/tui/form"
)

// preferences are the app's own settings, the same for every server.
type preferences struct {
	reconnect bool          // reconnect by itself when a connection drops
	keepalive time.Duration // overrides ServerAliveInterval when not 0; negative turns it off
	history   int           // rows each terminal keeps after they scroll off
	// noLaunch skips the launch animation; its zero value shows it.
	noLaunch bool
	// autoLock locks the app after this long without a key or the mouse, when
	// it has a lock password; 0 never does.
	autoLock time.Duration
}

var defaultPreferences = preferences{reconnect: true, history: terminal.HistoryLimit}

const (
	minHistory = 100
	maxHistory = 100_000
)

// loadPreferences reads the saved preferences, keeping the default of any
// that is missing or no longer valid.
func loadPreferences(store *settings.Store) (preferences, error) {
	p := defaultPreferences
	values := map[string]string{}
	for _, key := range []string{"reconnect", "keepalive", "history", "launch", "auto_lock"} {
		value, err := store.Setting(key)
		if err != nil {
			return p, err
		}
		values[key] = value
	}
	if v := values["reconnect"]; v != "" {
		p.reconnect = v == "1"
	}
	p.noLaunch = values["launch"] == "0"
	if keepalive, err := parseKeepalive(values["keepalive"]); err == nil {
		p.keepalive = keepalive
	}
	if d, err := parseAutoLock(values["auto_lock"]); err == nil {
		p.autoLock = d
	}
	if rows, err := strconv.Atoi(values["history"]); err == nil && rows >= minHistory && rows <= maxHistory {
		p.history = rows
	}
	return p, nil
}

func (p preferences) save(store *settings.Store) error {
	flag := func(on bool) string {
		if on {
			return "1"
		}
		return "0"
	}
	return errors.Join(
		store.SaveSetting("reconnect", flag(p.reconnect)),
		store.SaveSetting("launch", flag(!p.noLaunch)),
		store.SaveSetting("keepalive", keepaliveField(p.keepalive)),
		store.SaveSetting("history", strconv.Itoa(p.history)),
		store.SaveSetting("auto_lock", autoLockField(p.autoLock)),
	)
}

// keepaliveField shows the keepalive the way it is typed: empty to follow
// ~/.ssh/config, 0 to turn it off, or seconds.
func keepaliveField(d time.Duration) string {
	switch {
	case d == 0:
		return ""
	case d < 0:
		return "0"
	}
	return strconv.Itoa(int(d / time.Second))
}

func parseKeepalive(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < 0 || seconds > 3600 {
		return 0, errors.New("enter the keepalive in seconds, from 0 to 3600, or leave it empty")
	}
	if seconds == 0 {
		return -1, nil
	}
	return time.Duration(seconds) * time.Second, nil
}

// autoLockField shows the idle time in minutes, empty when it is off.
func autoLockField(d time.Duration) string {
	if d == 0 {
		return ""
	}
	return strconv.Itoa(int(d / time.Minute))
}

func parseAutoLock(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	minutes, err := strconv.Atoi(value)
	if err != nil || minutes < 0 || minutes > 1440 {
		return 0, errors.New("enter the minutes to lock after, from 1 to 1440, or leave it empty")
	}
	return time.Duration(minutes) * time.Minute, nil
}

func (m *Model) preferencesForm() tea.Cmd {
	p := m.prefs
	return m.start(&form.Form{
		Title:       "Preferences",
		SubmitLabel: "Save",
		Fields: []form.Field{
			form.Input("Terminal history", strconv.Itoa(p.history), false).WithPlaceholder("Rows, 100 to 100000"),
			form.Input("Keepalive (seconds)", keepaliveField(p.keepalive), false).WithPlaceholder("~/.ssh/config or 15; 0 turns it off"),
			form.Checkbox("Reconnect automatically", p.reconnect),
			form.Checkbox("Show the launch animation", !p.noLaunch),
			form.Input("Lock password", "", true).WithPlaceholder(lockPlaceholder(m.lockHash)),
			form.Checkbox("Remove the lock password", false),
			form.Input("Lock when idle (min)", autoLockField(p.autoLock), false).WithPlaceholder("Off; needs a lock password"),
		},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			rows, err := strconv.Atoi(strings.TrimSpace(values[0]))
			if err != nil || rows < minHistory || rows > maxHistory {
				return nil, errors.New("enter a terminal history from 100 to 100000 rows")
			}
			keepalive, err := parseKeepalive(strings.TrimSpace(values[1]))
			if err != nil {
				return nil, err
			}
			autoLock, err := parseAutoLock(strings.TrimSpace(values[6]))
			if err != nil {
				return nil, err
			}
			next := preferences{history: rows, keepalive: keepalive, autoLock: autoLock, reconnect: values[2] != "", noLaunch: values[3] == ""}
			lockHash := m.lockHash
			switch {
			case values[5] != "":
				lockHash = ""
			case values[4] != "" && len([]rune(values[4])) < 4:
				return nil, errors.New("the lock password needs at least 4 characters")
			case values[4] != "":
				lockHash = lockpass.Hash(values[4])
			}
			if autoLock > 0 && lockHash == "" {
				return nil, errors.New("set a lock password to lock when idle")
			}
			if m.store != nil {
				if err := errors.Join(next.save(m.store), m.store.SaveSetting(lockSetting, lockHash)); err != nil {
					return nil, err
				}
			}
			m.lockHash = lockHash
			m.prefs = next
			for _, t := range m.tabs {
				for _, pane := range t.shells {
					if pane.screen != nil {
						pane.screen.SetHistoryLimit(rows)
					}
				}
			}
			m.settingsNotice = newNotice("Preferences saved; the keepalive applies to new connections", nil)
			return nil, nil
		},
	})
}

func lockPlaceholder(hash string) string {
	if hash == "" {
		return "Optional: asked on start and with Ctrl+L"
	}
	return "Set; type a new one to change it"
}
