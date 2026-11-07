package tui

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/crypto/ssh"

	"github.com/gabrzb/route22/internal/remote"
)

func TestUnknownServerAsksToTrustItsKey(t *testing.T) {
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	var saved []*remote.UnknownHostError
	trustHost = func(e *remote.UnknownHostError) error { saved = append(saved, e); return nil }
	defer func() { trustHost = remote.TrustHost }()

	session := &tab{generation: 7}
	m := &Model{width: 80, height: 24, tabs: []*tab{session}}
	unknown := &remote.UnknownHostError{Host: "new.test:22", Key: key}
	retried := 0
	retry := func() tea.Cmd { retried++; return func() tea.Msg { return nil } }
	answer := func(yes bool) {
		m.Update(connected{id: 7, err: unknown, retry: retry})
		if m.form == nil || m.form.Title != "Trust this server" {
			t.Fatal("an unknown server should open the trust dialog")
		}
		if screen := ansi.Strip(m.View().Content); !strings.Contains(screen, unknown.Fingerprint()) {
			t.Fatalf("the dialog should show the full fingerprint:\n%s", screen)
		}
		if yes {
			m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
		}
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
		session.generation = 7 // as if connecting again
	}

	answer(false)
	if len(saved) != 0 || retried != 0 || m.form != nil {
		t.Fatal("No should neither save the key nor connect again")
	}
	answer(true)
	if len(saved) != 1 || saved[0] != unknown || retried != 1 {
		t.Fatalf("Yes should save the key once and connect again: saved=%d retried=%d", len(saved), retried)
	}

	other := &tab{generation: 8}
	m.tabs = append(m.tabs, other)
	m.Update(connected{id: 8, err: unknown, retry: retry})
	if m.form != nil || other.notice.text == "" {
		t.Fatal("a session in the background should report the unknown host instead of opening a dialog")
	}
}
