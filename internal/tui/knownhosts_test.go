package tui

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

func fakeKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	public, _, _ := ed25519.GenerateKey(rand.Reader)
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestKnownHostsCanBeSearchedAndForgotten(t *testing.T) {
	entries := []remote.KnownHost{{Line: 1, Hosts: "web.test", Type: "ssh-ed25519", Fingerprint: "SHA256:aaa"},
		{Line: 2, Hosts: "db.test", Type: "ssh-rsa", Fingerprint: "SHA256:bbb"}}
	var forgot []remote.KnownHost
	previousList, previousForget := knownHosts, forgetKnownHosts
	knownHosts = func() ([]remote.KnownHost, error) { return entries, nil }
	forgetKnownHosts = func(e ...remote.KnownHost) error { forgot = append(forgot, e...); entries = entries[:1]; return nil }
	t.Cleanup(func() { knownHosts, forgetKnownHosts = previousList, previousForget })

	m := &Model{width: 96, height: 24}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'K', Text: "K"}))
	if m.topOverlay() != knownHostsOverlay {
		t.Fatal("K should open the known hosts")
	}
	for _, r := range "rsa" {
		m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	if got := m.knownHosts.visible(); len(got) != 1 || got[0].Hosts != "db.test" {
		t.Fatalf("search = %+v", got)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDelete}))
	m.submit(m.form)
	if len(forgot) != 1 || forgot[0].Hosts != "db.test" || len(m.knownHosts.items) != 1 {
		t.Fatalf("forgot = %+v", forgot)
	}
}

func TestChangedKeyCanBeReplacedAfterConfirming(t *testing.T) {
	replaced := false
	previous := replaceHostKey
	replaceHostKey = func(*remote.ChangedHostError) error { replaced = true; return nil }
	t.Cleanup(func() { replaceHostKey = previous })

	session := &tab{profile: settings.Profile{Host: "web.test"}, generation: 3, busy: true}
	m := &Model{ctx: context.Background(), width: 96, height: 30, tabs: []*tab{session}}
	retried := false
	changed := &remote.ChangedHostError{Host: "web.test:22", Key: fakeKey(t),
		Old: []knownhosts.KnownKey{{Key: fakeKey(t), Filename: "known_hosts", Line: 4}}}
	m.Update(connected{id: 3, err: changed, retry: func() tea.Cmd { retried = true; return nil }})
	if m.form == nil || !strings.Contains(strings.Join(m.form.Details, "\n"), "Saved: ssh-ed25519 SHA256:") {
		t.Fatalf("the changed key should be explained: %+v", m.form)
	}
	if !m.form.CancelFocused() {
		t.Fatal("No should start selected")
	}
	m.submit(m.form)
	if !replaced || !retried {
		t.Fatal("confirming should replace the key and connect again")
	}
}
