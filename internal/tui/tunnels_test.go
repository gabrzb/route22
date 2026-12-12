package tui

import (
	"context"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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

	// Both tunnels are remembered; the closed one is offered again in the list.
	if saved, err := store.RecentTunnels(7); err != nil || !slices.Equal(saved, []string{socks, local}) {
		t.Fatalf("saved recent tunnels = %q, %v", saved, err)
	}
	m.openTunnelList(session)
	press := func(code rune, mod tea.KeyMod) { m.tunnelListKey(tea.KeyPressMsg{Code: code, Mod: mod}) }
	items := m.tunnelList.visible(session)
	if len(items) != 2 || !items[0].open || !items[1].recent || items[1].open || items[1].Spec != local {
		t.Fatalf("the list should hold the open tunnel, then the closed one: %+v", items)
	}
	press(tea.KeyDown, 0)
	press(tea.KeyEnter, 0)
	if len(session.tunnels) != 2 || session.recentTunnels[0] != local || m.tunnelList.index != 0 {
		t.Fatalf("Enter should open the tunnel, make it the latest and follow it: %q", session.recentTunnels)
	}

	// Ctrl+E saves a recent tunnel under a name, and the list shows it saved.
	press('e', tea.ModCtrl)
	m.form.Fields[0].SetValue("database")
	m.submit(m.form)
	items = m.tunnelList.visible(session)
	if len(items) != 2 || items[0].Name != "database" || items[0].ID == 0 || !items[0].open || m.tunnelList.index != 0 {
		t.Fatalf("the saved tunnel should replace the recent one: %+v", items)
	}
	press(tea.KeyEnter, 0)
	if session.tunnelOpen(local) {
		t.Fatal("Enter on an open tunnel should close it")
	}

	// Delete asks before forgetting a saved tunnel.
	press(tea.KeyDelete, 0)
	m.form.Key(tea.KeyPressMsg{Code: tea.KeyRight})
	m.submit(m.form)
	if saved, err := store.Tunnels(7); err != nil || saved != nil || session.savedTunnels != nil {
		t.Fatalf("Delete should remove the saved tunnel: %+v, %v", saved, err)
	}
	m.tunnelList.search.SetValue("db:5432")
	if items = m.tunnelList.visible(session); len(items) != 1 || !items[0].recent {
		t.Fatalf("the search should keep only the matching recent tunnel: %+v", items)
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

func TestTunnelNamesAreUniqueInASession(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	session := &tab{generation: 1, savedID: 7}
	m := &Model{ctx: context.Background(), store: store, width: 96, height: 30, tabs: []*tab{session}}
	m.openTunnelList(session)
	save := func(name, spec string) error {
		m.form.Fields[0].SetValue(name)
		m.form.Fields[1].SetValue(spec)
		m.submit(m.form)
		if m.form != nil {
			defer m.closeForm(m.form, true)
			return m.form.Err
		}
		return nil
	}
	m.tunnelListKey(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if err := save("db", "D 1080"); err != nil {
		t.Fatal(err)
	}
	m.tunnelListKey(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if err := save("DB", "D 1081"); err == nil || !strings.Contains(err.Error(), "already has a tunnel named") {
		t.Fatalf("a second tunnel named db should be refused: %v", err)
	}
	m.tunnelListKey(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if err := save("db", "D 1082"); err != nil || session.savedTunnels[0].Spec != "D 127.0.0.1:1082" {
		t.Fatalf("editing a tunnel should keep its own name: %v, %+v", err, session.savedTunnels)
	}
}
