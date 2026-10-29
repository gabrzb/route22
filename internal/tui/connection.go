package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

func (m *Model) finishConnect(msg connected) tea.Cmd {
	t := m.find(msg.id)
	if t == nil {
		return nil
	}
	t.busy = false
	t.conn = msg.conn
	t.report("Connected", msg.err)
	if msg.keychainErr != nil && msg.err == nil {
		t.report("", fmt.Errorf("connected, but the password was not saved: %w", msg.keychainErr))
	}
	if t.conn == nil {
		t.disconnect()
		if msg.promptOnFailure && t == m.current() && !m.hasOverlay() {
			switch {
			case errors.Is(msg.err, remote.ErrPasswordRequired):
				return m.credentialForm(t, "SSH password", msg.forward)
			case errors.Is(msg.err, remote.ErrPassphraseRequired):
				return m.credentialForm(t, "Key passphrase", msg.forward)
			case errors.Is(msg.err, remote.ErrSecretRejected):
				label := "SSH password"
				if t.profile.KeyPath != "" {
					label = "Key passphrase"
				}
				cmd := m.credentialForm(t, label, msg.forward)
				m.form.Err = errors.New("the password was not accepted, enter it again")
				return cmd
			}
		}
		return nil
	}
	err := m.store.SaveProfile(t.profile)
	m.reportSettings(err)
	if m.showProfiles && err == nil {
		m.loadProfiles()
	}
	id, conn := t.generation, t.conn
	wait := func() tea.Msg { return disconnected{id, conn.Wait()} }
	if msg.forward != nil {
		serve, err := t.startForward(*msg.forward)
		if err != nil {
			t.report("", err)
		}
		return tea.Batch(wait, serve)
	}
	return wait
}

func (m *Model) finishSFTPOpen(msg sftpOpened) tea.Cmd {
	t := m.find(msg.id)
	if t != nil {
		t.busy = false
		if msg.err != nil {
			t.report("", fmt.Errorf("SFTP unavailable: %w", msg.err))
			return nil
		}
		t.conn.Files, t.conn.Home = msg.files, msg.home
		if t == m.current() && !m.hasOverlay() && !m.shellFocused() {
			return m.openSFTP(t)
		}
	}
	return nil
}

func (m *Model) finishDisconnect(msg disconnected) {
	if t := m.find(msg.id); t != nil {
		t.disconnect()
		if msg.err != nil {
			t.report("", fmt.Errorf("connection closed: %w", msg.err))
		} else {
			t.report("Connection closed", nil)
		}
	}
}

type connected struct {
	id              int
	conn            *remote.Connection
	err             error
	promptOnFailure bool
	forward         *remote.Forward
	keychainErr     error
}

type sftpOpened struct {
	id    int
	files *sftp.Client
	home  string
	err   error
}

type disconnected struct {
	id  int
	err error
}

// connect dials in the background. remember says whether a typed secret should be
// kept in the keychain after it works; when false, any saved one is removed.
func (m *Model) connect(options remote.Options, profile settings.Profile, t *tab, forward *remote.Forward, remember bool) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.lastGeneration++
	id := m.lastGeneration
	t.generation, t.profile, t.name = id, profile, profileName(profile)
	t.ctx, t.cancel, t.busy = ctx, cancel, true
	t.report("Connecting…", nil)
	m.focus = sessionPane
	options.SkipSFTP = forward != nil
	secrets, account := m.secrets, profileEndpoint(profile)
	return func() tea.Msg {
		saved := false
		if secrets != nil && options.Secret == "" && options.PromptForPassword {
			if secret, err := secrets.Get(account); err == nil {
				options.Secret, saved = secret, true
			}
		}
		conn, err := remote.Dial(ctx, options)
		msg := connected{id: id, conn: conn, err: err, promptOnFailure: options.PromptForPassword, forward: forward}
		switch {
		case secrets == nil:
		case saved && errors.Is(err, remote.ErrSecretRejected):
			// Forget it at once, so a stale password is not retried against the server.
			_ = secrets.Delete(account)
		case saved || options.Secret == "":
		case !remember:
			_ = secrets.Delete(account)
		case conn != nil:
			msg.keychainErr = secrets.Set(account, options.Secret)
		}
		return msg
	}
}

func (t *tab) disconnect() {
	if t.tunnel != nil {
		t.tunnel.Close()
		t.tunnel = nil
	}
	if t.cancel != nil {
		t.cancel()
	}
	t.shells, t.activeShell, t.showShell = nil, 0, false
	t.generation, t.conn, t.busy, t.showSFTP = 0, nil, false, false
	t.browser.reset()
}

func (m *Model) closeTab(t *tab) {
	t.disconnect()
	if i := slices.Index(m.tabs, t); i >= 0 {
		m.tabs = slices.Delete(m.tabs, i, i+1)
		if i < m.active {
			m.active--
		}
	}
	m.active = max(0, min(m.active, len(m.tabs)-1))
}

func (m *Model) openSFTP(t *tab) tea.Cmd {
	if t == nil || t.conn == nil {
		return nil
	}
	if t.conn.Files == nil {
		if t.busy {
			return nil
		}
		t.busy = true
		t.report("Opening SFTP…", nil)
		id, conn := t.generation, t.conn
		return func() tea.Msg {
			conn.Deadline(time.Now().Add(15 * time.Second))
			defer conn.Deadline(time.Time{})
			files, home, err := conn.OpenSFTP()
			return sftpOpened{id, files, home, err}
		}
	}
	t.showSFTP, t.showShell = true, false
	m.focus = remotePane
	var local, remote tea.Cmd
	if m.local.dir == "" && !m.local.busy {
		local = m.loadLocalHome()
	}
	if t.browser.dir == "" && !t.busy {
		remote = t.list(t.conn.Home)
	}
	return tea.Batch(local, remote)
}
