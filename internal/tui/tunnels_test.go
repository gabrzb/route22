package tui

import (
	"context"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("loopback TCP unavailable: %v", err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestSessionsKeepSeveralTunnels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	session := &tab{conn: new(remote.Connection), ctx: ctx, generation: 1, savedID: 7}
	m := &Model{ctx: ctx, store: store, width: 96, height: 30, tabs: []*tab{session}}
	defer session.closeTunnels()
	local, socks := "L 127.0.0.1:"+freePort(t)+":db:5432", "D 127.0.0.1:"+freePort(t)
	for _, spec := range []string{local, socks} {
		m.tunnelForm(session)
		m.form.Fields[0].SetValue(spec)
		m.submit(m.form)
	}
	if len(session.tunnels) != 2 || m.form != nil {
		t.Fatalf("tunnels = %d, form error = %v", len(session.tunnels), m.form)
	}
	var closeActions []sessionAction
	for _, a := range m.sessionActions() {
		if strings.HasPrefix(a.key, "tunnel:") {
			closeActions = append(closeActions, a)
		}
	}
	if len(closeActions) != 2 || !strings.Contains(closeActions[1].label, "SOCKS5") {
		t.Fatalf("each tunnel should have a close action: %+v", closeActions)
	}
	m.activateSessionAction(closeActions[0])
	if len(session.tunnels) != 1 || !strings.Contains(session.tunnels[0].String(), "SOCKS5") {
		t.Fatal("closing a tunnel should keep the others")
	}

	// The closed tunnel is offered again, the open one is not, and both are saved.
	if saved, err := store.RecentTunnels(7); err != nil || !slices.Equal(saved, []string{socks, local}) {
		t.Fatalf("saved recent tunnels = %q, %v", saved, err)
	}
	var reopen []sessionAction
	for _, a := range m.sessionActions() {
		if strings.HasPrefix(a.key, "recent:") {
			reopen = append(reopen, a)
		}
	}
	if len(reopen) != 1 || reopen[0].label != "Reopen tunnel "+local {
		t.Fatalf("only the closed tunnel should be offered again: %+v", reopen)
	}
	m.activateSessionAction(reopen[0])
	if len(session.tunnels) != 2 || session.recentTunnels[0] != local {
		t.Fatalf("reopening should open the tunnel and make it the latest: %q", session.recentTunnels)
	}
}

func TestFormTunnelsAndVariablesAreSeparatedBySemicolons(t *testing.T) {
	values := make([]string, commandField+1)
	values[hostField] = "h"
	values[tunnelsField] = " L 8080:localhost:80 ;; d 1080 "
	values[envField] = "LANG=C.UTF-8; ;TZ=UTC"
	o, p, err := connection(values)
	if err != nil || p.Forwards != "L 127.0.0.1:8080:localhost:80\nD 127.0.0.1:1080" || p.Env != "LANG=C.UTF-8\nTZ=UTC" {
		t.Fatalf("connection = %+v, %v", p, err)
	}
	if len(o.Env) != 2 || o.Env[1] != "TZ=UTC" {
		t.Fatalf("options env = %q", o.Env)
	}
	values[tunnelsField] = "L 8080"
	if _, _, err := connection(values); err == nil {
		t.Fatal("an invalid tunnel should be refused")
	}
}
