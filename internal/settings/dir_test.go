package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirMovesTheLegacyFolderOnce(t *testing.T) {
	config := t.TempDir()
	if got := Dir(config); got != filepath.Join(config, "route22") {
		t.Fatalf("a first install should use route22, got %s", got)
	}

	legacy := filepath.Join(config, "ssh-client")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "settings.sqlite"), []byte("saved"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := Dir(config)
	if data, err := os.ReadFile(filepath.Join(dir, "settings.sqlite")); err != nil || string(data) != "saved" {
		t.Fatalf("the old settings should move to %s: %q, %v", dir, data, err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("the old folder should be gone after the move")
	}

	// A legacy folder appearing later never replaces the settings in use.
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "settings.sqlite"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Dir(config); got != dir {
		t.Fatalf("the route22 folder should stay in use, got %s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "settings.sqlite")); string(data) != "saved" {
		t.Fatal("the settings in use should be untouched")
	}
}

func TestDirLeavesAnUnrelatedFolderAlone(t *testing.T) {
	config := t.TempDir()
	other := filepath.Join(config, "ssh-client")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := Dir(config); got != filepath.Join(config, "route22") {
		t.Fatalf("got %s", got)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("a folder without Route22's settings should not be moved")
	}
}
