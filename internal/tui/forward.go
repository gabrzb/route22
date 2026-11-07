package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/form"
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
		t.report("TCP tunnel closed", nil)
		return nil
	}
	if t.busy {
		return nil
	}
	return m.start(&form.Form{
		Title:       "Open TCP tunnel",
		SubmitLabel: "Open tunnel",
		Fields: []form.Field{
			form.Input("Local port", "", false),
			form.Input("Destination host", "127.0.0.1", false),
			form.Input("Destination port", "", false),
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
	t.report("TCP tunnel active", nil)
	id := t.generation
	return func() tea.Msg { return forwardStopped{id, tunnel, tunnel.Serve()} }, nil
}

func (m *Model) finishForward(msg forwardStopped) {
	if t := m.find(msg.id); t != nil && t.tunnel == msg.tunnel {
		t.tunnel = nil
		if msg.err != nil {
			t.report("", fmt.Errorf("TCP tunnel closed: %w", msg.err))
		}
	}
}
