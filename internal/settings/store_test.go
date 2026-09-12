package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSavedSettingsSurviveReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ssh-client")
	filename := filepath.Join(dir, "settings.sqlite")
	first, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := Profile{Host: "example.test", Port: "2222", User: "deploy", KeyPath: "~/my key"}
	t.Cleanup(func() { _ = first.Close() })
	if err := first.SaveTheme("Âmbar"); err != nil {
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
	if info.Mode().Perm() != 0600 {
		t.Fatalf("settings permissions are %o", info.Mode().Perm())
	}
	second, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	theme, err := second.Theme()
	if err != nil || theme != "Âmbar" {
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
	conflict := second
	conflict.KeyPath = "~/another-key"
	if err := store.UpdateProfile(first, conflict); err == nil {
		t.Fatal("editing a session replaced another saved profile")
	}
	profiles, err := store.Profiles()
	if err != nil || !slices.Equal(profiles, []Profile{first, second}) {
		t.Fatalf("conflicting edit changed profiles: %+v, err = %v", profiles, err)
	}
}
