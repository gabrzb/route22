package settings

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestSavedSettingsSurviveReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "route22")
	filename := filepath.Join(dir, "settings.sqlite")
	first, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := Profile{Host: "example.test", Port: "2222", User: "deploy", KeyPath: "~/my key", Alias: "Production server in São Paulo"}
	t.Cleanup(func() { _ = first.Close() })
	if err := first.SaveTheme("Amber"); err != nil {
		t.Fatal(err)
	}
	if err := first.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	// Windows protects the profile folder with ACLs and has no Unix modes.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("settings permissions are %o", info.Mode().Perm())
	}
	second, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	theme, err := second.Theme()
	if err != nil || theme != "Amber" {
		t.Fatalf("theme = %q, error = %v", theme, err)
	}
	profiles, err := second.Profiles()
	if err != nil || !slices.Equal(profiles, []Profile{p}) {
		t.Fatalf("profiles = %+v, error = %v", profiles, err)
	}
	if err := second.DeleteProfile(p); err != nil {
		t.Fatal(err)
	}
	profiles, err = second.Profiles()
	if err != nil || len(profiles) != 0 {
		t.Fatalf("deleted profile still present: %+v, error = %v", profiles, err)
	}
}

func TestEditingProfileCannotOverwriteAnother(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	first := Profile{Host: "first.test", Port: "22", User: "deploy"}
	second := Profile{Host: "second.test", Port: "22", User: "deploy", KeyPath: "~/first-key"}
	for _, profile := range []Profile{first, second} {
		if err := store.SaveProfile(profile); err != nil {
			t.Fatal(err)
		}
	}
	id, err := store.AddSession(first)
	if err != nil {
		t.Fatal(err)
	}
	conflict := second
	conflict.KeyPath = "~/another-key"
	if err := store.UpdateSession(Session{ID: id, Profile: conflict}, first); err == nil {
		t.Fatal("editing a session replaced another saved profile")
	}
	profiles, err := store.Profiles()
	if err != nil || !slices.Equal(profiles, []Profile{first, second}) {
		t.Fatalf("conflicting edit changed profiles: %+v, err = %v", profiles, err)
	}
	sessions, err := store.Sessions()
	if err != nil || !slices.Equal(sessions, []Session{{ID: id, Profile: first}}) {
		t.Fatalf("conflicting edit changed the tab: %+v, err = %v", sessions, err)
	}
}

func TestMigratesLegacySavedServersIntoTabsOnce(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "settings.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	_, seedErr := db.Exec(`
		CREATE TABLE profiles (
			host TEXT NOT NULL, port TEXT NOT NULL, username TEXT NOT NULL,
			key_path TEXT NOT NULL, PRIMARY KEY (host, port, username)
		);
		INSERT INTO profiles VALUES ('legacy.test', '2222', 'deploy', '~/id_ed25519');
	`)
	closeErr := db.Close()
	if seedErr != nil || closeErr != nil {
		t.Fatalf("legacy database: setup = %v, close = %v", seedErr, closeErr)
	}

	want := Profile{Host: "legacy.test", Port: "2222", User: "deploy", KeyPath: "~/id_ed25519"}
	first, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	profiles, err := first.Profiles()
	if err != nil || !slices.Equal(profiles, []Profile{want}) {
		t.Fatalf("legacy profile changed during migration: %+v, err = %v", profiles, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	sessions, err := second.Sessions()
	if err != nil || len(sessions) != 1 || sessions[0].Profile != want {
		t.Fatalf("legacy profile should import as exactly one tab: %+v, err = %v", sessions, err)
	}
}

func TestProfileOptionsSurviveSavingAndEditing(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := Profile{Host: "opts.test", Port: "22", User: "deploy", ForwardAgent: true, Group: "Prod",
		Command: "tmux attach", Env: "LANG=C.UTF-8\nTZ=UTC", Forwards: "L 8080:localhost:80"}
	id, err := s.AddSession(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	edited := p
	edited.ForwardAgent, edited.Group = false, "Staging"
	if err := s.UpdateSession(Session{ID: id, Profile: edited}, p); err != nil {
		t.Fatal(err)
	}
	sessions, err := s.Sessions()
	if err != nil || len(sessions) != 1 || sessions[0].Profile != edited {
		t.Fatalf("sessions = %+v, %v", sessions, err)
	}
	profiles, err := s.Profiles()
	if err != nil || len(profiles) != 1 || profiles[0] != edited {
		t.Fatalf("profiles = %+v, %v", profiles, err)
	}
}

func TestRecentTunnelsGoWithTheirSession(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	p := Profile{Host: "example.test", Port: "22", User: "deploy"}
	id, err := store.AddSession(p)
	if err != nil {
		t.Fatal(err)
	}
	specs := []string{"L 127.0.0.1:8080:db:5432", "D 127.0.0.1:1080"}
	if err := store.SaveRecentTunnels(id, specs); err != nil {
		t.Fatal(err)
	}
	if got, err := store.RecentTunnels(id); err != nil || !slices.Equal(got, specs) {
		t.Fatalf("RecentTunnels = %q, %v", got, err)
	}
	if err := store.SaveTunnel(Tunnel{SessionID: id, Name: "db", Spec: specs[0]}); err != nil {
		t.Fatal(err)
	}
	saved, err := store.Tunnels(id)
	if err != nil || len(saved) != 1 || saved[0].Name != "db" {
		t.Fatalf("Tunnels = %+v, %v", saved, err)
	}
	if err := store.SaveTunnel(Tunnel{SessionID: id, Name: "DB", Spec: specs[1]}); err == nil {
		t.Fatal("a session should not keep two tunnels with the same name")
	}
	saved[0].Name = "database"
	if err := store.SaveTunnel(saved[0]); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Tunnels(id); err != nil || len(got) != 1 || got[0].Name != "database" {
		t.Fatalf("an edited tunnel should replace the old one: %+v, %v", got, err)
	}
	if err := store.DeleteSession(Session{ID: id, Profile: p}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.RecentTunnels(id); err != nil || got != nil {
		t.Fatalf("a deleted session should leave no recent tunnels: %q, %v", got, err)
	}
	if got, err := store.Tunnels(id); err != nil || got != nil {
		t.Fatalf("a deleted session should leave no saved tunnels: %+v, %v", got, err)
	}
}
