// Package tui implements the terminal interface and owns the connection tabs.
package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

type tab struct {
	savedID   int64
	ctx       context.Context
	shell     *shellPane
	showShell bool
	showSFTP  bool
	profile   settings.Profile
	// generation changes on every connection and is 0 while disconnected, so
	// replies from a previous connection no longer match the tab.
	generation int
	name       string
	cancel     context.CancelFunc
	conn       *remote.Connection
	tunnel     *remote.Tunnel
	dir        string
	entries    []sftp.Entry
	cursor     int
	busy       bool
	notice     notice
}

type Model struct {
	launchFrame    int
	lightTerminal  bool
	activity       *spinner.Model
	actionKey      string
	focus          focusArea
	local          localBrowser
	store          *settings.Store
	profiles       []settings.Profile
	profileIndex   int // position in visibleProfiles
	profileSearch  textinput.Model
	secrets        secretStore // nil disables saved passwords
	showProfiles   bool
	settingsNotice notice
	noticeDeadline time.Time
	ctx            context.Context
	tabs           []*tab
	active         int
	lastGeneration int
	width          int
	height         int
	theme          int
	form           *form
	preview        *viewport.Model
	title          string
	help           *viewport.Model
}

func New(ctx context.Context, store *settings.Store, secrets secretStore) (*Model, error) {
	name, err := store.Theme()
	if err != nil {
		return nil, err
	}
	sessions, err := store.Sessions()
	if err != nil {
		return nil, err
	}
	m := &Model{ctx: ctx, store: store, secrets: secrets, width: 80, height: 24}
	for _, session := range sessions {
		m.tabs = append(m.tabs, &tab{savedID: session.ID, profile: session.Profile, name: profileName(session.Profile)})
	}
	for i, theme := range themes {
		if theme.name == name {
			m.theme = i
			break
		}
	}
	return m, nil
}

func (m *Model) Init() tea.Cmd {
	m.launchFrame = 1
	if m.theme != 0 {
		return tea.Batch(nextLaunchFrame(), tea.RequestBackgroundColor)
	}
	return nextLaunchFrame()
}

func (m *Model) current() *tab {
	if len(m.tabs) == 0 {
		return nil
	}
	return m.tabs[m.active]
}

// find returns the tab whose current connection has the given generation.
func (m *Model) find(generation int) *tab {
	for _, t := range m.tabs {
		if t.generation == generation {
			return t
		}
	}
	return nil
}

type connected struct {
	id              int
	conn            *remote.Connection
	err             error
	promptOnFailure bool
	forward         *remote.Forward
	keychainErr     error
}

// secretStore keeps passwords and passphrases outside the settings database.
type secretStore interface {
	Get(account string) (string, error)
	Set(account, secret string) error
	Delete(account string) error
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

// result reports a finished remote operation. A listing sets dir and entries.
type result struct {
	id           int
	label        string
	dir          string
	entries      []sftp.Entry
	err          error
	refreshErr   error
	preview      *filePreview // set when the operation read a file to show
	refreshLocal bool
}

// connect dials in the background. remember says whether a typed secret should be
// kept in the keychain after it works; when false, any saved one is removed.
func (m *Model) connect(options remote.Options, profile settings.Profile, t *tab, forward *remote.Forward, remember bool) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.lastGeneration++
	id := m.lastGeneration
	t.generation, t.profile, t.name = id, profile, profileName(profile)
	t.ctx, t.cancel, t.busy = ctx, cancel, true
	t.report("Conectando…", nil)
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
	t.shell, t.showShell = nil, false
	t.generation, t.conn, t.busy, t.showSFTP = 0, nil, false, false
	t.dir, t.entries, t.cursor = "", nil, 0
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

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tick, ok := msg.(spinner.TickMsg); ok {
		if m.activity == nil || tick.ID != m.activity.ID() {
			return m, nil
		}
		next, cmd := m.activity.Update(tick)
		m.activity = &next
		return m, cmd
	}

	// Shell output is the busiest message and changes neither busy state nor local files.
	if output, ok := msg.(shellOutput); ok {
		return m, tea.Batch(m.updateShell(output), m.noticeTimer())
	}

	cmd := m.update(msg)
	if !m.hasWork() {
		m.activity = nil
	} else if m.activity == nil {
		activity := spinner.New(spinner.WithSpinner(spinner.MiniDot))
		m.activity = &activity
		cmd = tea.Batch(cmd, activity.Tick)
	}
	return m, tea.Batch(cmd, m.noticeTimer(), m.loadVisibleLocalMetadata())
}

func (m *Model) hasWork() bool {
	if m.local.busy {
		return true
	}
	for _, t := range m.tabs {
		if t.busy {
			return true
		}
	}
	return false
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case launchTick:
		return m.advanceLaunch()
	case tea.BackgroundColorMsg:
		m.lightTerminal = !msg.IsDark()
		if m.form != nil {
			m.form.setStyles(m.colors())
		}
		if m.help != nil {
			m.resizeHelp()
		}
		m.profileSearch.SetStyles(inputStyles(m.colors()))
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.form != nil {
			m.form.resize(m.modalWidth() - 4)
		}
		if m.preview != nil {
			m.resizeViewport(m.preview)
		}
		if m.help != nil {
			m.resizeHelp()
		}
		if m.showProfiles {
			m.resizeProfileSearch()
		}
		m.resizeShells()
	case localResult:
		return m.finishLocal(msg)
	case localMetadataResult:
		m.local.metadataPending = false
		if m.local.listing == msg.listing {
			for index, metadata := range msg.entries {
				m.local.metadata[index] = metadata
			}
		}
	case connected:
		t := m.find(msg.id)
		if t == nil {
			return nil
		}
		t.busy = false
		t.conn = msg.conn
		t.report("Conectado", msg.err)
		if msg.keychainErr != nil && msg.err == nil {
			t.report("", fmt.Errorf("conectado, mas a senha não foi salva: %w", msg.keychainErr))
		}
		if t.conn == nil {
			t.disconnect()
			if msg.promptOnFailure && t == m.current() && !m.overlay() {
				switch {
				case errors.Is(msg.err, remote.ErrPasswordRequired):
					return m.credentialForm(t, "Senha SSH", msg.forward)
				case errors.Is(msg.err, remote.ErrPassphraseRequired):
					return m.credentialForm(t, "Passphrase da chave", msg.forward)
				case errors.Is(msg.err, remote.ErrSecretRejected):
					label := "Senha SSH"
					if t.profile.KeyPath != "" {
						label = "Passphrase da chave"
					}
					cmd := m.credentialForm(t, label, msg.forward)
					m.form.err = errors.New("a senha não foi aceita, digite novamente")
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
	case forwardStopped:
		m.finishForward(msg)
	case sftpOpened:
		t := m.find(msg.id)
		if t != nil {
			t.busy = false
			if msg.err != nil {
				t.report("", fmt.Errorf("SFTP indisponível: %w", msg.err))
				return nil
			}
			t.conn.Files, t.conn.Home = msg.files, msg.home
			if t == m.current() && !m.overlay() && !m.shellFocused() {
				return m.openSFTP(t)
			}
		}
	case disconnected:
		if t := m.find(msg.id); t != nil {
			t.disconnect()
			if msg.err != nil {
				t.report("", fmt.Errorf("conexão encerrada: %w", msg.err))
			} else {
				t.report("Conexão encerrada", nil)
			}
		}
	case result:
		var refresh tea.Cmd
		if msg.refreshLocal {
			refresh = m.refreshLocal()
		}
		t := m.find(msg.id)
		if t == nil || t.conn == nil {
			return refresh
		}
		t.busy = false
		t.report(msg.label, msg.err)
		if msg.refreshErr != nil {
			t.report("", fmt.Errorf("%s. Falha ao atualizar a lista: %w", msg.label, msg.refreshErr))
		}
		if t.conn.Files != nil && t.conn.Files.Err() != nil {
			m.closeSFTP(t)
			return refresh
		}
		if msg.dir != "" && msg.err == nil && msg.refreshErr == nil {
			if msg.dir != t.dir {
				t.cursor = 0
			}
			t.dir, t.entries = msg.dir, msg.entries
			t.cursor = min(t.cursor, max(0, len(t.entries)-1))
		}
		if msg.preview != nil && msg.err == nil && m.current() == t && t.showSFTP && m.focus == remotePane {
			m.openPreview(msg.label, msg.preview.content, msg.preview.truncated)
		}
		return refresh
	case shellOpened:
		return m.finishShellOpen(msg)
	case tea.KeyPressMsg:
		if m.launchFrame != 0 {
			m.launchFrame = 0
			if msg.String() == "esc" {
				return nil
			}
		}
		if m.shellFocused() {
			m.shellKey(msg)
			return nil
		}
		if msg.String() == "ctrl+c" {
			return tea.Quit
		}
		if !m.fitsTerminal() && msg.String() != "esc" {
			if msg.String() == "q" && !m.overlay() {
				return tea.Quit
			}
			return nil
		}
		if m.help != nil {
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "f1" || msg.String() == "q" {
				m.help = nil
				return nil
			}
			var cmd tea.Cmd
			*m.help, cmd = m.help.Update(msg)
			return cmd
		}
		if (m.form != nil && msg.String() == "f1") || (m.form == nil && msg.String() == "?") {
			m.openHelp()
			return nil
		}
		if m.form != nil {
			return m.formKey(msg)
		}
		if m.preview != nil {
			if msg.String() == "esc" || msg.String() == "q" {
				m.preview = nil
				return nil
			}
			var cmd tea.Cmd
			*m.preview, cmd = m.preview.Update(msg)
			return cmd
		}

		if m.showProfiles {
			return m.profileKey(msg)
		}
		return m.key(msg.String())
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		if m.help != nil {
			var cmd tea.Cmd
			*m.help, cmd = m.help.Update(msg)
			return cmd
		}
		if click, ok := msg.(tea.MouseClickMsg); ok {
			if m.footerHelpClicked(click.Mouse()) {
				m.openHelp()
				return nil
			}
			if m.form != nil {
				return m.dialogClick(click.Mouse())
			}
		}
		if !m.overlay() {
			return m.mouse(msg.(tea.MouseMsg))
		}
	case tea.PasteMsg:
		if m.help != nil {
			return nil
		}
		if m.shellFocused() {
			m.pasteShell(msg.Content)
			return nil
		}
		if m.form != nil {
			if in := m.form.focusedInput(); in != nil {
				var cmd tea.Cmd
				*in, cmd = in.Update(msg)
				return cmd
			}
		}
		if m.showProfiles && m.preview == nil {
			return m.updateProfileSearch(msg)
		}
	}
	return nil
}

func (m *Model) key(key string) tea.Cmd {
	t := m.current()
	switch key {
	case "n":
		return m.connectForm(settings.Profile{Port: "22"})
	case "p":
		return m.openProfiles()
	case "q":
		return tea.Quit
	case "t":
		m.theme = (m.theme + 1) % len(themes)
		err := m.store.SaveTheme(themes[m.theme].name)
		m.reportSettings(err)
		if err == nil {
			m.settingsNotice = newNotice("Tema: "+themes[m.theme].name, nil)
		}
		if m.theme != 0 {
			return tea.RequestBackgroundColor
		}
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
		if t != nil && (t.conn != nil || t.busy) {
			return m.start(&form{title: "Desconectar sessão",
				onSubmit: func([]string) (tea.Cmd, error) {
					t.disconnect()
					t.report("Sessão desconectada", nil)
					return nil, nil
				}})
		}
	case "s":
		return m.openShell(t)
	case "l":
		return m.toggleForward(t)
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
			if t != nil && t.conn != nil && t.conn.Files != nil && !t.busy {
				return m.fileKey(t, key)
			}
		}
	}
	return nil
}

func (m *Model) browsing() bool {
	t := m.current()
	return t != nil && t.showSFTP && !t.showShell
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
		t.report("Abrindo SFTP…", nil)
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
	if t.dir == "" && !t.busy {
		remote = t.list(t.conn.Home)
	}
	return tea.Batch(local, remote)
}

func (m *Model) openPreview(title, content string, truncated bool) {
	if m.overlay() {
		return
	}
	v := viewport.New()
	v.SoftWrap = true
	v.SetContent(safePreview(content))
	m.preview = &v
	m.resizeViewport(m.preview)
	m.title = title
	if truncated {
		m.title += " · primeiros 64 KiB"
	}
}

func (m *Model) resizeViewport(v *viewport.Model) {
	v.SetWidth(m.dialogWidth())
	v.SetHeight(max(1, m.layout().main.Dy()-5))
}

func (m *Model) sessionKey(t *tab, key string) tea.Cmd {
	if t == nil {
		return nil
	}
	if cursor, ok := moveCursor(key, m.active, len(m.tabs), listRows(m.layout().sidebar, shortListTop)); ok {
		m.active = cursor
		return nil
	}
	switch key {
	case "enter":
		return m.resumeSession(t)
	case "delete":
		return m.start(&form{title: "Excluir sessão e perfil salvo",
			onSubmit: func([]string) (tea.Cmd, error) {
				if err := m.store.DeleteSession(settings.Session{ID: t.savedID, Profile: t.profile}); err != nil {
					return nil, err
				}
				m.closeTab(t)
				return m.forgetSecret(t.profile), nil
			}})
	}
	return nil
}

func (t *tab) operation(work func(*remote.Connection) result) tea.Cmd {
	t.busy = true
	t.report("Operação em andamento…", nil)
	id, c := t.generation, t.conn
	return func() tea.Msg {
		r := work(c)
		r.id = id
		return r
	}
}

func (t *tab) list(dir string) tea.Cmd {
	return t.operation(func(c *remote.Connection) result {
		canonical, err := c.Files.RealPath(dir)
		if err != nil {
			return result{err: err}
		}
		files, err := c.Files.ReadDir(canonical)
		return result{dir: canonical, entries: files, label: fmt.Sprintf("%d itens", len(files)), err: err}
	})
}

func (t *tab) change(label string, work func(*remote.Connection) error) tea.Cmd {
	dir := t.dir
	return t.operation(func(c *remote.Connection) result {
		if err := work(c); err != nil {
			return result{err: err}
		}
		files, err := c.Files.ReadDir(dir)
		return result{dir: dir, entries: files, label: label, refreshErr: err}
	})
}

// closeSFTP forgets a channel that failed, keeping SSH open so SFTP can be reopened.
func (m *Model) closeSFTP(t *tab) {
	t.conn.Files = nil
	t.dir, t.entries, t.cursor = "", nil, 0
	if t.showSFTP && m.current() == t {
		m.focus = sessionPane
	}
	t.showSFTP = false
}

type filePreview struct {
	content   string
	truncated bool
}

func filesReady(t *tab) bool {
	return t != nil && t.conn != nil && t.conn.Files != nil && !t.busy && t.dir != ""
}
