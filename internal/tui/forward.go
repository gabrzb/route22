package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
	"ssh-client/internal/tui/form"
)

type forwardStopped struct {
	id     int
	tunnel *remote.Tunnel
	err    error
}

func (m *Model) toggleForward(t *tab) tea.Cmd {
	if t == nil {
		return nil
	}
	if t.tunnel != nil {
		t.tunnel.Close()
		t.tunnel = nil
		t.report("Túnel TCP encerrado", nil)
		return nil
	}
	if t.busy {
		return nil
	}
	return m.start(&form.Form{
		Title:       "Abrir túnel TCP",
		SubmitLabel: "Abrir túnel",
		Fields: []form.Field{
			form.Input("Porta local", "", false),
			form.Input("Host de destino", "127.0.0.1", false),
			form.Input("Porta de destino", "", false),
		},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			forward, err := remote.NewForward(values[0], values[1], values[2])
			if err != nil {
				return nil, err
			}
			if t.conn != nil {
				return t.startForward(forward)
			}
			options := connectionOptions(t.profile)
			options.PromptForPassword = true
			return m.connect(options, t.profile, t, &forward, false), nil
		},
	})
}

func (t *tab) startForward(forward remote.Forward) (tea.Cmd, error) {
	tunnel, err := t.conn.ListenForward(t.ctx, forward)
	if err != nil {
		return nil, err
	}
	t.tunnel = tunnel
	t.report("Túnel TCP ativo", nil)
	id := t.generation
	return func() tea.Msg { return forwardStopped{id, tunnel, tunnel.Serve()} }, nil
}

func (m *Model) finishForward(msg forwardStopped) {
	if t := m.find(msg.id); t != nil && t.tunnel == msg.tunnel {
		t.tunnel = nil
		if msg.err != nil {
			t.report("", fmt.Errorf("túnel TCP encerrado: %w", msg.err))
		}
	}
}
