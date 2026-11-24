package tui

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/remote"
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
	session := &tab{conn: new(remote.Connection), ctx: ctx, generation: 1}
	m := &Model{ctx: ctx, width: 96, height: 30, tabs: []*tab{session}}
	defer session.closeTunnels()
	for _, spec := range []string{"L " + freePort(t) + ":db:5432", "D " + freePort(t)} {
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
}

func TestProfileTunnelsAreCheckedAndKeptOnePerLine(t *testing.T) {
	got, err := parseTunnels(" L 8080:localhost:80 ;; d 1080 ")
	if err != nil || got != "L 127.0.0.1:8080:localhost:80\nD 127.0.0.1:1080" {
		t.Fatalf("parseTunnels = %q, %v", got, err)
	}
	if _, err := parseTunnels("L 8080"); err == nil {
		t.Fatal("an invalid tunnel should be refused")
	}
}
