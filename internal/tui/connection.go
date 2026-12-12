package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/sftp"
	"github.com/gabrzb/route22/internal/tui/form"
)

func (m *Model) finishConnect(msg connected) tea.Cmd {
	t := m.find(msg.id)
	if t == nil {
		return nil
	}
	t.busy = false
	t.conn = msg.conn
	attempt := t.reconnect.attempt
	t.reconnect.attempt = 0
	t.report("Connected", msg.err)
	if msg.keychainErr != nil && msg.err == nil {
		t.report("", fmt.Errorf("connected, but the password was not saved: %w", msg.keychainErr))
	}
	if t.conn == nil {
		restore := t.reconnect.restore
		t.disconnect()
		if attempt > 0 {
			return m.reconnectFailed(t, attempt, restore, msg.err)
		}
		var unknown *remote.UnknownHostError
		if errors.As(msg.err, &unknown) && msg.retry != nil && t == m.current() && !m.hasOverlay() {
			t.report("", nil) // the dialog explains it
			return m.trustHostForm(t, unknown, msg.retry)
		}
		var changed *remote.ChangedHostError
		if errors.As(msg.err, &changed) && msg.retry != nil && t == m.current() && !m.hasOverlay() {
			return m.replaceKeyForm(t, changed, msg.retry)
		}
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
	t.uptime = stopwatch.New(stopwatch.WithInterval(time.Minute))
	wait := tea.Batch(func() tea.Msg { return disconnected{id, conn.Wait()} }, t.uptime.Init())
	t.startup = t.profile.Command != ""
	if attempt > 0 {
		return tea.Batch(wait, m.restoreSession(t))
	}
	// The tunnel asked for when connecting, then the profile's and the config's.
	var forwards []remote.Forward
	if msg.forward != nil {
		forwards = append(forwards, *msg.forward)
	}
	saved, err := profileForwards(t.profile)
	if err != nil {
		t.report("", err)
	}
	forwards = append(append(forwards, saved...), conn.ConfigForwards...)
	return tea.Batch(wait, t.startForwards(forwards))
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

func (m *Model) finishDisconnect(msg disconnected) tea.Cmd {
	t := m.find(msg.id)
	if t == nil {
		return nil
	}
	restore := t.restoreState()
	t.disconnect()
	if msg.err == nil {
		t.report("Connection closed", nil)
		return nil
	}
	t.report("", fmt.Errorf("connection closed: %w", msg.err))
	if !m.prefs.reconnect {
		return nil
	}
	return t.scheduleReconnect(0, restore, msg.err)
}

type connected struct {
	id              int
	conn            *remote.Connection
	err             error
	promptOnFailure bool
	forward         *remote.Forward
	keychainErr     error
	// retry connects again with the same options, after the user trusts the host.
	retry func() tea.Cmd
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
func (m *Model) connect(options remote.Options, p settings.Profile, t *tab, forward *remote.Forward, remember bool) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.lastGeneration++
	id := m.lastGeneration
	t.generation, t.profile, t.name = id, p, profileName(p)
	t.ctx, t.cancel, t.busy = ctx, cancel, true
	t.reconnect = reconnection{} // an attempt of the user's ends any automatic one
	t.report("Connecting…", nil)
	// The attempt shows on the session screen. Started from the sidebar, the
	// focus stays there; from anywhere else, such as the session actions or a
	// terminal that lost its connection, it goes to the actions, so the user
	// is not moved to the sidebar.
	if m.focus != sessionPane {
		m.focus = sessionActionsFocus
	}
	options.SkipSFTP = forward != nil
	options.Keepalive = m.prefs.keepalive
	secrets, account := m.secrets, profile.Endpoint(p)
	original := options // the attempt below may fill in a saved secret
	retry := func() tea.Cmd { return m.connect(original, p, t, forward, remember) }
	prompts := make(chan authPrompt)
	options.Prompt = promptThrough(id, prompts)
	dial := func() tea.Msg {
		defer close(prompts) // Dial is the only sender
		saved := false
		if secrets != nil && options.Secret == "" && options.PromptForPassword {
			if secret, err := secrets.Get(account); err == nil {
				options.Secret, saved = secret, true
			}
		}
		conn, err := remote.Dial(ctx, options)
		msg := connected{id: id, conn: conn, err: err, promptOnFailure: options.PromptForPassword, forward: forward, retry: retry}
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
	return tea.Batch(dial, waitAuthPrompt(prompts))
}

func (t *tab) disconnect() {
	t.closeTunnels()
	if t.cancel != nil {
		t.cancel()
	}
	for _, pane := range t.shells {
		_ = stopLog(pane) // what reached the screen is in the log; the connection is gone
	}
	t.shells, t.activeShell, t.showShell = nil, 0, false
	if t.transfer != nil {
		t.transfer.progress.Cancel()
	}
	t.generation, t.conn, t.busy, t.showSFTP, t.transfer, t.queue = 0, nil, false, false, nil, nil
	t.reconnect = reconnection{}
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

// trustHost saves a host key. Tests replace it so they never touch the real known_hosts.
var trustHost = remote.TrustHost

// trustHostForm shows the key of a server seen for the first time and, once
// the user trusts it, saves it to known_hosts and connects again.
func (m *Model) trustHostForm(t *tab, unknown *remote.UnknownHostError, retry func() tea.Cmd) tea.Cmd {
	return m.start(&form.Form{
		Title: "Trust this server",
		Details: []string{
			"New server: " + unknown.Host,
			unknown.Key.Type() + " " + unknown.Fingerprint(),
			"Check it with the server first. Yes saves it to ~/.ssh/known_hosts.",
		},
		OnSubmit: func([]string) (tea.Cmd, error) {
			if err := trustHost(unknown); err != nil {
				return nil, fmt.Errorf("could not save the key: %w", err)
			}
			t.report("Server key saved to known_hosts", nil)
			return retry(), nil
		},
	})
}

// authPrompt carries a keyboard-interactive round, such as a one-time code,
// from a connection attempt to the interface and the answers back.
type authPrompt struct {
	id      int
	prompt  remote.Prompt
	reply   chan<- []string // nil cancels the sign-in
	prompts <-chan authPrompt
}

// promptThrough answers prompts by handing them to the interface and waiting
// for the user, for as long as the session lasts.
func promptThrough(id int, prompts chan<- authPrompt) remote.Prompter {
	return func(ctx context.Context, p remote.Prompt) ([]string, error) {
		reply := make(chan []string, 1)
		select {
		case prompts <- authPrompt{id: id, prompt: p, reply: reply}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		select {
		case answers := <-reply:
			if answers == nil {
				return nil, remote.ErrLoginCancelled
			}
			return answers, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// waitAuthPrompt delivers the next prompt of a connection attempt, until the
// attempt ends and closes the channel.
func waitAuthPrompt(prompts <-chan authPrompt) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-prompts
		if !ok {
			return nil
		}
		p.prompts = prompts
		return p
	}
}

// authPromptForm asks the questions of a sign-in round. Hidden answers are
// typed as passwords, and nothing typed here is saved.
func (m *Model) authPromptForm(msg authPrompt) tea.Cmd {
	t := m.find(msg.id)
	if t == nil {
		msg.reply <- nil
		return nil
	}
	p := msg.prompt
	fields := make([]form.Field, len(p.Questions))
	for i, question := range p.Questions {
		label := strings.TrimSuffix(strings.TrimSpace(question), ":")
		if label == "" {
			label = "Answer"
		}
		fields[i] = form.Input(label, "", !p.Echo[i])
	}
	title := "Sign in to " + t.name
	if strings.TrimSpace(p.Name) != "" {
		title = p.Name
	}
	var details []string
	if strings.TrimSpace(p.Instruction) != "" {
		details = []string{p.Instruction}
	}
	return m.start(&form.Form{
		Title: title, Details: details, SubmitLabel: "Sign in", Fields: fields,
		OnSubmit: func(values []string) (tea.Cmd, error) {
			msg.reply <- values
			return waitAuthPrompt(msg.prompts), nil
		},
		OnCancel: func() { msg.reply <- nil },
	})
}

// countUptime moves on the stopwatch of the connected tab it belongs to. A
// tab that disconnected drops its ticks, which stops them.
func (m *Model) countUptime(id int, msg tea.Msg) tea.Cmd {
	for _, t := range m.tabs {
		if t.conn != nil && t.uptime.ID() == id {
			var cmd tea.Cmd
			t.uptime, cmd = t.uptime.Update(msg)
			return cmd
		}
	}
	return nil
}

// uptime is how long a connection has been up, in minutes at least, or ""
// for the first minute.
func uptime(d time.Duration) string {
	minutes := int(d / time.Minute)
	switch {
	case minutes < 1:
		return ""
	case minutes < 60:
		return fmt.Sprintf("%dm", minutes)
	case minutes < 24*60:
		return fmt.Sprintf("%dh %dm", minutes/60, minutes%60)
	default:
		return fmt.Sprintf("%dd %dh", minutes/(24*60), minutes/60%24)
	}
}
