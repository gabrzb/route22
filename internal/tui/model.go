// Package tui implements the terminal interface and owns the connection tabs.
package tui

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

type tab struct {
	id      int
	name    string
	cancel  context.CancelFunc
	conn    *remote.Connection
	dir     string
	entries []sftp.Entry
	cursor  int
	busy    bool
	notice  string
	failed  bool
}

type Model struct {
	store        *settings.Store
	profiles     []settings.Profile
	profileIndex int
	showProfiles bool
	showHelp     bool
	settingsErr  error
	ctx          context.Context
	tabs         []*tab
	active       int
	nextID       int
	width        int
	height       int
	theme        int
	form         *form
	preview      *viewport.Model
	title        string
}

func New(ctx context.Context, store *settings.Store) (*Model, error) {
	name, err := store.Theme()
	if err != nil {
		return nil, err
	}
	m := &Model{ctx: ctx, store: store, width: 80, height: 24}
	for i, theme := range themes {
		if theme.name == name {
			m.theme = i
			break
		}
	}
	return m, nil
}

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) current() *tab {
	if len(m.tabs) == 0 {
		return nil
	}
	return m.tabs[m.active]
}

func (m *Model) find(id int) *tab {
	for _, t := range m.tabs {
		if t.id == id {
			return t
		}
	}
	return nil
}

func (t *tab) report(message string, err error) {
	t.failed = err != nil
	t.notice = message
	if err != nil {
		t.notice = err.Error()
	}
}

type connected struct {
	id      int
	conn    *remote.Connection
	err     error
	profile settings.Profile
}

type disconnected struct {
	id  int
	err error
}

type result struct {
	id        int
	label     string
	dir       string
	entries   []sftp.Entry
	err       error
	refresh   error
	preview   string
	view      bool
	truncated bool
}

type shellFinished struct {
	id  int
	err error
}

func (m *Model) connect(options remote.Options) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.nextID++
	id := m.nextID
	address, _ := options.Address()
	host, port, _ := net.SplitHostPort(address)
	profile := settings.Profile{Host: host, Port: port, User: options.User, KeyPath: options.KeyPath}
	t := &tab{id: id, name: options.User + "@" + address, cancel: cancel, busy: true, notice: "Conectando…"}
	m.tabs = append(m.tabs, t)
	m.active = len(m.tabs) - 1
	return func() tea.Msg {
		conn, err := remote.Dial(ctx, options)
		return connected{id: id, conn: conn, err: err, profile: profile}
	}
}

func (m *Model) closeTab() {
	m.tabs[m.active].cancel()
	m.tabs = append(m.tabs[:m.active], m.tabs[m.active+1:]...)
	m.active = max(0, min(m.active, len(m.tabs)-1))
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.form != nil {
			m.form.resize(m.width)
		}
		if m.preview != nil {
			m.preview.SetWidth(max(1, m.width-4))
			m.preview.SetHeight(max(1, m.height-8))
		}
	case connected:
		t := m.find(msg.id)
		if t == nil {
			return m, nil
		}
		t.busy = false
		t.conn = msg.conn
		t.report("Conectado", msg.err)
		if t.conn != nil {
			m.settingsErr = m.store.SaveProfile(msg.profile)
			if m.showProfiles && m.settingsErr == nil {
				m.loadProfiles()
			}
		}
		if t.conn != nil {
			id, conn := t.id, t.conn
			wait := func() tea.Msg { return disconnected{id, conn.Wait()} }
			if conn.Files != nil {
				return m, tea.Batch(wait, t.list(conn.Home))
			}
			return m, wait
		}
	case disconnected:
		if t := m.find(msg.id); t != nil {
			t.conn = nil
			t.busy = false
			t.dir, t.entries = "", nil
			if msg.err != nil {
				t.report("", fmt.Errorf("conexão encerrada: %w", msg.err))
			} else {
				t.report("Conexão encerrada", nil)
			}
		}
	case result:
		t := m.find(msg.id)
		if t == nil || t.conn == nil {
			return m, nil
		}
		t.busy = false
		t.report(msg.label, msg.err)
		if msg.refresh != nil {
			t.report("", fmt.Errorf("%s. Falha ao atualizar a lista: %w", msg.label, msg.refresh))
		}
		if msg.dir != "" && msg.err == nil && msg.refresh == nil {
			if msg.dir != t.dir {
				t.cursor = 0
			}
			t.dir, t.entries = msg.dir, msg.entries
			t.cursor = min(t.cursor, max(0, len(t.entries)-1))
		}
		if msg.view && msg.err == nil && m.current() == t && m.form == nil && !m.showHelp && !m.showProfiles {
			v := viewport.New(viewport.WithWidth(max(1, m.width-4)), viewport.WithHeight(max(1, m.height-8)))
			v.SoftWrap = true
			v.SetContent(safePreview(msg.preview))
			m.preview = &v
			m.title = msg.label
			if msg.truncated {
				m.title += " · primeiros 64 KiB"
			}
		}
	case shellFinished:
		if t := m.find(msg.id); t != nil && t.conn != nil {
			t.report("Sessão de terminal encerrada", msg.err)
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.form != nil {
			return m, m.formKey(msg)
		}
		if m.preview != nil {
			if msg.String() == "esc" || msg.String() == "q" {
				m.preview = nil
				return m, nil
			}
			var cmd tea.Cmd
			*m.preview, cmd = m.preview.Update(msg)
			return m, cmd
		}
		if m.showHelp {
			if msg.String() == "esc" || msg.String() == "?" {
				m.showHelp = false
			}
			return m, nil
		}
		if m.showProfiles {
			return m, m.profileKey(msg.String())
		}
		return m, m.key(msg.String())
	case tea.PasteMsg:
		if m.form != nil && len(m.form.fields) > 0 {
			f := m.form
			var cmd tea.Cmd
			f.fields[f.focus].input, cmd = f.fields[f.focus].input.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *Model) key(key string) tea.Cmd {
	t := m.current()
	switch key {
	case "n":
		return m.connectForm(settings.Profile{Port: "22"})
	case "p":
		m.showProfiles = true
		m.loadProfiles()
	case "?":
		m.showHelp = true
	case "q":
		return tea.Quit
	case "t":
		m.theme = (m.theme + 1) % len(themes)
		m.settingsErr = m.store.SaveTheme(themes[m.theme].name)
	case "tab":
		if t != nil {
			m.active = (m.active + 1) % len(m.tabs)
		}
	case "shift+tab":
		if t != nil {
			m.active = (m.active + len(m.tabs) - 1) % len(m.tabs)
		}
	case "x":
		if t != nil {
			return m.start(closeAction, "Desconectar", t.name, "", nil)
		}
	case "s":
		if t != nil && t.conn != nil && !t.busy {
			return tea.Exec(&remote.Shell{Connection: t.conn}, func(err error) tea.Msg {
				return shellFinished{id: t.id, err: err}
			})
		}
	default:
		if t != nil && t.conn != nil && t.conn.Files != nil && !t.busy {
			return m.fileKey(t, key)
		}
	}
	return nil
}

func (t *tab) operation(timeout time.Duration, work func(*remote.Connection) result) tea.Cmd {
	t.busy = true
	t.report("Operação em andamento…", nil)
	id, c := t.id, t.conn
	return func() tea.Msg {
		c.Deadline(time.Now().Add(timeout))
		defer c.Deadline(time.Time{})
		r := work(c)
		r.id = id
		return r
	}
}

func (t *tab) list(dir string) tea.Cmd {
	return t.operation(30*time.Second, func(c *remote.Connection) result {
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
	return t.operation(10*time.Minute, func(c *remote.Connection) result {
		if err := work(c); err != nil {
			return result{err: err}
		}
		files, err := c.Files.ReadDir(dir)
		return result{dir: dir, entries: files, label: label, refresh: err}
	})
}

func safeLine(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 32, r >= 127 && r <= 159:
			return '�'
		case r == 0x061c, r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return '�'
		default:
			return r
		}
	}, s)
}

func safePreview(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = safeLine(strings.ReplaceAll(line, "\t", "    "))
	}
	return strings.Join(lines, "\n")
}
