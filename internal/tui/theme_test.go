package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/theme"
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

// themeModel opens the app on a fresh settings folder with the theme manager open.
func themeModel(t *testing.T) (*Model, *settings.Store) {
	t.Helper()
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	m, err := New(t.Context(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 't', Text: "t"}))
	if m.topOverlay() != themesOverlay {
		t.Fatal("t should open the theme manager")
	}
	return m, store
}

func typeKeys(m *Model, keys ...any) {
	for _, k := range keys {
		switch k := k.(type) {
		case rune:
			m.Update(tea.KeyPressMsg(tea.Key{Code: k}))
		case string:
			for _, r := range k {
				m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
			}
		}
	}
}

func TestThemeManagerPreviewsAndRestores(t *testing.T) {
	m, store := themeModel(t)
	typeKeys(m, tea.KeyDown)
	if m.currentTheme().Name != "Ocean" || !strings.Contains(ansi.Strip(m.View().Content), "Themes") {
		t.Fatal("moving down should preview the next theme")
	}
	typeKeys(m, tea.KeyEscape)
	if m.hasOverlay() || m.currentTheme().Name != "No theme" {
		t.Fatal("Esc should close the manager and restore the theme in use")
	}

	typeKeys(m, "t", tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	if saved, _ := store.Theme(); m.hasOverlay() || m.currentTheme().Name != "Amber" || saved != "Amber" {
		t.Fatalf("Enter should use and save the selected theme, saved %q", saved)
	}
}

func TestThemeManagerCreatesRenamesAndDeletes(t *testing.T) {
	m, store := themeModel(t)
	typeKeys(m, tea.KeyDown, "n")
	if m.form == nil || m.form.Fields[0].Value() != "Ocean copy" {
		t.Fatal("n should ask for a name, suggesting a copy of the selected theme")
	}
	typeKeys(m, tea.KeyEnter)
	created := m.currentTheme()
	if m.form != nil || created.Name != "Ocean copy" || created.BuiltIn || created.Colors["accent"] != theme.BuiltIn()[1].Colors["accent"] {
		t.Fatalf("the new theme should copy Ocean and be selected: %+v", created)
	}
	if _, err := os.Stat(filepath.Join(store.ThemesDir(), created.File)); err != nil {
		t.Fatalf("the new theme should be saved: %v", err)
	}

	typeKeys(m, tea.KeyEnter, "t", "r")
	m.form.Fields[0].SetValue("ocean")
	typeKeys(m, tea.KeyEnter)
	if m.form == nil || m.form.Err == nil {
		t.Fatal("a name taken by another theme should be refused")
	}
	m.form.Fields[0].SetValue("Abyss")
	typeKeys(m, tea.KeyEnter)
	if saved, _ := store.Theme(); m.form != nil || m.currentTheme().Name != "Abyss" || saved != "Abyss" {
		t.Fatalf("renaming the theme in use should keep it in use, saved %q", saved)
	}

	typeKeys(m, tea.KeyDelete)
	clickModalButton(t, m, "Yes")
	if saved, _ := store.Theme(); len(m.themes) != len(theme.BuiltIn()) || saved != "No theme" {
		t.Fatalf("deleting the theme in use should fall back to the default, saved %q", saved)
	}
	if entries, _ := os.ReadDir(store.ThemesDir()); len(entries) != 0 {
		t.Fatalf("the theme file should be gone: %v", entries)
	}

	typeKeys(m, tea.KeyHome, tea.KeyDelete)
	if m.form != nil || m.settingsNotice.text == "" {
		t.Fatal("built-in themes should not be deleted")
	}
}
