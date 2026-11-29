package profile

import (
	"slices"
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/settings"
)

func TestTunnelsAreCheckedAndKeptOnePerLine(t *testing.T) {
	p, err := Normalize(settings.Profile{Host: "h", Forwards: " L 8080:localhost:80 \n\n d 1080 "})
	if err != nil || p.Forwards != "L 127.0.0.1:8080:localhost:80\nD 127.0.0.1:1080" {
		t.Fatalf("Normalize = %q, %v", p.Forwards, err)
	}
	if _, err := Normalize(settings.Profile{Host: "h", Forwards: "L 8080"}); err == nil {
		t.Fatal("an invalid tunnel should be refused")
	}
}

func TestNormalizeTrimsAndChecksTheRest(t *testing.T) {
	p, err := Normalize(settings.Profile{Host: " web.example ", Port: " 2222 ", User: " deploy ", Alias: " Web ",
		Group: " Prod ", KeyPath: " key", Command: " tmux ", Env: " LANG=C.UTF-8 \n\nTZ=UTC"})
	want := settings.Profile{Host: "web.example", Port: "2222", User: "deploy", Alias: "Web", Group: "Prod",
		KeyPath: " key", Command: "tmux", Env: "LANG=C.UTF-8\nTZ=UTC"}
	if err != nil || p != want {
		t.Fatalf("Normalize = %+v, %v", p, err)
	}
	for _, bad := range []settings.Profile{
		{Host: "bad host"},
		{Host: "h", Port: "x"},
		{Host: "h", Env: "LANG"},
		{Host: "h", Env: "MY VAR=1"},
		{Host: "h", Command: "ls\nrm"},
	} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%+v) should fail", bad)
		}
	}
	if _, err := Normalize(settings.Profile{Host: "h", Env: "=1"}); err == nil || !strings.Contains(err.Error(), "NAME=value") {
		t.Fatalf("err = %v", err)
	}
}

var savedServers = []settings.Profile{
	{Alias: "API production, São Paulo", Host: "api.example.com", Port: "22", User: "deploy"},
	{Alias: "Database", Host: "10.0.0.5", Port: "2222", User: "postgres"},
	{Host: "prod.example.com", Port: "22", User: "root"},
}

func TestMatch(t *testing.T) {
	tests := []struct {
		query string
		want  []string // hosts, in order
	}{
		{"", []string{"api.example.com", "10.0.0.5", "prod.example.com"}},
		{"SAO PAULO", []string{"api.example.com"}},
		{"prod", []string{"prod.example.com", "api.example.com"}},
		{"deploy prod", []string{"api.example.com"}},
		{"2222", []string{"10.0.0.5"}},
		{"postgres@10.0", []string{"10.0.0.5"}},
		{"staging", nil},
	}
	for _, tt := range tests {
		var got []string
		for _, p := range Match(savedServers, tt.query) {
			got = append(got, p.Host)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Match(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}
