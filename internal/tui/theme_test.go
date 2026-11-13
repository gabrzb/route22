package tui

import (
	"os"
	"path/filepath"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/gabrzb/route22/internal/settings"
)

func TestStartsWithTheUsersSavedTheme(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	themes := store.ThemesDir()
	if err := os.MkdirAll(themes, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themes, "mine.toml"), []byte(`name = "Mine"
accent = "#123456"`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themes, "broken.toml"), []byte(`accent = "blue"`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveTheme("mine"); err != nil {
		t.Fatal(err)
	}

	m, err := New(t.Context(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.currentTheme().Name != "Mine" || m.colors().BorderFocused != lipgloss.Color("#123456") {
		t.Fatalf("the saved theme should be in use, got %q", m.currentTheme().Name)
	}
	if len(m.themeProblems) != 1 {
		t.Fatalf("the broken file should be reported, problems = %v", m.themeProblems)
	}

	if err := os.Remove(filepath.Join(themes, "mine.toml")); err != nil {
		t.Fatal(err)
	}
	m, err = New(t.Context(), store, nil)
	if err != nil || m.currentTheme().Name != "No theme" {
		t.Fatalf("a missing saved theme should fall back to the default: %v", err)
	}
}
