package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/remote"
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
	cmd := m.start(forwardAction, "Abrir túnel TCP", "Escuta local em 127.0.0.1. O destino é acessado pelo servidor SSH.", "", []field{
		input("Porta local", "", false),
		input("Host de destino", "127.0.0.1", false),
		input("Porta de destino", "", false),
	})
	m.form.session = t
	return cmd
}

func (m *Model) submitForward(f *form) tea.Cmd {
	forward, err := remote.NewForward(f.fields[0].input.Value(), f.fields[1].input.Value(), f.fields[2].input.Value())
	if err != nil {
		f.err = err
		return nil
	}
	t := f.session
	if t.conn != nil {
		cmd, err := t.startForward(forward)
		if err != nil {
			f.err = err
			return nil
		}
		m.form = nil
		return cmd
	}
	m.form = nil
	options := connectionOptions(t.profile)
	options.PromptForPassword = true
	return m.connect(options, t.profile, t, &forward)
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
