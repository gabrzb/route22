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

func TestThemeEditorChangesSavesAndDiscards(t *testing.T) {
	m, store := themeModel(t)
	typeKeys(m, tea.KeyDown, "e")
	if m.form == nil || m.themeEditor != nil {
		t.Fatal("editing a built-in theme should first ask for the copy's name")
	}
	m.form.Fields[0].SetValue("Tide")
	typeKeys(m, tea.KeyEnter)
	if m.themeEditor == nil || m.themeEditor.draft.Name != "Tide" || m.currentTheme().Name != "Tide" {
		t.Fatal("the copy should open in the editor")
	}

	// accent is the third token.
	typeKeys(m, tea.KeyDown, tea.KeyDown, tea.KeyEnter)
	m.form.Fields[0].SetValue("blue")
	typeKeys(m, tea.KeyEnter)
	if m.form == nil || m.form.Err == nil {
		t.Fatal("a value that is not a color should be refused")
	}
	m.form.Fields[0].SetValue("#BD93F9")
	m.form.Fields[1].SetValue("#6C3FC4")
	typeKeys(m, tea.KeyEnter)
	if !m.themeEditor.modified || m.colors().BorderFocused != lipgloss.Color("#BD93F9") {
		t.Fatal("the new color should preview at once, inherited by the focused border")
	}
	if m.themes[m.themeEditor.index].Colors["accent"] == m.themeEditor.draft.Colors["accent"] {
		t.Fatal("the change should stay in the draft until saved")
	}

	typeKeys(m, "s")
	path := filepath.Join(store.ThemesDir(), m.currentTheme().File)
	saved, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(saved), `accent = { dark = "#BD93F9", light = "#6C3FC4" }`) || m.themeEditor.modified {
		t.Fatalf("s should save the theme:\n%s", saved)
	}

	typeKeys(m, tea.KeyBackspace)
	if _, set := m.themeEditor.draft.Colors["accent"]; set || !m.themeEditor.modified {
		t.Fatal("Backspace should make the color inherit again")
	}
	typeKeys(m, tea.KeyEscape)
	if m.form == nil {
		t.Fatal("leaving with changes should ask first")
	}
	clickModalButton(t, m, "Yes")
	if m.themeEditor != nil || m.topOverlay() != themesOverlay || m.currentTheme().Colors["accent"] != (theme.Color{Dark: "#BD93F9", Light: "#6C3FC4"}) {
		t.Fatal("discarding should go back to the manager with the saved colors")
	}
}

func TestThemeEditorWarnsAboutLowContrast(t *testing.T) {
	m, _ := themeModel(t)
	m.Update(tea.BackgroundColorMsg{Color: lipgloss.Color("#000000")})
	typeKeys(m, "e")
	typeKeys(m, tea.KeyEnter)
	m.themeEditor.draft.Colors["accent"] = theme.Same("#222222")
	m.themeEditor.draft.Colors["tab.unread"] = theme.Same("#F1FA8C")
	m.themeEditor.draft.Colors["error"] = theme.Same("1")
	warned := map[string]string{}
	rows, _ := m.themeEditorRows()
	for _, row := range rows {
		if row.Warning != "" {
			warned[row.Token] = row.Warning
		}
	}
	if warned["accent"] != "contrast 1.3:1" || warned["border.focused"] == "" {
		t.Fatalf("a dark accent on black, and what inherits it, should warn: %v", warned)
	}
	for _, token := range []string{"tab.unread", "error", "text", "selection.background"} {
		if warned[token] != "" {
			t.Fatalf("%s should not warn: %v", token, warned)
		}
	}
}
