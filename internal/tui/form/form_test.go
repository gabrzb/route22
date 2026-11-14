package form

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func press(f *Form, code rune) (tea.Cmd, bool) {
	return f.Key(tea.KeyPressMsg(tea.Key{Code: code}))
}

func TestSubmitErrorKeepsFormOpenAndSuccessClearsPasswords(t *testing.T) {
	var got []string
	fail := errors.New("invalid host")
	f := &Form{
		Fields: []Field{Input("Host", "", false), Input("Password", "", true), Checkbox("Save", true)},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			got = values
			if values[0] == "" {
				return nil, fail
			}
			return nil, nil
		},
	}
	f.Start(60, theme.BuiltIn()[0].Palette(false))
	if f.SubmitLabel != "Confirm" || f.Focus() != 0 {
		t.Fatalf("Start should default the label and focus the first field: %q %d", f.SubmitLabel, f.Focus())
	}
	f.Fields[1].SetValue("segredo")
	if _, done := press(f, tea.KeyEnter); done || !errors.Is(f.Err, fail) {
		t.Fatalf("a failed submit should stay open with its error: done=%v err=%v", done, f.Err)
	}
	f.Fields[0].SetValue("server.test")
	if _, done := press(f, tea.KeyEnter); !done {
		t.Fatal("a successful submit should report done")
	}
	if len(got) != 3 || got[0] != "server.test" || got[1] != "segredo" || got[2] != "1" {
		t.Fatalf("values = %q", got)
	}
	if f.Fields[1].Value() != "" || f.Fields[0].Value() != "server.test" {
		t.Fatal("only password fields should be cleared after submit")
	}
}

func TestFocusCyclesThroughFieldsAndButtons(t *testing.T) {
	f := &Form{Fields: []Field{Input("A", "", false), Checkbox("B", false)}, OnSubmit: func([]string) (tea.Cmd, error) { return nil, nil }}
	f.Start(60, theme.Palette{})
	press(f, tea.KeyDown)
	if !f.CheckboxFocused() {
		t.Fatal("down should reach the checkbox")
	}
	press(f, tea.KeySpace)
	if !f.Fields[1].Checked() {
		t.Fatal("space should toggle the focused checkbox")
	}
	press(f, tea.KeyDown)
	if !f.SubmitFocused() {
		t.Fatal("down from the last field should reach the submit button")
	}
	press(f, tea.KeyLeft)
	if !f.CancelFocused() {
		t.Fatal("left should move to Cancel")
	}
	if _, done := press(f, tea.KeyEnter); !done {
		t.Fatal("Enter on Cancel should close the form")
	}
}

func TestConfirmationStartsOnNoAndSubmitsOnYes(t *testing.T) {
	confirmed := false
	f := &Form{Title: "Delete", OnSubmit: func([]string) (tea.Cmd, error) { confirmed = true; return nil, nil }}
	f.Start(60, theme.Palette{})
	if !f.IsConfirmation() || !f.CancelFocused() {
		t.Fatal("a confirmation should start on No")
	}
	press(f, tea.KeyRight)
	if _, done := press(f, tea.KeyEnter); !done || !confirmed {
		t.Fatal("Enter on Yes should submit the confirmation")
	}
	if _, done := press(&Form{OnSubmit: f.OnSubmit}, tea.KeyEscape); !done {
		t.Fatal("Esc should cancel a confirmation")
	}
}

func TestPasteReachesOnlyTheFocusedInput(t *testing.T) {
	f := &Form{Fields: []Field{Input("A", "", false), Checkbox("B", false)}}
	f.Start(60, theme.Palette{})
	if _, handled := f.Paste(tea.PasteMsg{Content: "colado"}); !handled || f.Fields[0].Value() != "colado" {
		t.Fatalf("paste into the focused input: handled=%v value=%q", handled, f.Fields[0].Value())
	}
	f.Click(1)
	if _, handled := f.Paste(tea.PasteMsg{Content: "x"}); handled || !f.Fields[1].Checked() {
		t.Fatal("clicking the checkbox should toggle it, and paste should pass through it")
	}
}
