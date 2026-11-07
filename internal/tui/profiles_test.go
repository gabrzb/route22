package tui

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
)

var savedServers = []settings.Profile{
	{Alias: "API produção", Host: "api.example.com", Port: "22", User: "deploy"},
	{Alias: "Banco", Host: "10.0.0.5", Port: "2222", User: "postgres"},
	{Host: "prod.example.com", Port: "22", User: "root"},
}

func TestMatchProfiles(t *testing.T) {
	tests := []struct {
		query string
		want  []string // hosts, in order
	}{
		{"", []string{"api.example.com", "10.0.0.5", "prod.example.com"}},
		{"PRODUCAO", []string{"api.example.com"}},
		{"prod", []string{"prod.example.com", "api.example.com"}},
		{"deploy prod", []string{"api.example.com"}},
		{"2222", []string{"10.0.0.5"}},
		{"postgres@10.0", []string{"10.0.0.5"}},
		{"staging", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, p := range matchProfiles(savedServers, tt.query) {
			got = append(got, p.Host)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("matchProfiles(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

func TestSearchFiltersSavedServers(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, p := range savedServers {
		if err := store.SaveProfile(p); err != nil {
			t.Fatal(err)
		}
	}
	m := &Model{ctx: t.Context(), width: 80, height: 24, store: store}
	press := func(code rune, text string) { m.Update(tea.KeyPressMsg(tea.Key{Code: code, Text: text})) }
	m.key("p")
	for _, r := range "pn" {
		press(r, string(r))
	}
	if !m.showProfiles || m.form != nil || m.profileSearch.Value() != "pn" {
		t.Fatal("letters should go to the search bar instead of triggering shortcuts")
	}
	m.Update(tea.PasteMsg{Content: "x"})
	if got := len(m.visibleProfiles()); got != 0 || m.profileSearch.Value() != "pnx" {
		t.Fatalf("paste should reach the search bar, %d matches", got)
	}

	press(tea.KeyEscape, "")
	if !m.showProfiles || m.profileSearch.Value() != "" {
		t.Fatal("Esc should first clear the search")
	}
	for _, r := range "banco" {
		press(r, string(r))
	}
	press(tea.KeyEnter, "")
	if m.showProfiles || len(m.tabs) != 1 || m.tabs[0].profile.Host != "10.0.0.5" {
		t.Fatal("Enter should open the server that matched the search")
	}

	m.key("p")
	press(tea.KeyEscape, "")
	if m.showProfiles {
		t.Fatal("Esc with an empty search should close the list")
	}
}

type fakeSecrets map[string]string

func (f fakeSecrets) Get(account string) (string, error) {
	if s, ok := f[account]; ok {
		return s, nil
	}
	return "", errors.New("not found")
}
func (f fakeSecrets) Set(account, secret string) error { f[account] = secret; return nil }
func (f fakeSecrets) Delete(account string) error      { delete(f, account); return nil }

func TestRefusedSavedPasswordAsksAgain(t *testing.T) {
	session := &tab{profile: savedServers[1], generation: 1}
	m := &Model{ctx: t.Context(), width: 80, height: 24, tabs: []*tab{session}}
	m.Update(connected{id: 1, err: remote.ErrSecretRejected, promptOnFailure: true})
	if m.form == nil || m.form.Fields[0].Label != "SSH password" || m.form.Err == nil {
		t.Fatal("a refused password should open the password prompt with an explanation")
	}
}

func TestForgettingAServerForgetsItsPassword(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	p := savedServers[1]
	if err := store.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	secrets := fakeSecrets{profileEndpoint(p): "segredo"}
	m := &Model{ctx: t.Context(), width: 80, height: 24, store: store, secrets: secrets}
	m.key("p")
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDelete}))
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
	_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	for _, msg := range runAll(cmd) {
		m.Update(msg)
	}
	if _, saved := secrets[profileEndpoint(p)]; saved {
		t.Fatal("forgetting a server should remove its saved password")
	}
}

// runAll runs a command and the commands it batches, returning their messages.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, c := range batch {
			msgs = append(msgs, runAll(c)...)
		}
		return msgs
	}
	return []tea.Msg{msg}
}

func TestSavePasswordCheckbox(t *testing.T) {
	profile := settings.Profile{Port: "22", User: "deploy"} // no host, so dialing fails at once
	account := profileEndpoint(profile)
	secrets := fakeSecrets{account: "antiga"}
	session := &tab{profile: profile}
	m := &Model{ctx: t.Context(), width: 80, height: 24, tabs: []*tab{session}, secrets: secrets}
	press := func(code rune, text string) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: code, Text: text}))
		return cmd
	}

	m.credentialForm(session, "SSH password", nil)
	if len(m.form.Fields) != 2 || !m.form.Fields[1].Checked() {
		t.Fatal("the password prompt should offer a checked save option")
	}
	press('x', "x")
	press(tea.KeyDown, "")
	press(tea.KeySpace, " ")
	if m.form.Fields[1].Checked() {
		t.Fatal("Space should toggle the save option")
	}
	cmd := press(tea.KeyEnter, "")
	if m.form != nil {
		t.Fatal("Enter on the checkbox should submit, not cancel")
	}
	for _, msg := range runAll(cmd) {
		if _, ok := msg.(connected); ok {
			m.Update(msg)
		}
	}
	if _, kept := secrets[account]; kept {
		t.Fatal("an unchecked save option should remove the saved password")
	}

	m.secrets = nil
	m.credentialForm(session, "SSH password", nil)
	if len(m.form.Fields) != 1 {
		t.Fatal("without a keychain there is nothing to offer")
	}
}
