package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/settings"
)

func TestFooterFollowsFocusAndKeepsHelpClickable(t *testing.T) {
	m := &Model{width: 60, height: 24, tabs: []*tab{{}}}
	shortcuts, _, _ := m.footerShortcuts()
	plain := ansi.Strip(shortcuts)
	if !strings.Contains(plain, "Tab Próxima") || strings.Contains(plain, "Executar") {
		t.Fatalf("sidebar shortcuts = %q", plain)
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
	shortcuts, start, end := m.footerShortcuts()
	plain = ansi.Strip(shortcuts)
	if !strings.Contains(plain, "Enter Executar") || strings.Contains(plain, "Tab Próxima") {
		t.Fatalf("actions shortcuts = %q", plain)
	}
	first := len(plain) - len(strings.TrimLeft(plain, " "))
	if gap := m.width - ansi.StringWidth(plain); gap-first < 0 || gap-first > 1 {
		t.Fatalf("shortcut row is off center: %q", plain)
	}

	if start == end {
		t.Fatal("help should be visible next to the contextual shortcuts")
	}
	m.Update(tea.MouseClickMsg(tea.Mouse{X: start, Y: m.height - 1, Button: tea.MouseLeft}))
	if m.help == nil {
		t.Fatal("clicking the centered help label should open help")
	}
}

func TestFormHelpPreservesInput(t *testing.T) {
	m := &Model{width: 44, height: 16}
	m.connectForm(settings.Profile{Alias: "Servidor local"})
	form := m.form
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF1}))
	if m.help == nil || m.form != form {
		t.Fatal("form help should open over the form")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if m.help != nil || m.form != form || m.form.fields[aliasField].input.Value() != "Servidor local" {
		t.Fatal("closing help should return to the unmodified form")
	}
}
