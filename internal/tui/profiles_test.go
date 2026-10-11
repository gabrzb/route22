package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/settings"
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
