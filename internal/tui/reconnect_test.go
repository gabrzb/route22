package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

func reconnectModel(t *testing.T) (*Model, *tab) {
	t.Helper()
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	session := &tab{profile: settings.Profile{Host: "h.test", Port: "22", User: "u"}, generation: 7, conn: &remote.Connection{}}
	session.shells = []*shellPane{{}, {}}
	m := &Model{ctx: context.Background(), store: store, width: 80, height: 24, prefs: defaultPreferences,
		tabs: []*tab{session}, lastGeneration: 7}
	return m, session
}

func TestDroppedConnectionReconnectsAndReopensTerminals(t *testing.T) {
	m, session := reconnectModel(t)
	if cmd := m.update(disconnected{id: 7, err: errors.New("broken pipe")}); cmd == nil || session.reconnect.waiting != 1 {
		t.Fatalf("a dropped connection should schedule a reconnection, waiting = %d", session.reconnect.waiting)
	}
	m.update(reconnectTick{session, 2})
	if session.busy {
		t.Fatal("a tick for another attempt should be ignored")
	}
	m.update(reconnectTick{session, 1})
	if !session.busy || session.reconnect.attempt != 1 {
		t.Fatalf("the due tick should connect, attempt = %d", session.reconnect.attempt)
	}
	m.update(connected{id: session.generation, err: errors.New("timeout")})
	if session.busy || session.reconnect.waiting != 2 {
		t.Fatalf("a failed attempt should schedule the next, waiting = %d", session.reconnect.waiting)
	}
	m.update(reconnectTick{session, 2})
	m.update(connected{id: session.generation, conn: &remote.Connection{}})
	if session.conn == nil || len(session.shells) != 2 || session.reconnect.waiting != 0 || session.reconnect.attempt != 0 {
		t.Fatalf("reconnecting should reopen both terminals, shells = %d", len(session.shells))
	}
}

func TestReconnectingStopsWhenItNeedsThePassword(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	m.update(reconnectTick{session, 1})
	m.update(connected{id: session.generation, err: remote.ErrPasswordRequired, promptOnFailure: true})
	if session.reconnect.waiting != 0 || m.form != nil || !session.notice.failed {
		t.Fatalf("a missing password should stop quietly, waiting = %d, form = %v", session.reconnect.waiting, m.form != nil)
	}
}

func TestUserDisconnectDoesNotReconnect(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	session.disconnect() // the user pressed x while it waited
	m.update(reconnectTick{session, 1})
	if session.busy {
		t.Fatal("a disconnect by the user should cancel the reconnection")
	}
	m, session = reconnectModel(t)
	if cmd := m.update(disconnected{id: 7}); cmd != nil || session.reconnect.waiting != 0 {
		t.Fatal("a clean close should not reconnect")
	}
}
