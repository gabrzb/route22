package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/timer"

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
	m.update(timer.TimeoutMsg{ID: timer.New(time.Second).ID()})
	if session.busy {
		t.Fatal("another countdown running out should be ignored")
	}
	m.update(timer.TimeoutMsg{ID: session.reconnect.countdown.ID()})
	if !session.busy || session.reconnect.attempt != 1 {
		t.Fatalf("the countdown running out should connect, attempt = %d", session.reconnect.attempt)
	}
	m.update(connected{id: session.generation, err: errors.New("timeout")})
	if session.busy || session.reconnect.waiting != 2 {
		t.Fatalf("a failed attempt should schedule the next, waiting = %d", session.reconnect.waiting)
	}
	m.update(timer.TimeoutMsg{ID: session.reconnect.countdown.ID()})
	m.update(connected{id: session.generation, conn: &remote.Connection{}})
	if session.conn == nil || len(session.shells) != 2 || session.reconnect.waiting != 0 || session.reconnect.attempt != 0 {
		t.Fatalf("reconnecting should reopen both terminals, shells = %d", len(session.shells))
	}
}

func TestReconnectNoticeCountsDown(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	if !strings.Contains(session.notice.text, "reconnecting in 2s") {
		t.Fatalf("notice = %q", session.notice.text)
	}
	m.update(timer.TickMsg{ID: session.reconnect.countdown.ID()})
	if !strings.Contains(session.notice.text, "reconnecting in 1s") {
		t.Fatalf("a tick should count the notice down: %q", session.notice.text)
	}
	session.report("Something else", nil)
	m.update(timer.TickMsg{ID: session.reconnect.countdown.ID()})
	if session.notice.text != "Something else" {
		t.Fatalf("the countdown should not replace a newer notice: %q", session.notice.text)
	}
}

func TestReconnectingStopsWhenItNeedsThePassword(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	m.update(timer.TimeoutMsg{ID: session.reconnect.countdown.ID()})
	m.update(connected{id: session.generation, err: remote.ErrPasswordRequired, promptOnFailure: true})
	if session.reconnect.waiting != 0 || m.form != nil || !session.notice.failed {
		t.Fatalf("a missing password should stop quietly, waiting = %d, form = %v", session.reconnect.waiting, m.form != nil)
	}
}

func TestUserDisconnectDoesNotReconnect(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	session.disconnect() // the user pressed x while it waited
	m.update(timer.TimeoutMsg{ID: session.reconnect.countdown.ID()})
	if session.busy {
		t.Fatal("a disconnect by the user should cancel the reconnection")
	}
	m, session = reconnectModel(t)
	if cmd := m.update(disconnected{id: 7}); cmd != nil || session.reconnect.waiting != 0 {
		t.Fatal("a clean close should not reconnect")
	}
}

func TestReconnectingStopsWhenTheServerKeyChanged(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	m.update(timer.TimeoutMsg{ID: session.reconnect.countdown.ID()})
	m.update(connected{id: session.generation, err: &remote.ChangedHostError{Host: "h.test:22", Key: fakeKey(t)}})
	if session.reconnect.waiting != 0 || !strings.Contains(session.notice.text, "needs you") {
		t.Fatalf("a changed key should stop the attempts, notice = %q", session.notice.text)
	}
}

func TestTheCountdownCanBeStopped(t *testing.T) {
	m, session := reconnectModel(t)
	m.update(disconnected{id: 7, err: errors.New("broken pipe")})
	offered := func() bool {
		return slices.ContainsFunc(m.sessionActions(), func(a sessionAction) bool { return a.label == "Stop reconnecting" })
	}
	if !offered() {
		t.Fatal("the session should offer to stop reconnecting")
	}
	m.key("x")
	if session.reconnect.waiting != 0 || offered() || session.notice.text != "Reconnection stopped" {
		t.Fatalf("x should stop the countdown, notice = %q", session.notice.text)
	}
}
