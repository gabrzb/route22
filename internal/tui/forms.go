package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/form"
)

const (
	aliasField = iota
	hostField
	portField
	userField
	keyField
	groupField
	agentField
	tunnelsField
	envField
	commandField
	secretField
	saveField
)

const saveLabel = "Save password"

func profileFields(p settings.Profile) []form.Field {
	return []form.Field{
		form.Input("Alias", p.Alias, false).WithPlaceholder("Optional"),
		form.Input("Host", p.Host, false).WithPlaceholder("Address or ~/.ssh/config alias"),
		form.Input("Port", p.Port, false).WithPlaceholder("22 or from ~/.ssh/config"),
		form.Input("User", p.User, false).WithPlaceholder("From ~/.ssh/config or yours"),
		form.Input("Private key", p.KeyPath, false).WithPlaceholder("Optional: agent and ~/.ssh keys"),
		form.Input("Group", p.Group, false).WithPlaceholder("Optional, such as Production"),
		form.Checkbox("Forward ssh-agent", p.ForwardAgent),
		form.Input("Tunnels", strings.ReplaceAll(p.Forwards, "\n", "; "), false).WithPlaceholder("Optional: L 8080:localhost:80; D 1080"),
		form.Input("Environment", strings.ReplaceAll(p.Env, "\n", "; "), false).WithPlaceholder("Optional: LANG=C.UTF-8; TZ=UTC"),
		form.Input("Startup command", p.Command, false).WithPlaceholder("Optional: run in the first terminal"),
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
			o.Secret = values[0] // PromptForPassword asks again if this one is refused too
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
			if !sameDestination(previous, profile) {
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
		Host:         strings.TrimSpace(values[hostField]),
		Port:         strings.TrimSpace(values[portField]),
		User:         strings.TrimSpace(values[userField]),
		KeyPath:      values[keyField],
		ForwardAgent: values[agentField] != "",
	}
	// An empty port or user comes from ~/.ssh/config or the defaults when connecting,
	// so the profile keeps them empty and follows later config changes.
	host, port, err := o.Normalize()
	if err != nil {
		return o, settings.Profile{}, err
	}
	o.Host, o.Port = host, port
	forwards, err := parseTunnels(values[tunnelsField])
	if err != nil {
		return o, settings.Profile{}, err
	}
	env, err := parseEnv(values[envField])
	if err != nil {
		return o, settings.Profile{}, err
	}
	o.Env = envList(env)
	return o, settings.Profile{Host: host, Port: port, User: o.User, KeyPath: o.KeyPath, Alias: strings.TrimSpace(values[aliasField]),
		ForwardAgent: o.ForwardAgent, Forwards: forwards, Env: env, Command: strings.TrimSpace(values[commandField]),
		Group: strings.TrimSpace(values[groupField])}, nil
}

// start opens the form. Each form's submit handler captures the tab it acts
// on, so a selection change before submit does not redirect it.
func (m *Model) start(f *form.Form) tea.Cmd {
	if m.form != nil && m.form != f {
		m.closeForm(m.form, true) // the new form replaces it, as a cancel
	}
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
// A form that closes without a successful submit runs its OnCancel.
func (m *Model) closeForm(f *form.Form, done bool) {
	if !done || m.form != f {
		return
	}
	m.form = nil
	if !f.Submitted() && f.OnCancel != nil {
		f.OnCancel()
	}
}

// sameDestination reports whether both profiles connect the same way. Other
// options, such as the alias, change without closing the connection, and
// take effect on the next connection or terminal.
func sameDestination(a, b settings.Profile) bool {
	return a.Host == b.Host && a.Port == b.Port && a.User == b.User && a.KeyPath == b.KeyPath
}

// parseTunnels checks the tunnels typed in a profile, separated by ";", and
// returns them one per line, as the profile keeps them.
func parseTunnels(value string) (string, error) {
	var specs []string
	for _, spec := range strings.Split(value, ";") {
		if spec = strings.TrimSpace(spec); spec == "" {
			continue
		}
		f, err := remote.ParseForward(spec)
		if err != nil {
			return "", err
		}
		specs = append(specs, f.Spec())
	}
	return strings.Join(specs, "\n"), nil
}

// parseEnv checks the NAME=value variables typed in a profile, separated by
// ";", and returns them one per line, as the profile keeps them.
func parseEnv(value string) (string, error) {
	var vars []string
	for _, kv := range strings.Split(value, ";") {
		if kv = strings.TrimSpace(kv); kv == "" {
			continue
		}
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return "", fmt.Errorf("%q: write variables as NAME=value", kv)
		}
		vars = append(vars, kv)
	}
	return strings.Join(vars, "\n"), nil
}

// envList splits a profile's variables, one per line.
func envList(env string) []string {
	if env == "" {
		return nil
	}
	return strings.Split(env, "\n")
}
