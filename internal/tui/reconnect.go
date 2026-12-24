package tui

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
)

// reconnectDelays is how long each automatic reconnection waits. Their count
// is how many attempts are made before giving up.
var reconnectDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second}

// reconnection tracks a tab reconnecting by itself after its connection
// dropped. Anything the user does to the tab clears it.
type reconnection struct {
	waiting int // the attempt the countdown starts; 0 when none is due
	attempt int // the attempt running now; 0 when the connection is the user's
	restore restoreState
	// countdown waits for the next attempt, ticking each second so the notice
	// counts down. Its ID tells its messages from those of an older one.
	countdown timer.Model
	cause     error
}

// restoreState is what a dropped connection had open, to open again.
type restoreState struct {
	shells   int
	forwards []remote.Forward
}

func (t *tab) restoreState() restoreState {
	r := restoreState{shells: len(t.shells)}
	for _, tunnel := range t.tunnels {
		r.forwards = append(r.forwards, tunnel.Forward())
	}
	return r
}

// scheduleReconnect waits before attempt done+1, or gives up after the last.
func (t *tab) scheduleReconnect(done int, restore restoreState, cause error) tea.Cmd {
	if done >= len(reconnectDelays) {
		t.report("", fmt.Errorf("could not reconnect after %d attempts: %w", done, cause))
		return nil
	}
	t.reconnect = reconnection{waiting: done + 1, restore: restore, cause: cause,
		countdown: timer.New(reconnectDelays[done], timer.WithInterval(time.Second))}
	t.report("", t.reconnect.lost())
	t.notice.expires = time.Time{} // stays until the attempt starts
	return t.reconnect.countdown.Init()
}

// lost explains the dropped connection and how long until the next attempt.
func (r reconnection) lost() error {
	return fmt.Errorf("connection lost: %v; reconnecting in %s (attempt %d of %d)",
		r.cause, r.countdown.Timeout, r.waiting, len(reconnectDelays))
}

// countingDown is the tab whose reconnection countdown has the given ID, if
// the user has not acted on it since.
func (m *Model) countingDown(id int) *tab {
	i := slices.IndexFunc(m.tabs, func(t *tab) bool {
		return t.reconnect.waiting != 0 && t.reconnect.countdown.ID() == id && t.conn == nil && !t.busy
	})
	if i < 0 {
		return nil
	}
	return m.tabs[i]
}

// countReconnect moves a countdown on and updates its notice, unless another
// notice has taken its place.
func (m *Model) countReconnect(msg timer.TickMsg) tea.Cmd {
	t := m.countingDown(msg.ID)
	if t == nil {
		return nil
	}
	before := plainError(t.reconnect.lost())
	var cmd tea.Cmd
	t.reconnect.countdown, cmd = t.reconnect.countdown.Update(msg)
	if t.notice.text == before {
		t.notice.text = plainError(t.reconnect.lost())
	}
	return cmd
}

// retryConnect starts the attempt whose countdown ran out.
func (m *Model) retryConnect(msg timer.TimeoutMsg) tea.Cmd {
	t := m.countingDown(msg.ID)
	if t == nil {
		return nil
	}
	attempt, restore := t.reconnect.waiting, t.reconnect.restore
	// A saved password is used; needing one that is not saved stops the attempts.
	cmd := m.connect(connectionOptions(t.profile), t.profile, t, nil, false)
	t.reconnect = reconnection{attempt: attempt, restore: restore}
	t.report(fmt.Sprintf("Reconnecting (attempt %d of %d)…", attempt, len(reconnectDelays)), nil)
	return cmd
}

// reconnectFailed schedules the next attempt, or stops when trying again
// cannot help, such as when the server wants a password that is not saved.
func (m *Model) reconnectFailed(t *tab, attempt int, restore restoreState, err error) tea.Cmd {
	var unknown *remote.UnknownHostError
	var changed *remote.ChangedHostError
	if errors.Is(err, remote.ErrPasswordRequired) || errors.Is(err, remote.ErrPassphraseRequired) ||
		errors.Is(err, remote.ErrSecretRejected) || errors.As(err, &unknown) || errors.As(err, &changed) {
		t.report("", fmt.Errorf("reconnecting needs you: %w; press Enter to connect", err))
		return nil
	}
	return t.scheduleReconnect(attempt, restore, err)
}

// restoreSession reopens what the dropped connection had: its tunnels and as
// many terminals, whose previous state is lost.
func (m *Model) restoreSession(t *tab) tea.Cmd {
	restore := t.reconnect.restore
	t.reconnect = reconnection{}
	cmds := []tea.Cmd{t.startForwards(restore.forwards)}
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
