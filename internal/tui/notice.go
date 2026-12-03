package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

const noticeDuration = 3 * time.Second

type notice struct {
	text    string
	failed  bool
	expires time.Time
}

func newNotice(text string, err error) notice {
	if err != nil {
		text = plainError(err)
	}
	if text == "" {
		return notice{}
	}
	return notice{text: text, failed: err != nil, expires: time.Now().Add(noticeDuration)}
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

func (m *Model) footerNotice(now time.Time) notice {
	if m.settingsNotice.visible(now) {
		return m.settingsNotice
	}
	if m.browsing() && m.focus == localPane {
		if m.local.busy {
			return notice{text: m.activityIcon() + " Reading local files"}
		}
		if m.local.notice.visible(now) {
			return m.local.notice
		}
	}
	if t := m.current(); t != nil && t.notice.visible(now) {
		n := t.notice
		if (t.busy || t.openingShell()) && n.expires.IsZero() {
			n.text = m.activityIcon() + " " + n.text
		}
		return n
	}
	return notice{}
}

type noticeElapsed struct{}

func (m *Model) noticeTimer() tea.Cmd {
	now := time.Now()
	deadline := m.footerNotice(now).expires
	if deadline.Equal(m.noticeDeadline) {
		return nil
	}
	m.noticeDeadline = deadline
	if deadline.IsZero() {
		return nil
	}
	return tea.Tick(deadline.Sub(now), func(time.Time) tea.Msg { return noticeElapsed{} })
}
