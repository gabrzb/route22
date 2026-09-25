package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/settings"
)

func TestFormArrowKeysMoveBetweenFields(t *testing.T) {
	m := &Model{width: 80, height: 24}
	m.connectForm(settings.Profile{Alias: "Produção", Host: "prod"})
	send := func(code rune, text string) {
		m.Update(tea.KeyPressMsg(tea.Key{Code: code, Text: text}))
	}

	send(tea.KeyDown, "")
	send(tea.KeyEnd, "")
	send(tea.KeyLeft, "")
	send('X', "X")
	send(tea.KeyUp, "")
	send('!', "!")

	if got := m.form.fields[hostField].input.Value(); got != "proXd" {
		t.Fatalf("the down arrow or text cursor sent input to the wrong place: %q", got)
	}
	if got := m.form.fields[aliasField].input.Value(); got != "Produção!" {
		t.Fatalf("the up arrow did not return to the alias field: %q", got)
	}
}
