package tui

import (
	"errors"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
)

// reconnectDelays is how long each automatic reconnection waits. Their count
// is how many attempts are made before giving up.
var reconnectDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second}

// reconnection tracks a tab reconnecting by itself after its connection
// dropped. Anything the user does to the tab clears it.
type reconnection struct {
	waiting int // the attempt a reconnectTick may start; 0 when none is due
	attempt int // the attempt running now; 0 when the connection is the user's
	restore restoreState
}

// restoreState is what a dropped connection had open, to open again.
type restoreState struct {
	shells  int
	forward *remote.Forward
}

type reconnectTick struct {
	tab     *tab
	attempt int
}

func (t *tab) restoreState() restoreState {
	r := restoreState{shells: len(t.shells)}
	if t.tunnel != nil {
		forward := t.tunnel.Forward()
		r.forward = &forward
	}
	return r
}

// scheduleReconnect waits before attempt done+1, or gives up after the last.
func (t *tab) scheduleReconnect(done int, restore restoreState, cause error) tea.Cmd {
	if done >= len(reconnectDelays) {
		t.report("", fmt.Errorf("could not reconnect after %d attempts: %w", done, cause))
		return nil
	}
	delay := reconnectDelays[done]
	t.reconnect = reconnection{waiting: done + 1, restore: restore}
	t.report("", fmt.Errorf("connection lost: %v; reconnecting in %s (attempt %d of %d)", cause, delay, done+1, len(reconnectDelays)))
	t.notice.expires = time.Time{} // stays until the attempt starts
	attempt := done + 1
	return tea.Tick(delay, func(time.Time) tea.Msg { return reconnectTick{t, attempt} })
}

// retryConnect starts a scheduled attempt, unless the user acted on the tab since.
func (m *Model) retryConnect(msg reconnectTick) tea.Cmd {
	t := msg.tab
	if !slices.Contains(m.tabs, t) || t.reconnect.waiting != msg.attempt || t.conn != nil || t.busy {
		return nil
	}
	restore := t.reconnect.restore
	// A saved password is used; needing one that is not saved stops the attempts.
	cmd := m.connect(connectionOptions(t.profile), t.profile, t, nil, false)
	t.reconnect = reconnection{attempt: msg.attempt, restore: restore}
	t.report(fmt.Sprintf("Reconnecting (attempt %d of %d)…", msg.attempt, len(reconnectDelays)), nil)
	return cmd
}

// reconnectFailed schedules the next attempt, or stops when trying again
// cannot help, such as when the server wants a password that is not saved.
func (m *Model) reconnectFailed(t *tab, attempt int, restore restoreState, err error) tea.Cmd {
	var unknown *remote.UnknownHostError
	if errors.Is(err, remote.ErrPasswordRequired) || errors.Is(err, remote.ErrPassphraseRequired) ||
		errors.Is(err, remote.ErrSecretRejected) || errors.As(err, &unknown) {
		t.report("", fmt.Errorf("reconnecting needs you: %w; press Enter to connect", err))
		return nil
	}
	return t.scheduleReconnect(attempt, restore, err)
}

// restoreSession reopens what the dropped connection had: its tunnel and as
// many terminals, whose previous state is lost.
func (m *Model) restoreSession(t *tab) tea.Cmd {
	restore := t.reconnect.restore
	t.reconnect = reconnection{}
	var cmds []tea.Cmd
	if restore.forward != nil {
		serve, err := t.startForward(*restore.forward)
		if err != nil {
			t.report("", err)
		}
		cmds = append(cmds, serve)
	}
	for range min(restore.shells, maxShells) {
		cmds = append(cmds, m.addShell(t))
	}
	switch restore.shells {
	case 0:
		t.report("Reconnected", nil)
	case 1:
		t.report("Reconnected; the terminal was reopened and its previous session is lost", nil)
	default:
		t.report(fmt.Sprintf("Reconnected; %d terminals were reopened and their previous sessions are lost", restore.shells), nil)
	}
	return tea.Batch(cmds...)
}
