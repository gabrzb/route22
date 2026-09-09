package tui

import (
	"errors"
	"path"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
)

type action int

const (
	connectAction action = iota
	closeAction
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
	profile settings.Profile
	action  action
	title   string
	detail  string
	target  string
	fields  []field
	focus   int
	err     error
}

func input(label, value string, password bool) field {
	in := textinput.New()
	in.CharLimit = 4096
	in.KeyMap.Paste.SetEnabled(false)
	in.SetValue(value)
	if password {
		in.EchoMode = textinput.EchoPassword
	}
	return field{label: label, input: in}
}

func (f *form) resize(width int) {
	for i := range f.fields {
		f.fields[i].input.SetWidth(max(1, min(70, width-7)))
	}
}

func (m *Model) connectForm(p settings.Profile) tea.Cmd {
	m.showProfiles = false
	return m.start(connectAction, "Nova conexão SSH", "Servidores autenticados ficam em Salvos. Senhas não são gravadas.", "", []field{
		input("Host", p.Host, false), input("Porta", p.Port, false), input("Usuário", p.User, false),
		input("Chave privada (opcional)", p.KeyPath, false), input("Senha ou passphrase (opcional)", "", true),
	})
}

func (m *Model) start(a action, title, detail, target string, fields []field) tea.Cmd {
	f := &form{action: a, title: title, detail: detail, fields: fields, target: target}
	m.form = f
	f.resize(m.width)
	for i := range fields {
		fields[i].input.SetStyles(textinput.DefaultStyles(m.theme != 2))
	}
	if len(fields) > 0 {
		return f.fields[0].input.Focus()
	}
	return nil
}

func (m *Model) formKey(key tea.KeyPressMsg) tea.Cmd {
	f := m.form
	switch key.String() {
	case "esc":
		m.form = nil
	case "tab", "shift+tab":
		count := len(f.fields)
		if count == 0 {
			return nil
		}
		f.fields[f.focus].input.Blur()
		delta := 1
		if key.String() == "shift+tab" {
			delta = count - 1
		}
		f.focus = (f.focus + delta) % count
		return f.fields[f.focus].input.Focus()
	case "enter":
		return m.submit(f)
	default:
		if len(f.fields) > 0 {
			var cmd tea.Cmd
			f.fields[f.focus].input, cmd = f.fields[f.focus].input.Update(key)
			return cmd
		}
	}
	return nil
}

func (m *Model) submit(f *form) tea.Cmd {
	if f.action == forgetAction {
		m.form = nil
		m.settingsErr = m.store.DeleteProfile(f.profile)
		if m.settingsErr == nil {
			m.loadProfiles()
		}
		return nil
	}
	if f.action == connectAction {
		o := remote.Options{
			Host:    strings.TrimSpace(f.fields[0].input.Value()),
			Port:    strings.TrimSpace(f.fields[1].input.Value()),
			User:    strings.TrimSpace(f.fields[2].input.Value()),
			KeyPath: f.fields[3].input.Value(),
			Secret:  f.fields[4].input.Value(),
		}
		if _, err := o.Address(); err != nil {
			f.err = err
			return nil
		}
		f.fields[4].input.Reset()
		m.form = nil
		return m.connect(o)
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
	m.form = nil

	t := m.current()
	dir := t.dir
	switch f.action {
	case closeAction:
		m.closeTab()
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
		return t.change("Upload concluído", func(c *remote.Connection) error {
			return c.Upload(value, dir)
		})
	case downloadAction:
		return t.operation(10*time.Minute, func(c *remote.Connection) result {
			return result{label: "Download concluído", err: c.Download(f.target, value)}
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
	switch key {
	case "up", "k":
		t.cursor = max(0, t.cursor-1)
	case "down", "j":
		t.cursor = min(max(0, len(t.entries)-1), t.cursor+1)
	case "pgup":
		t.cursor = max(0, t.cursor-m.rows())
	case "pgdown":
		t.cursor = min(max(0, len(t.entries)-1), t.cursor+m.rows())
	case "home":
		t.cursor = 0
	case "end":
		t.cursor = max(0, len(t.entries)-1)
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
			return t.operation(30*time.Second, func(c *remote.Connection) result {
				content, truncated, err := c.Preview(target)
				return result{label: e.Name, preview: content, truncated: truncated, view: true, err: err}
			})
		default:
			t.report("O item selecionado não é uma pasta nem um arquivo regular", nil)
		}
	case "d":
		if e.IsFile() {
			// Require a local destination chosen by the user, independent of the remote name.
			return m.start(downloadAction, "Baixar arquivo", target, target, []field{input("Destino local (com nome)", "", false)})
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
