package tui

import (
	"errors"
	"net"
	"path"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

type action int

const (
	connectAction action = iota
	authenticateAction
	editSessionAction
	deleteSessionAction
	disconnectAction
	forwardAction
	localGotoAction
	gotoAction
	mkdirAction
	renameAction
	deleteFileAction
	deleteDirAction
	uploadAction
	downloadAction
	forgetAction
)

type field struct {
	label string
	input textinput.Model
}

type form struct {
	session    *tab
	forward    *remote.Forward
	profile    settings.Profile
	action     action
	title      string
	detail     string
	target     string
	fields     []field
	focus      int
	confirmYes bool
	err        error
}

func (f *form) isConfirmation() bool { return len(f.fields) == 0 }

func (f *form) focusedInput() *textinput.Model {
	if f.focus >= len(f.fields) {
		return nil
	}
	return &f.fields[f.focus].input
}

func (f *form) moveFocus(index int) tea.Cmd {
	if in := f.focusedInput(); in != nil {
		in.Blur()
	}
	f.focus = index
	if in := f.focusedInput(); in != nil {
		return in.Focus()
	}
	return nil
}

func input(label, value string, password bool) field {
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 4096
	in.KeyMap.Paste.SetEnabled(false)
	in.SetValue(value)
	if password {
		in.EchoMode = textinput.EchoPassword
	}
	return field{label: label, input: in}
}

const formLabelWidth = 24

func formColumns(width int) bool { return width >= 48 }

func (f *form) resize(width int) {
	gutter := 2
	if formColumns(width) {
		gutter = formLabelWidth
	}
	for i := range f.fields {
		f.fields[i].input.SetWidth(max(1, min(70, width-gutter-1)))
	}
}

const (
	aliasField = iota
	hostField
	portField
	userField
	keyField
)

func profileFields(p settings.Profile) []field {
	alias := input("Alias", p.Alias, false)
	alias.input.Placeholder = "Nome opcional da sessão"
	host := input("Host", p.Host, false)
	host.input.Placeholder = "Endereço do servidor"
	user := input("Usuário", p.User, false)
	user.input.Placeholder = "Login no servidor"
	key := input("Chave privada", p.KeyPath, false)
	key.input.Placeholder = "~/.ssh/id_ed25519 (opcional)"
	return []field{alias, host, input("Porta", p.Port, false), user, key}
}

func (m *Model) connectForm(p settings.Profile) tea.Cmd {
	m.showProfiles = false
	secret := input("Senha ou passphrase", "", true)
	secret.input.Placeholder = "Opcional"
	fields := append(profileFields(p), secret)
	return m.start(connectAction, "Nova conexão SSH", "Senhas e passphrases ficam fora dos perfis.", "", fields)
}

func (m *Model) credentialForm(t *tab, label string, forward *remote.Forward) tea.Cmd {
	cmd := m.start(authenticateAction, "Reconectar à sessão", profileDetails(t.profile), "", []field{input(label, "", true)})
	m.form.session = t
	m.form.forward = forward
	return cmd
}

func (m *Model) editSession(t *tab) tea.Cmd {
	detail := ""
	if t.conn != nil {
		detail = "Mudar host, porta, usuário ou chave encerra a conexão."
	}
	cmd := m.start(editSessionAction, "Editar configuração da sessão", detail, "", profileFields(t.profile))
	m.form.session = t
	return cmd
}

func (f *form) connection() (remote.Options, settings.Profile, error) {
	o := remote.Options{
		Host:    strings.TrimSpace(f.fields[hostField].input.Value()),
		Port:    strings.TrimSpace(f.fields[portField].input.Value()),
		User:    strings.TrimSpace(f.fields[userField].input.Value()),
		KeyPath: f.fields[keyField].input.Value(),
	}
	address, err := o.Address()
	if err != nil {
		return o, settings.Profile{}, err
	}
	host, port, err := net.SplitHostPort(address)
	return o, settings.Profile{Host: host, Port: port, User: o.User, KeyPath: o.KeyPath, Alias: strings.TrimSpace(f.fields[aliasField].input.Value())}, err
}

func (f *form) setStyles(p palette) {
	text := colorStyle(nil)
	placeholder := colorStyle(p.muted).Faint(true)
	styles := textinput.Styles{
		Focused: textinput.StyleState{Text: text, Placeholder: placeholder},
		Blurred: textinput.StyleState{Text: text, Placeholder: placeholder},
		Cursor:  textinput.CursorStyle{Shape: tea.CursorBlock},
	}
	for i := range f.fields {
		f.fields[i].input.SetStyles(styles)
	}
}

func (m *Model) start(a action, title, detail, target string, fields []field) tea.Cmd {
	// A form acts on the tab that opened it, even if the selection changes before submit.
	f := &form{session: m.current(), action: a, title: title, detail: detail, fields: fields, target: target}
	m.form = f
	f.resize(m.modalWidth() - 4)
	f.setStyles(m.colors())
	if len(fields) > 0 {
		return f.fields[0].input.Focus()
	}
	return nil
}

func (m *Model) formKey(key tea.KeyPressMsg) tea.Cmd {
	f := m.form
	name := key.String()
	if f.isConfirmation() {
		return m.confirmationKey(name)
	}
	cancel := len(f.fields)
	submit := cancel + 1
	focusCount := submit + 1
	switch name {
	case "esc":
		m.form = nil
		return nil
	case "tab":
		return f.moveFocus((f.focus + 1) % focusCount)
	case "shift+tab":
		return f.moveFocus((f.focus + focusCount - 1) % focusCount)
	case "up":
		return f.moveFocus((min(f.focus, cancel) + cancel - 1) % cancel)
	case "down":
		return f.moveFocus((min(f.focus, cancel-1) + 1) % cancel)
	}

	if in := f.focusedInput(); in != nil {
		if name == "enter" {
			return m.submit(f)
		}
		var cmd tea.Cmd
		*in, cmd = in.Update(key)
		return cmd
	}
	switch name {
	case "left":
		return f.moveFocus(cancel)
	case "right":
		return f.moveFocus(submit)
	case "enter", "space":
		if f.focus == submit {
			return m.submit(f)
		}
		m.form = nil
	}
	return nil
}

func (m *Model) submit(f *form) tea.Cmd {
	if f.action == forwardAction {
		return m.submitForward(f)
	}
	if f.action == forgetAction {
		m.form = nil
		err := m.store.DeleteProfile(f.profile)
		m.reportSettings(err)
		if err == nil {
			m.loadProfiles()
		}
		return nil
	}
	if f.action == connectAction || f.action == editSessionAction {
		options, profile, err := f.connection()
		if err != nil {
			f.err = err
			return nil
		}
		t := f.session
		if f.action == editSessionAction {
			previous := t.profile
			if err := m.store.UpdateSession(settings.Session{ID: t.savedID, Profile: profile}, previous); err != nil {
				f.err = err
				return nil
			}
			previous.Alias = profile.Alias
			if previous != profile {
				t.disconnect()
				m.focus = sessionPane
			}
			t.profile, t.name = profile, profileName(profile)
			m.form = nil
			t.report("Configuração salva", nil)
			return nil
		}
		t, err = m.addSession(profile)
		if err != nil {
			f.err = err
			return nil
		}
		secret := &f.fields[len(f.fields)-1].input
		options.Secret = secret.Value()
		secret.Reset()
		m.form = nil
		return m.connect(options, profile, t, nil)
	}

	var value string
	if len(f.fields) > 0 {
		value = f.fields[0].input.Value()
		if value == "" {
			f.err = errors.New("preencha o campo")
			return nil
		}
	}
	if (f.action == mkdirAction || f.action == renameAction) && !sftp.ValidName(value) {
		f.err = errors.New("informe um nome sem barras, diferente de . e ..")
		return nil
	}
	if f.action == authenticateAction {
		t := f.session
		o := connectionOptions(t.profile)
		o.Secret = value
		f.fields[0].input.Reset()
		m.form = nil
		return m.connect(o, t.profile, t, f.forward)
	}
	t := f.session
	switch f.action {
	case deleteSessionAction:
		if err := m.store.DeleteSession(settings.Session{ID: t.savedID, Profile: t.profile}); err != nil {
			f.err = err
			return nil
		}
		m.form = nil
		m.closeTab(t)
		return nil
	case disconnectAction:
		m.form = nil
		t.disconnect()
		t.report("Sessão desconectada", nil)
		return nil
	case localGotoAction:
		target, err := remote.ExpandHome(value)
		if err != nil {
			f.err = err
			return nil
		}
		if !filepath.IsAbs(target) && m.local.dir != "" {
			target = filepath.Join(m.local.dir, target)
		}
		m.form = nil
		return m.loadLocal(target)
	}
	if !filesReady(t) {
		f.err = errors.New("a pasta remota já não está disponível")
		return nil
	}
	m.form = nil
	dir := t.dir
	switch f.action {
	case gotoAction:
		if !path.IsAbs(value) {
			value = path.Join(dir, value)
		}
		return t.list(value)
	case mkdirAction:
		return t.change("Pasta criada", func(c *remote.Connection) error {
			return c.Files.Mkdir(path.Join(dir, value))
		})
	case renameAction:
		return t.change("Item renomeado", func(c *remote.Connection) error {
			return c.Files.Rename(f.target, path.Join(dir, value))
		})
	case deleteFileAction, deleteDirAction:
		return t.change("Item excluído", func(c *remote.Connection) error {
			return c.Files.Remove(f.target, f.action == deleteDirAction)
		})
	case uploadAction:
		if len(f.fields) == 0 {
			value = f.target
		}
		return t.change("Upload concluído", func(c *remote.Connection) error {
			return c.Upload(value, dir)
		})
	case downloadAction:
		return t.operation(func(c *remote.Connection) result {
			err := c.Download(f.target, value)
			return result{label: "Download concluído", err: err, refreshLocal: err == nil}
		})
	}
	return nil
}

func (m *Model) fileKey(t *tab, key string) tea.Cmd {
	if t.dir == "" {
		if key == "r" {
			return t.list(t.conn.Home)
		}
		return nil
	}
	if cursor, ok := moveCursor(key, t.cursor, len(t.entries), listRows(m.layout().remote, fileListTop)); ok {
		t.cursor = cursor
		return nil
	}
	switch key {
	case "backspace", "left":
		return t.list(path.Dir(t.dir))
	case "r":
		return t.list(t.dir)
	case "g":
		return m.start(gotoAction, "Ir para pasta", t.dir, "", []field{input("Caminho remoto", "", false)})
	case "m":
		return m.start(mkdirAction, "Criar pasta", t.dir, "", []field{input("Nome", "", false)})
	case "u":
		return m.start(uploadAction, "Enviar arquivo", "Destino: "+t.dir, "", []field{input("Caminho local", "", false)})
	default:
		if len(t.entries) > 0 {
			return m.entryKey(t, t.entries[t.cursor], key)
		}
	}
	return nil
}

func (m *Model) entryKey(t *tab, e sftp.Entry, key string) tea.Cmd {
	target := path.Join(t.dir, e.Name)
	switch key {
	case "enter":
		switch {
		case e.IsDir():
			return t.list(target)
		case e.IsFile():
			return t.operation(func(c *remote.Connection) result {
				content, truncated, err := c.Preview(target)
				return result{label: e.Name, preview: content, truncated: truncated, view: true, err: err}
			})
		default:
			t.report("O item selecionado não é uma pasta nem um arquivo regular", nil)
		}
	case "d", "f5":
		if e.IsFile() {
			dest := ""
			if m.local.dir != "" {
				candidate := filepath.Join(m.local.dir, e.Name)
				// Prefill only when the terminal can present the full path faithfully.
				if len(candidate) <= 4096 && candidate == safeLine(candidate) && sftp.ValidName(e.Name) {
					dest = candidate
				}
			}
			return m.start(downloadAction, "Baixar arquivo", target, target, []field{input("Destino local (com nome)", dest, false)})
		}
		t.report("Selecione um arquivo regular para baixar", nil)
	case "f2":
		name := e.Name
		if safeLine(name) != name {
			name = ""
		}
		return m.start(renameAction, "Renomear item", target, target, []field{input("Novo nome", name, false)})
	case "delete":
		if e.IsDir() {
			return m.start(deleteDirAction, "Excluir pasta vazia", target, target, nil)
		}
		return m.start(deleteFileAction, "Excluir arquivo", target, target, nil)
	}
	return nil
}

func filesReady(t *tab) bool {
	return t != nil && t.conn != nil && t.conn.Files != nil && !t.busy && t.dir != ""
}
