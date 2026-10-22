package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/settings"
	"ssh-client/internal/tui/theme"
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

	open()
	click(0, m.layout().sidebar.Min.Y+3)
	if m.form == nil || !session.busy {
		t.Fatal("clicking outside the modal should leave it open without disconnecting")
	}
	clickModalButton(t, m, "Não")
	if m.form != nil || !session.busy {
		t.Fatal("clicking No should close the modal without disconnecting")
	}

	open()
	clickModalButton(t, m, "Sim")
	if m.form != nil || session.busy {
		t.Fatal("clicking Yes should close the modal and disconnect")
	}
}

func TestDataFormOverlaysWorkspaceAndKeepsButtonsAfterResize(t *testing.T) {
	m := &Model{width: 80, height: 28}
	m.connectForm(settings.Profile{Port: "22"})
	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Sessões SSH") || !strings.Contains(screen, "Nova conexão SSH") {
		t.Fatal("the connection form should open over the sessions screen")
	}

	m.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	clickModalButton(t, m, "Conectar")
	if m.form == nil || m.form.Err == nil {
		t.Fatal("clicking Connect should validate the incomplete form")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}))
	if screen := ansi.Strip(m.View().Content); !strings.Contains(screen, "Senha ou passphrase") ||
		!strings.Contains(screen, m.form.Err.Error()) {
		t.Fatal("the focused field and validation error should both remain visible at the minimum size")
	}

	clickModalButton(t, m, "Cancelar")
	if m.form != nil {
		t.Fatal("clicking Cancel should dismiss the modal")
	}
}

func clickModalButton(t *testing.T, m *Model, label string) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if before, _, found := strings.Cut(line, "  "+label+"  "); found {
			m.Update(tea.MouseClickMsg(tea.Mouse{X: ansi.StringWidth(before) + 2, Y: y, Button: tea.MouseLeft}))
			return
		}
	}
	t.Fatalf("button %q is missing from the modal", label)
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

	if got := m.form.Fields[hostField].Value(); got != "proXd" {
		t.Fatalf("the down arrow or text cursor sent input to the wrong place: %q", got)
	}
	if got := m.form.Fields[aliasField].Value(); got != "Produção!" {
		t.Fatalf("the up arrow did not return to the alias field: %q", got)
	}
}

func TestFormButtonsCanBeChosenWithTheKeyboard(t *testing.T) {
	m := &Model{width: minWidth, height: minHeight}
	open := func() {
		m.localGotoForm(t.TempDir())
	}
	press := func(code rune, mod tea.KeyMod) {
		m.Update(tea.KeyPressMsg(tea.Key{Code: code, Mod: mod}))
	}

	open()
	press(tea.KeyTab, 0)
	m.Update(tea.PasteMsg{Content: "ignored while a button has focus"})
	press(tea.KeyEnter, 0)
	if m.form != nil || m.local.busy {
		t.Fatal("Tab should focus Cancel and Enter should dismiss the form without navigating")
	}

	open()
	press(tea.KeyTab, tea.ModShift)
	press(tea.KeyLeft, 0)
	press(tea.KeyRight, 0)
	press(tea.KeyEnter, 0)
	if m.form != nil || !m.local.busy {
		t.Fatal("choosing the submit button with the keyboard should start navigation")
	}
}

func TestDownArrowReachesTheSubmitButton(t *testing.T) {
	m := &Model{width: 80, height: 24}
	m.connectForm(settings.Profile{Port: "22"})
	submit := len(m.form.Fields) + 1
	for range len(m.form.Fields) + 2 {
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	}
	if m.form.Focus() != submit {
		t.Fatalf("focus = %d, want the submit button (%d)", m.form.Focus(), submit)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyUp}))
	if m.form.Focus() != len(m.form.Fields)-1 {
		t.Fatal("the up arrow should return from the buttons to the last field")
	}
}

func TestCancelButtonIsRedInEveryTheme(t *testing.T) {
	m := &Model{width: 80, height: 24}
	m.connectForm(settings.Profile{})
	for m.theme = range theme.All {
		for _, focused := range []bool{false, true} {
			cancel := m.modalButton(dialogCancel, "Cancelar", focused).GetContent()
			submit := m.modalButton(dialogSubmit, "Conectar", focused).GetContent()
			red := theme.Style(m.colors().Error).Render("x")
			code := red[:strings.Index(red, "x")]
			if code == "" || !strings.Contains(cancel, code) || strings.Contains(submit, code) {
				t.Fatalf("theme %q focused=%v: only Cancel should be red", theme.All[m.theme].Name, focused)
			}
		}
	}
}

func TestClickingFormFields(t *testing.T) {
	m := &Model{width: 80, height: 24, secrets: fakeSecrets{}}
	m.connectForm(settings.Profile{Port: "22"})
	click := func(text string) {
		t.Helper()
		for y, line := range strings.Split(ansi.Strip(m.View().Content), "\n") {
			if before, _, found := strings.Cut(line, text); found {
				m.Update(tea.MouseClickMsg(tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}))
				return
			}
		}
		t.Fatalf("%q is not on screen", text)
	}
	save := len(m.form.Fields) - 1

	click("Salvar senha")
	if m.form.Fields[save].Checked() || m.form.Focus() != save {
		t.Fatal("clicking the checkbox should focus and uncheck it")
	}
	click("[ ]")
	if !m.form.Fields[save].Checked() {
		t.Fatal("clicking the box itself should check it again")
	}
	click("Host")
	if m.form.Focus() != hostField || !m.form.Fields[save].Checked() {
		t.Fatal("clicking a text field should focus it and leave the checkbox alone")
	}
}
