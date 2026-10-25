package tui

import (
	"errors"
	"net"
	"path"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/settings"
	"ssh-client/internal/sftp"
	"ssh-client/internal/tui/components"
	"ssh-client/internal/tui/form"
)

const (
	aliasField = iota
	hostField
	portField
	userField
	keyField
	secretField
	saveField
)

const saveLabel = "Save password"

func profileFields(p settings.Profile) []form.Field {
	return []form.Field{
		form.Input("Alias", p.Alias, false).WithPlaceholder("Optional"),
		form.Input("Host", p.Host, false),
		form.Input("Port", p.Port, false),
		form.Input("User", p.User, false),
		form.Input("Private key", p.KeyPath, false).WithPlaceholder("~/.ssh/id_ed25519 (optional)"),
	}
}

func (m *Model) connectForm(p settings.Profile) tea.Cmd {
	m.showProfiles = false
	fields := append(profileFields(p), form.Input("Password/passphrase", "", true).WithPlaceholder("Optional"))
	if m.secrets != nil {
		fields = append(fields, form.Checkbox(saveLabel, true))
	}
	return m.start(&form.Form{
		Title:       "New SSH connection",
		SubmitLabel: "Connect",
		Fields:      fields,
		OnSubmit: func(values []string) (tea.Cmd, error) {
			options, profile, err := connection(values)
			if err != nil {
				return nil, err
			}
			t, err := m.addSession(profile)
			if err != nil {
				return nil, err
			}
			options.Secret = values[secretField]
			remember := len(values) > saveField && values[saveField] != ""
			return m.connect(options, profile, t, nil, remember), nil
		},
	})
}

func (m *Model) credentialForm(t *tab, label string, forward *remote.Forward) tea.Cmd {
	fields := []form.Field{form.Input(label, "", true)}
	if m.secrets != nil {
		fields = append(fields, form.Checkbox(saveLabel, true))
	}
	return m.start(&form.Form{
		Title:       "Reconnect to session",
		SubmitLabel: "Connect",
		Fields:      fields,
		OnSubmit: func(values []string) (tea.Cmd, error) {
			if values[0] == "" {
				return nil, errors.New("fill in the field")
			}
			o := connectionOptions(t.profile)
			o.Secret = values[0]
			o.PromptForPassword = true // ask again if this one is refused too
			remember := len(values) > 1 && values[1] != ""
			return m.connect(o, t.profile, t, forward, remember), nil
		},
	})
}

func (m *Model) editSession(t *tab) tea.Cmd {
	return m.start(&form.Form{
		Title:       "Edit session settings",
		SubmitLabel: "Save",
		Fields:      profileFields(t.profile),
		OnSubmit: func(values []string) (tea.Cmd, error) {
			_, profile, err := connection(values)
			if err != nil {
				return nil, err
			}
			previous := t.profile
			if err := m.store.UpdateSession(settings.Session{ID: t.savedID, Profile: profile}, previous); err != nil {
				return nil, err
			}
			var forget tea.Cmd
			if profileEndpoint(previous) != profileEndpoint(profile) {
				forget = m.forgetSecret(previous)
			}
			previous.Alias = profile.Alias
			if previous != profile {
				t.disconnect()
				m.focus = sessionPane
			}
			t.profile, t.name = profile, profileName(profile)
			t.report("Settings saved", nil)
			return forget, nil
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

// start opens the form. Each form's submit handler captures the tab it acts
// on, so a selection change before submit does not redirect it.
func (m *Model) start(f *form.Form) tea.Cmd {
	m.form = f
	return f.Start(m.modalWidth()-4, m.colors())
}

func (m *Model) formKey(key tea.KeyPressMsg) tea.Cmd {
	f := m.form
	cmd, done := f.Key(key)
	m.closeForm(f, done)
	return cmd
}

func (m *Model) submit(f *form.Form) tea.Cmd {
	cmd, done := f.Submit()
	m.closeForm(f, done)
	return cmd
}

// closeForm closes the form unless its submit handler already opened another.
func (m *Model) closeForm(f *form.Form, done bool) {
	if done && m.form == f {
		m.form = nil
	}
}

func remoteReady(t *tab) error {
	if !filesReady(t) {
		return errors.New("the remote folder is no longer available")
	}
	return nil
}

func validName(name string) error {
	if !sftp.ValidName(name) {
		return errors.New("enter a name without slashes, other than . and ..")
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
	if cursor, ok := moveCursor(key, t.cursor, len(t.entries), components.ListRows(m.layout().remote, components.FileListTop)); ok {
		t.cursor = cursor
		return nil
	}
	switch key {
	case "backspace", "left":
		return t.list(path.Dir(t.dir))
	case "r":
		return t.list(t.dir)
	case "g":
		return m.start(&form.Form{Title: "Go to folder", Fields: []form.Field{form.Input("Remote path", "", false)},
			OnSubmit: form.OneValue(func(target string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				if !path.IsAbs(target) {
					target = path.Join(t.dir, target)
				}
				return t.list(target), nil
			})})
	case "m":
		return m.start(&form.Form{Title: "Create folder", Fields: []form.Field{form.Input("Name", "", false)},
			OnSubmit: form.OneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				dir := path.Join(t.dir, name)
				return t.change("Folder created", func(c *remote.Connection) error { return c.Files.Mkdir(dir) }), nil
			})})
	case "u":
		return m.start(&form.Form{Title: "Upload file", Fields: []form.Field{form.Input("Local path", "", false)},
			OnSubmit: form.OneValue(func(source string) (tea.Cmd, error) {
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
	return t.change("Upload complete", func(c *remote.Connection) error { return c.Upload(source, dir) }), nil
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
			t.report("The selected item is neither a folder nor a regular file", nil)
		}
	case "d", "f5":
		if !e.IsFile() {
			t.report("Select a regular file to download", nil)
			return nil
		}
		dest := ""
		if m.local.dir != "" {
			candidate := filepath.Join(m.local.dir, e.Name)
			// Prefill only when the terminal can present the full path faithfully.
			if len(candidate) <= 4096 && candidate == components.SafeLine(candidate) && sftp.ValidName(e.Name) {
				dest = candidate
			}
		}
		return m.start(&form.Form{Title: "Download file", Fields: []form.Field{form.Input("Save as (local path)", dest, false)},
			OnSubmit: form.OneValue(func(dest string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				return t.operation(func(c *remote.Connection) result {
					err := c.Download(target, dest)
					return result{label: "Download complete", err: err, refreshLocal: err == nil}
				}), nil
			})})
	case "f2":
		name := e.Name
		if components.SafeLine(name) != name {
			name = ""
		}
		return m.start(&form.Form{Title: "Rename item", Fields: []form.Field{form.Input("New name", name, false)},
			OnSubmit: form.OneValue(func(name string) (tea.Cmd, error) {
				if err := errors.Join(validName(name), remoteReady(t)); err != nil {
					return nil, err
				}
				renamed := path.Join(t.dir, name)
				return t.change("Item renamed", func(c *remote.Connection) error { return c.Files.Rename(target, renamed) }), nil
			})})
	case "delete":
		title := "Delete " + e.Name
		if e.IsDir() {
			title = "Delete the folder " + e.Name
		}
		return m.start(&form.Form{Title: title,
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := remoteReady(t); err != nil {
					return nil, err
				}
				return t.change("Item deleted", func(c *remote.Connection) error { return c.Files.Remove(target, e.IsDir()) }), nil
			}})
	}
	return nil
}
