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

type field struct {
	label string
	input textinput.Model
}

// submitFunc receives the field values. An error keeps the form open and shows it.
type submitFunc func(values []string) (tea.Cmd, error)

type form struct {
	session     *tab // the tab that opened the form
	title       string
	detail      string
	submitLabel string
	fields      []field
	focus       int
	confirmYes  bool
	err         error
	onSubmit    submitFunc
}

// oneValue adapts a handler for a form with a single required field.
func oneValue(handle func(value string) (tea.Cmd, error)) submitFunc {
	return func(values []string) (tea.Cmd, error) {
		if values[0] == "" {
			return nil, errors.New("preencha o campo")
		}
		return handle(values[0])
	}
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
	return m.start(&form{
		title:       "Nova conexão SSH",
		detail:      "Senhas e passphrases ficam fora dos perfis.",
		submitLabel: "Conectar",
		fields:      append(profileFields(p), secret),
		onSubmit: func(values []string) (tea.Cmd, error) {
			options, profile, err := connection(values)
			if err != nil {
				return nil, err
			}
			t, err := m.addSession(profile)
			if err != nil {
				return nil, err
			}
			options.Secret = values[len(values)-1]
			return m.connect(options, profile, t, nil), nil
		},
	})
}

func (m *Model) credentialForm(t *tab, label string, forward *remote.Forward) tea.Cmd {
	return m.start(&form{
		session:     t,
		title:       "Reconectar à sessão",
		detail:      profileDetails(t.profile),
		submitLabel: "Conectar",
		fields:      []field{input(label, "", true)},
		onSubmit: oneValue(func(secret string) (tea.Cmd, error) {
			o := connectionOptions(t.profile)
			o.Secret = secret
			return m.connect(o, t.profile, t, forward), nil
		}),
	})
}

func (m *Model) editSession(t *tab) tea.Cmd {
	detail := ""
	if t.conn != nil {
		detail = "Mudar host, porta, usuário ou chave encerra a conexão."
	}
	return m.start(&form{
		session:     t,
		title:       "Editar configuração da sessão",
		detail:      detail,
		submitLabel: "Salvar",
		fields:      profileFields(t.profile),
		onSubmit: func(values []string) (tea.Cmd, error) {
			_, profile, err := connection(values)
			if err != nil {
				return nil, err
			}
			previous := t.profile
			if err := m.store.UpdateSession(settings.Session{ID: t.savedID, Profile: profile}, previous); err != nil {
				return nil, err
			}
			previous.Alias = profile.Alias
			if previous != profile {
				t.disconnect()
				m.focus = sessionPane
			}
			t.profile, t.name = profile, profileName(profile)
			t.report("Configuração salva", nil)
			return nil, nil
		},
	})
}

func connection(values []string) (remote.Options, settings.Profile, error) {
	o := remote.Options{
		Host:    strings.TrimSpace(values[hostField]),
		Port:    strings.TrimSpace(values[portField]),
		User:    strings.TrimSpace(values[userField]),
		KeyPath: values[keyField],
	}
	address, err := o.Address()
	if err != nil {
		return o, settings.Profile{}, err
	}
	host, port, err := net.SplitHostPort(address)
	return o, settings.Profile{Host: host, Port: port, User: o.User, KeyPath: o.KeyPath, Alias: strings.TrimSpace(values[aliasField])}, err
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

func (m *Model) start(f *form) tea.Cmd {
	if f.session == nil {
		// A form acts on the tab that opened it, even if the selection changes before submit.
		f.session = m.current()
	}
	if f.submitLabel == "" {
		f.submitLabel = "Confirmar"
	}
	m.form = f
	f.resize(m.modalWidth() - 4)
	f.setStyles(m.colors())
	if len(f.fields) > 0 {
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
		// Past the last field, focus goes to the submit button; on the buttons it stays.
		if f.focus >= cancel {
			return nil
		}
		if f.focus == cancel-1 {
			return f.moveFocus(submit)
		}
		return f.moveFocus(f.focus + 1)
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
	values := make([]string, len(f.fields))
	for i := range f.fields {
		values[i] = f.fields[i].input.Value()
	}
	cmd, err := f.onSubmit(values)
	if err != nil {
		f.err = err
		return nil
	}
	for i := range f.fields {
		if f.fields[i].input.EchoMode == textinput.EchoPassword {
			f.fields[i].input.Reset()
		}
	}
	if m.form == f {
		m.form = nil
	}
	return cmd
}

// remoteReady reports whether the remote folder a form was opened on can still be used.
func remoteReady(t *tab) error {
	if !filesReady(t) {
		return errors.New("a pasta remota já não está disponível")
	}
	return nil
}

func validName(name string) error {
	if !sftp.ValidName(name) {
		return errors.New("informe um nome sem barras, diferente de . e ..")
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
		return m.start(&form{title: "Ir para pasta", detail: t.dir, fields: []field{input("Caminho remoto", "", false)},
			onSubmit: oneValue(func(target string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				if !path.IsAbs(target) {
					target = path.Join(t.dir, target)
				}
				return t.list(target), nil
			})})
	case "m":
		return m.start(&form{title: "Criar pasta", detail: t.dir, fields: []field{input("Nome", "", false)},
			onSubmit: oneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				dir := path.Join(t.dir, name)
				return t.change("Pasta criada", func(c *remote.Connection) error { return c.Files.Mkdir(dir) }), nil
			})})
	case "u":
		return m.start(&form{title: "Enviar arquivo", detail: "Destino: " + t.dir, fields: []field{input("Caminho local", "", false)},
			onSubmit: oneValue(func(source string) (tea.Cmd, error) {
				return m.upload(t, source)
			})})
	default:
		if len(t.entries) > 0 {
			return m.entryKey(t, t.entries[t.cursor], key)
		}
	}
	return nil
}

func (m *Model) upload(t *tab, source string) (tea.Cmd, error) {
	if err := remoteReady(t); err != nil {
		return nil, err
	}
	dir := t.dir
	return t.change("Upload concluído", func(c *remote.Connection) error { return c.Upload(source, dir) }), nil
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
				return result{label: e.Name, preview: &filePreview{content, truncated}, err: err}
			})
		default:
			t.report("O item selecionado não é uma pasta nem um arquivo regular", nil)
		}
	case "d", "f5":
		if !e.IsFile() {
			t.report("Selecione um arquivo regular para baixar", nil)
			return nil
		}
		dest := ""
		if m.local.dir != "" {
			candidate := filepath.Join(m.local.dir, e.Name)
			// Prefill only when the terminal can present the full path faithfully.
			if len(candidate) <= 4096 && candidate == safeLine(candidate) && sftp.ValidName(e.Name) {
				dest = candidate
			}
		}
		return m.start(&form{title: "Baixar arquivo", detail: target, fields: []field{input("Destino local (com nome)", dest, false)},
			onSubmit: oneValue(func(dest string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				return t.operation(func(c *remote.Connection) result {
					err := c.Download(target, dest)
					return result{label: "Download concluído", err: err, refreshLocal: err == nil}
				}), nil
			})})
	case "f2":
		name := e.Name
		if safeLine(name) != name {
			name = ""
		}
		return m.start(&form{title: "Renomear item", detail: target, fields: []field{input("Novo nome", name, false)},
			onSubmit: oneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				renamed := path.Join(t.dir, name)
				return t.change("Item renomeado", func(c *remote.Connection) error { return c.Files.Rename(target, renamed) }), nil
			})})
	case "delete":
		title := "Excluir arquivo"
		if e.IsDir() {
			title = "Excluir pasta vazia"
		}
		return m.start(&form{title: title, detail: target,
			onSubmit: func([]string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				return t.change("Item excluído", func(c *remote.Connection) error { return c.Files.Remove(target, e.IsDir()) }), nil
			}})
	}
	return nil
}
