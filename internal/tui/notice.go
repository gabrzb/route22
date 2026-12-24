package tui

import (
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	noticeDuration = 3 * time.Second
	// errorDuration is longer, as errors come unasked and need more reading.
	errorDuration = 8 * time.Second
)

type notice struct {
	text    string
	failed  bool
	expires time.Time
	shown   time.Time // orders the stacked toasts, the oldest on top
}

func newNotice(text string, err error) notice {
	if err != nil {
		text = plainError(err)
	}
	if text == "" {
		return notice{}
	}
	duration := noticeDuration
	if err != nil {
		duration = errorDuration
	}
	return notice{text: text, failed: err != nil, expires: time.Now().Add(duration), shown: time.Now()}
}

func (n notice) visible(now time.Time) bool {
	return n.text != "" && (n.expires.IsZero() || now.Before(n.expires))
}

func (t *tab) report(text string, err error) {
	t.notice = newNotice(text, err)
	// Notices of work still running stay until it finishes.
	if (t.busy || t.openingShell()) && err == nil {
		t.notice.expires = time.Time{}
	}
}

func (m *Model) reportSettings(err error) {
	m.settingsNotice = notice{}
	if err != nil {
		m.settingsNotice = newNotice("", fmt.Errorf("SQLite: %w", err))
	}
}

// sourceNotices are the notices their sources hold now: the app's, the Local
// pane's while it has focus and the current tab's.
func (m *Model) sourceNotices(now time.Time) []notice {
	var list []notice
	if m.settingsNotice.visible(now) {
		list = append(list, m.settingsNotice)
	}
	if m.browsing() && m.focus == localPane {
		if m.local.busy {
			list = append(list, notice{text: m.activityIcon() + " Reading local files"})
		} else if m.local.notice.visible(now) {
			list = append(list, m.local.notice)
		}
	}
	if t := m.current(); t != nil && t.notice.visible(now) {
		n := t.notice
		if (t.busy || t.openingShell()) && n.expires.IsZero() {
			// The progress toast takes the place of a transfer's own notice.
			if m.transferShown(t, now) {
				return list
			}
			n.text = m.activityIcon() + " " + n.text
		}
		list = append(list, n)
	}
	return list
}

// keepNotices remembers the expiring notices shown now, so one its source
// replaces still shows until it expires instead of vanishing.
func (m *Model) keepNotices(now time.Time) {
	var kept []notice
	for _, n := range append(m.toasts, m.sourceNotices(now)...) {
		if !n.expires.IsZero() && n.visible(now) && !slices.Contains(kept, n) {
			kept = append(kept, n)
		}
	}
	m.toasts = kept
}

// footerNotices are the notices to show, the oldest first.
func (m *Model) footerNotices(now time.Time) []notice {
	var list []notice
	for _, n := range append(m.toasts, m.sourceNotices(now)...) {
		if n.visible(now) && !slices.Contains(list, n) {
			list = append(list, n)
		}
	}
	slices.SortStableFunc(list, func(a, b notice) int { return a.shown.Compare(b.shown) })
	return list
}

type noticeElapsed struct{}

func (m *Model) noticeTimer() tea.Cmd {
	now := time.Now()
	m.keepNotices(now)
	var deadline time.Time
	for _, n := range m.toasts {
		if deadline.IsZero() || n.expires.Before(deadline) {
			deadline = n.expires
		}
	}
	if deadline.Equal(m.noticeDeadline) {
		return nil
	}
	m.noticeDeadline = deadline
	if deadline.IsZero() {
		return nil
	}
	return tea.Tick(deadline.Sub(now), func(time.Time) tea.Msg { return noticeElapsed{} })
}
