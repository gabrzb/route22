package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gabrzb/route22/internal/settings"
)

func TestExportedServersImportElsewhere(t *testing.T) {
	from, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	saved := settings.Profile{Host: "web.example", Port: "2222", User: "deploy", Alias: "Web", Group: "Prod",
		ForwardAgent: true, Command: "tmux attach", Env: "LANG=C.UTF-8\nTZ=UTC", Forwards: "L 127.0.0.1:8080:localhost:80"}
	if err := from.SaveProfile(saved); err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if err := exportProfiles(from, &file); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(file.String(), `"environment": [`) || strings.Contains(strings.ToLower(file.String()), "password") {
		t.Fatalf("export = %s", file.String())
	}

	to, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer to.Close()
	if n, err := importProfiles(to, bytes.NewReader(file.Bytes())); err != nil || n != 1 {
		t.Fatalf("import = %d, %v", n, err)
	}
	profiles, err := to.Profiles()
	if err != nil || len(profiles) != 1 || profiles[0] != saved {
		t.Fatalf("imported = %+v, %v", profiles, err)
	}

	for _, bad := range []string{
		`{"route22_profiles": 2, "servers": []}`,
		`{"route22_profiles": 1, "servers": [{"host": "bad host"}]}`,
		`{"route22_profiles": 1, "servers": [{"host": "ok", "tunnels": ["L 1"]}]}`,
		`{"route22_profiles": 1, "servers": [{"host": "ok", "password": "x"}]}`,
	} {
		if _, err := importProfiles(to, strings.NewReader(bad)); err == nil {
			t.Errorf("import(%s) should fail", bad)
		}
	}
}
