package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/settings"
)

func TestConfirmationRespondsToClicksOnItsButtons(t *testing.T) {
	session := &tab{busy: true}
	m := &Model{width: minWidth, height: minHeight, tabs: []*tab{session}}
	open := func() {
		m.Update(tea.KeyPressMsg(tea.Key{Code: 'x', Text: "x"}))
	}
	click := func(x, y int) {
		m.Update(tea.MouseClickMsg(tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}))
	}
	clickButton := func(label string) {
		for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
			if before, _, found := strings.Cut(line, "  "+label+"  "); found {
				click(ansi.StringWidth(before)+2, y)
				return
			}
		}
		t.Fatalf("button %q is missing from the confirmation", label)
	}

	open()
	click(0, m.layout().sidebar.Min.Y+3)
	if m.form == nil || !session.busy {
		t.Fatal("clicking outside the modal should leave it open without disconnecting")
	}
	clickButton("Não")
	if m.form != nil || !session.busy {
		t.Fatal("clicking No should close the modal without disconnecting")
	}

	open()
	clickButton("Sim")
	if m.form != nil || session.busy {
		t.Fatal("clicking Yes should close the modal and disconnect")
	}
}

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
