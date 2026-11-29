package profile

import (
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
