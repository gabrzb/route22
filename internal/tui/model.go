// Package tui implements the terminal interface and owns the connection tabs.
package tui

import (
	"context"
	"image"
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/stopwatch"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/timer"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

type tab struct {
	savedID     int64
	ctx         context.Context
	shells      []*shellPane
	activeShell int
	// split shows the terminal at other beside the active one, on the left
	// when otherLeft is set.
	split     bool
	other     int
	otherLeft bool
	showShell bool
	showSFTP  bool
	profile   settings.Profile
	// generation changes on every connection and is 0 while disconnected, so
	// replies from a previous connection no longer match the tab.
	generation int
	name       string
	cancel     context.CancelFunc
	conn       *remote.Connection
	tunnels    []*remote.Tunnel
	// recentTunnels are the tunnels last opened by hand, the latest first.
	recentTunnels []string
	savedTunnels  []settings.Tunnel
	browser       remoteBrowser
	busy          bool
	notice        notice
	transfer      *transfer     // the download or upload running, if any
	queue         []transferJob // transfers waiting for the one running
	reconnect     reconnection
	uptime        stopwatch.Model // since the connection opened, ticking each minute to redraw
	// startup is set when a connection opens with a startup command for its
	// first terminal to run.
	startup bool
}

type Model struct {
	launchFrame    int
	shellCommand   bool // Ctrl+] was pressed in a terminal; the next key is a command
	shellScrolling bool // Ctrl+] [ scrolls the terminal history with the keyboard
	lightTerminal  bool
	background     color.Color // the terminal's background, once it answers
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
	toasts         []notice // expiring notices shown, kept until they expire
	noticeDeadline time.Time
	ctx            context.Context
	tabs           []*tab
	active         int
	lastGeneration int
	width          int
	height         int
	themes         []theme.Theme // built in first, then the user's own
	theme          int           // index in themes
	themesDir      string        // where the user's themes are saved; "" keeps them in memory
	themeProblems  []error       // theme files left out when loading
	themeManager   *themeManager // nil while the theme manager is closed
	themeEditor    *themeEditor  // nil while no theme is being edited
	form           *form.Form
	preview        *viewport.Model
	title          string
	help           *viewport.Model
	prefs          preferences
	lastClick      time.Time         // when the terminal was last clicked, to tell double clicks
	lastClickCell  image.Point       // and where
	open           *settings.Profile // where to connect once the app starts
	broadcast      bool              // typing reaches every open terminal
	mouseHeld      int               // the button held in a terminal for its program, plus one; 0 for none
	snippets       *snippetPicker    // nil while the snippets are closed
	tunnelList     *tunnelPicker     // nil while the tunnels are closed
	knownHosts     *knownHostsPicker // nil while known_hosts is closed
	lockHash       string            // the lock password's hash; "" without one
	locked         bool              // the lock screen hides the app
	lockInput      textinput.Model
	lockErr        string
	lastInput      time.Time // when the user last typed or used the mouse
	idleWaiting    bool      // the timer of the automatic lock is running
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
	prefs, err := loadPreferences(store)
	if err != nil {
		return nil, err
	}
	lockHash, err := store.Setting(lockSetting)
	if err != nil {
		return nil, err
	}
	m := &Model{ctx: ctx, store: store, secrets: secrets, width: 80, height: 24, prefs: prefs}
	for _, session := range sessions {
		recent, err := store.RecentTunnels(session.ID)
		if err != nil {
			return nil, err
		}
		saved, err := store.Tunnels(session.ID)
		if err != nil {
			return nil, err
		}
		m.tabs = append(m.tabs, &tab{savedID: session.ID, profile: session.Profile, name: profileName(session.Profile),
			recentTunnels: recent, savedTunnels: saved})
	}
	m.lockHash = lockHash
	m.themesDir = store.ThemesDir()
	m.loadThemes()
	m.theme = m.themeIndex(theme.CurrentName(name))
	return m, nil
}

func (m *Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if !m.prefs.noLaunch {
		m.launchFrame = 1
		cmds = append(cmds, nextLaunchFrame())
	}
	// The launch picks its look by the background too, even when the theme
	// does not.
	if m.currentTheme().FollowsBackground() || !m.prefs.noLaunch {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	if m.open != nil {
		cmds = append(cmds, m.openDestination(*m.open))
		m.open = nil
	}
	if m.lockHash != "" {
		cmds = append(cmds, m.lock())
	}
	return tea.Batch(cmds...)
}

// OpenOnStart makes the app connect to dest as it starts, as the command line asks.
func (m *Model) OpenOnStart(dest settings.Profile) { m.open = &dest }

// openDestination connects to dest, reusing the session it names: by alias
// when only a name was given, or by host, port and user. A saved server with
// that alias gets a session; anything else becomes a new saved session.
func (m *Model) openDestination(dest settings.Profile) tea.Cmd {
	onlyName := dest.Port == "" && dest.User == "" && dest.KeyPath == ""
	same := func(p settings.Profile) bool {
		if onlyName && p.Alias != "" && strings.EqualFold(p.Alias, dest.Host) {
			return true
		}
		return p.Host == dest.Host && p.Port == dest.Port && p.User == dest.User &&
			(dest.KeyPath == "" || p.KeyPath == dest.KeyPath)
	}
	for i, t := range m.tabs {
		if same(t.profile) {
			m.active = i
			return m.resumeSession(t)
		}
	}
	m.loadProfiles()
	for _, p := range m.profiles {
		if same(p) {
			dest = p
			break
		}
	}
	t, err := m.addSession(dest)
	if err != nil {
		m.reportSettings(err)
		return nil
	}
	return m.resumeSession(t)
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

type secretStore interface {
	Get(account string) (string, error)
	Set(account, secret string) error
	Delete(account string) error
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

	m.noteInput(msg)
	cmd := m.update(msg)
	if !m.hasWork() {
		m.activity = nil
	} else if m.activity == nil {
		activity := spinner.New(spinner.WithSpinner(spinner.MiniDot))
		m.activity = &activity
		cmd = tea.Batch(cmd, activity.Tick)
	}
	return m, tea.Batch(cmd, m.noticeTimer(), m.idleTimer(), m.loadVisibleLocalMetadata())
}

func (m *Model) hasWork() bool {
	if m.local.busy {
		return true
	}
	for _, t := range m.tabs {
		if t.busy || t.openingShell() {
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
		m.setBackground(msg)
	case tea.WindowSizeMsg:
		m.resize(msg)
	case localResult:
		return m.finishLocal(msg)
	case localMetadataResult:
		m.finishLocalMetadata(msg)
	case connected:
		return m.finishConnect(msg)
	case authPrompt:
		return m.authPromptForm(msg)
	case forwardStopped:
		m.finishForward(msg)
	case sftpOpened:
		return m.finishSFTPOpen(msg)
	case disconnected:
		return m.finishDisconnect(msg)
	case timer.TickMsg:
		return m.countReconnect(msg)
	case stopwatch.StartStopMsg:
		return m.countUptime(msg.ID, msg)
	case stopwatch.TickMsg:
		return m.countUptime(msg.ID, msg)
	case timer.TimeoutMsg:
		return m.retryConnect(msg)
	case idleElapsed:
		return m.lockIfIdle()
	case editorClosed:
		return m.finishEditing(msg)
	case result:
		return m.finishOperation(msg)
	case shellOpened:
		return m.finishShellOpen(msg)
	case tea.KeyPressMsg:
		return m.keyPress(msg)
	case tea.MouseClickMsg:
		return m.mouseEvent(msg)
	case tea.MouseWheelMsg:
		return m.mouseEvent(msg)
	case tea.MouseMotionMsg:
		return m.mouseEvent(msg)
	case tea.MouseReleaseMsg:
		return m.mouseEvent(msg)
	case tea.PasteMsg:
		return m.paste(msg)
	}
	return nil
}

func (m *Model) browsing() bool {
	t := m.current()
	return t != nil && t.showSFTP && !t.showShell
}

func (m *Model) openPreview(title, content string, truncated bool) {
	if m.hasOverlay() {
		return
	}
	v := viewport.New()
	v.SoftWrap = true
	v.SetContent(components.SafePreview(content))
	m.preview = &v
	m.resizeViewport(m.preview)
	m.title = title
	if truncated {
		m.title += " · first 64 KiB"
	}
}

func (m *Model) resizeViewport(v *viewport.Model) {
	v.SetWidth(m.dialogWidth())
	v.SetHeight(max(1, m.layout().main.Dy()-5))
}

func (m *Model) setBackground(msg tea.BackgroundColorMsg) {
	m.lightTerminal = !msg.IsDark()
	m.background = msg.Color
	if m.form != nil {
		m.form.SetStyles(m.colors())
	}
	if m.help != nil {
		m.resizeHelp()
	}
	m.profileSearch.SetStyles(theme.InputStyles(m.colors()))
}

func (m *Model) resize(msg tea.WindowSizeMsg) {
	m.width, m.height = msg.Width, msg.Height
	if m.form != nil {
		m.form.Resize(m.modalWidth() - 4)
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
}
