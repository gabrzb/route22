package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/form"
)

type forwardStopped struct {
	id     int
	tunnel *remote.Tunnel
	err    error
}

// tunnelHelp explains the syntax of a tunnel, which follows ssh's options.
const tunnelHelp = "L [bind:]port:host:port reaches host through the server, R [bind:]port:host:port " +
	"opens a port on the server that reaches host from here, and D [bind:]port is a SOCKS5 proxy. " +
	"Without a bind address the port is open on loopback only; * opens it on every address."

// tunnelForm asks for a tunnel and opens it, connecting first when needed.
func (m *Model) tunnelForm(t *tab) tea.Cmd {
	if t == nil || t.busy {
		return nil
	}
	return m.start(&form.Form{
		Title:       "Open TCP tunnel",
		SubmitLabel: "Open tunnel",
		Details:     []string{tunnelHelp},
		Fields:      []form.Field{form.Input("Tunnel", "", false).WithPlaceholder("L 8080:localhost:80")},
		OnSubmit:    form.OneValue(func(spec string) (tea.Cmd, error) { return m.openTunnel(t, spec) }),
	})
}

// maxRecentTunnels is how many tunnels opened by hand a session remembers.
const maxRecentTunnels = 5

// openTunnel opens a tunnel typed or picked from the recent ones, connecting
// first when needed, and puts it first among the session's recent tunnels.
func (m *Model) openTunnel(t *tab, spec string) (tea.Cmd, error) {
	forward, err := remote.ParseForward(spec)
	if err != nil {
		return nil, err
	}
	var cmd tea.Cmd
	if t.conn != nil {
		if cmd, err = t.startForward(forward); err != nil {
			return nil, err
		}
	} else {
		cmd = m.connect(connectionOptions(t.profile), t.profile, t, &forward, false)
	}
	recent := slices.DeleteFunc(slices.Clone(t.recentTunnels), func(s string) bool { return s == forward.Spec() })
	t.recentTunnels = append([]string{forward.Spec()}, recent[:min(len(recent), maxRecentTunnels-1)]...)
	m.reportSettings(m.store.SaveRecentTunnels(t.savedID, t.recentTunnels))
	return cmd, nil
}

// recentTunnelAction is the session action that reopens the recent tunnel at index i.
func recentTunnelAction(i int) string { return "recent:" + strconv.Itoa(i) }

// reopenTunnelAction opens the recent tunnel a session action names,
// reporting false for any other action.
func (m *Model) reopenTunnelAction(key string) (tea.Cmd, bool) {
	index, ok := strings.CutPrefix(key, "recent:")
	i, err := strconv.Atoi(index)
	t := m.current()
	if !ok || err != nil || t == nil || i < 0 || i >= len(t.recentTunnels) {
		return nil, false
	}
	cmd, err := m.openTunnel(t, t.recentTunnels[i])
	if err != nil {
		t.report("", err)
	}
	return cmd, true
}

// tunnelOpen reports whether the session has a tunnel open for spec.
func (t *tab) tunnelOpen(spec string) bool {
	return slices.ContainsFunc(t.tunnels, func(x *remote.Tunnel) bool { return x.Forward().Spec() == spec })
}

func (t *tab) startForward(forward remote.Forward) (tea.Cmd, error) {
	tunnel, err := t.conn.ListenForward(t.ctx, forward)
	if err != nil {
		return nil, err
	}
	t.tunnels = append(t.tunnels, tunnel)
	t.report("Tunnel active: "+tunnel.String(), nil)
	id := t.generation
	return func() tea.Msg { return forwardStopped{id, tunnel, tunnel.Serve()} }, nil
}

// startForwards opens several tunnels, reporting the ones that fail.
func (t *tab) startForwards(forwards []remote.Forward) tea.Cmd {
	var cmds []tea.Cmd
	var failed []error
	for _, f := range forwards {
		serve, err := t.startForward(f)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", f.Spec(), err))
		}
		cmds = append(cmds, serve)
	}
	if len(failed) > 0 {
		t.report("", errors.Join(failed...))
	} else if len(forwards) > 1 {
		t.report(fmt.Sprintf("%d tunnels active", len(t.tunnels)), nil)
	}
	return tea.Batch(cmds...)
}

func (t *tab) closeTunnel(tunnel *remote.Tunnel) {
	if i := slices.Index(t.tunnels, tunnel); i >= 0 {
		tunnel.Close()
		t.tunnels = slices.Delete(t.tunnels, i, i+1)
		t.report("Tunnel closed: "+tunnel.String(), nil)
	}
}

func (t *tab) closeTunnels() {
	for _, tunnel := range t.tunnels {
		tunnel.Close()
	}
	t.tunnels = nil
}

func (m *Model) finishForward(msg forwardStopped) {
	t := m.find(msg.id)
	if t == nil || !slices.Contains(t.tunnels, msg.tunnel) {
		return
	}
	t.tunnels = slices.DeleteFunc(t.tunnels, func(x *remote.Tunnel) bool { return x == msg.tunnel })
	if msg.err != nil {
		t.report("", fmt.Errorf("tunnel %s closed: %w", msg.tunnel, msg.err))
	}
}

// tunnelAction is the session action that closes the tunnel at index i.
func tunnelAction(i int) string { return "tunnel:" + strconv.Itoa(i) }

// closeTunnelAction closes the tunnel a session action names, reporting
// false for any other action.
func (m *Model) closeTunnelAction(key string) bool {
	index, ok := strings.CutPrefix(key, "tunnel:")
	i, err := strconv.Atoi(index)
	t := m.current()
	if !ok || err != nil || t == nil || i < 0 || i >= len(t.tunnels) {
		return false
	}
	t.closeTunnel(t.tunnels[i])
	return true
}

// profileForwards reads the tunnels a profile opens with each connection,
// one per line.
func profileForwards(p settings.Profile) ([]remote.Forward, error) {
	var forwards []remote.Forward
	for _, line := range strings.Split(p.Forwards, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		f, err := remote.ParseForward(line)
		if err != nil {
			return nil, err
		}
		forwards = append(forwards, f)
	}
	return forwards, nil
}
