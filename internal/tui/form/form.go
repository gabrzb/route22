// Package form holds the state and keyboard behavior of the modal forms: text
// fields, checkboxes, the Cancel and submit buttons, and Yes/No confirmations.
// Drawing the form is left to the caller.
package form

import (
	"errors"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/theme"
)

// LabelWidth is the label column when labels and fields share a line.
const LabelWidth = 24

// Inline reports whether a form of the given width puts each label beside its
// field instead of above it.
func Inline(width int) bool { return width >= 48 }

type Field struct {
	Label    string
	input    textinput.Model
	checkbox bool // toggled with Space; its value is "1" when checked
	checked  bool
}

func Input(label, value string, password bool) Field {
	in := textinput.New()
	in.Prompt = ""
	in.CharLimit = 4096
	in.KeyMap.Paste.SetEnabled(false)
	in.SetValue(value)
	if password {
		in.EchoMode = textinput.EchoPassword
	}
	return Field{Label: label, input: in}
}

func Checkbox(label string, checked bool) Field {
	return Field{Label: label, input: textinput.New(), checkbox: true, checked: checked}
}

func (f Field) WithPlaceholder(placeholder string) Field {
	f.input.Placeholder = placeholder
	return f
}

func (f Field) IsCheckbox() bool { return f.checkbox }

func (f Field) Checked() bool { return f.checked }

func (f *Field) SetValue(value string) { f.input.SetValue(value) }

// Value is the text of an input, or "1" for a checked checkbox and "" otherwise.
func (f Field) Value() string {
	switch {
	case !f.checkbox:
		return f.input.Value()
	case f.checked:
		return "1"
	default:
		return ""
	}
}

func (f Field) View() string {
	switch {
	case !f.checkbox:
		return f.input.View()
	case f.checked:
		return "[x]"
	default:
		return "[ ]"
	}
}

// SubmitFunc receives the field values. An error keeps the form open and shows it.
type SubmitFunc func(values []string) (tea.Cmd, error)

// OneValue adapts a handler for a form with a single required field.
func OneValue(handle func(value string) (tea.Cmd, error)) SubmitFunc {
	return func(values []string) (tea.Cmd, error) {
		if values[0] == "" {
			return nil, errors.New("fill in the field")
		}
		return handle(values[0])
	}
}

// Form is a list of fields followed by Cancel and submit buttons. Without
// fields it is a Yes/No confirmation of its title.
type Form struct {
	Title string
	// Details are lines shown under the title, wrapped to the dialog width. In a
	// dialog too short for all of them, the last ones are cut first.
	Details     []string
	SubmitLabel string
	Fields      []Field
	OnSubmit    SubmitFunc
	// OnCancel, when set, runs when the form closes without a successful submit.
	OnCancel func()
	// Err is shown below the fields until the next submit.
	Err error

	focus      int // a field, then Cancel, then the submit button
	confirmYes bool
	submitted  bool
}

// Start prepares the form to open and focuses its first field.
func (f *Form) Start(width int, p theme.Palette) tea.Cmd {
	if f.SubmitLabel == "" {
		f.SubmitLabel = "Confirm"
	}
	f.Resize(width)
	f.SetStyles(p)
	if len(f.Fields) > 0 {
		return f.Fields[0].input.Focus()
	}
	return nil
}

func (f *Form) Resize(width int) {
	gutter := 2
	if Inline(width) {
		gutter = LabelWidth
	}
	for i := range f.Fields {
		f.Fields[i].input.SetWidth(max(1, min(70, width-gutter-1)))
	}
}

func (f *Form) SetStyles(p theme.Palette) {
	styles := theme.InputStyles(p)
	for i := range f.Fields {
		f.Fields[i].input.SetStyles(styles)
	}
}

func (f *Form) IsConfirmation() bool { return len(f.Fields) == 0 }

// Focus is the index of the focused field, len(Fields) for Cancel and
// len(Fields)+1 for the submit button.
func (f *Form) Focus() int { return f.focus }

func (f *Form) CancelFocused() bool {
	if f.IsConfirmation() {
		return !f.confirmYes
	}
	return f.focus == len(f.Fields)
}

func (f *Form) SubmitFocused() bool {
	if f.IsConfirmation() {
		return f.confirmYes
	}
	return f.focus == len(f.Fields)+1
}

func (f *Form) CheckboxFocused() bool {
	return f.focus < len(f.Fields) && f.Fields[f.focus].checkbox
}

func (f *Form) focusedInput() *textinput.Model {
	if f.focus >= len(f.Fields) || f.Fields[f.focus].checkbox {
		return nil
	}
	return &f.Fields[f.focus].input
}

func (f *Form) moveFocus(index int) tea.Cmd {
	if in := f.focusedInput(); in != nil {
		in.Blur()
	}
	f.focus = index
	if in := f.focusedInput(); in != nil {
		return in.Focus()
	}
	return nil
}

// Key handles a key press. done reports that the form was cancelled or
// submitted successfully and should close.
func (f *Form) Key(key tea.KeyPressMsg) (cmd tea.Cmd, done bool) {
	name := key.String()
	if f.IsConfirmation() {
		return f.confirmationKey(name)
	}
	cancel := len(f.Fields)
	submit := cancel + 1
	focusCount := submit + 1
	switch name {
	case "esc":
		return nil, true
	case "tab":
		return f.moveFocus((f.focus + 1) % focusCount), false
	case "shift+tab":
		return f.moveFocus((f.focus + focusCount - 1) % focusCount), false
	case "up":
		return f.moveFocus((min(f.focus, cancel) + cancel - 1) % cancel), false
	case "down":
		if f.focus >= cancel {
			return nil, false
		}
		if f.focus == cancel-1 {
			return f.moveFocus(submit), false
		}
		return f.moveFocus(f.focus + 1), false
	}

	if f.CheckboxFocused() {
		switch name {
		case "space":
			f.Fields[f.focus].checked = !f.Fields[f.focus].checked
		case "enter":
			return f.Submit()
		}
		return nil, false
	}
	if in := f.focusedInput(); in != nil {
		if name == "enter" {
			return f.Submit()
		}
		*in, cmd = in.Update(key)
		return cmd, false
	}
	switch name {
	case "left":
		return f.moveFocus(cancel), false
	case "right":
		return f.moveFocus(submit), false
	case "enter", "space":
		if f.focus == submit {
			return f.Submit()
		}
		return nil, true
	}
	return nil, false
}

func (f *Form) confirmationKey(key string) (tea.Cmd, bool) {
	switch key {
	case "left":
		f.confirmYes = false
	case "right":
		f.confirmYes = true
	case "tab", "shift+tab":
		f.confirmYes = !f.confirmYes
	case "enter", "space":
		if f.confirmYes {
			return f.Submit()
		}
		return nil, true
	case "esc":
		return nil, true
	}
	return nil, false
}

// Paste inserts pasted text into the focused input. handled is false when no
// input has focus, so the caller may pass the paste on.
func (f *Form) Paste(msg tea.PasteMsg) (cmd tea.Cmd, handled bool) {
	in := f.focusedInput()
	if in == nil {
		return nil, false
	}
	*in, cmd = in.Update(msg)
	return cmd, true
}

// Click focuses the clicked field, toggling it if it is a checkbox.
func (f *Form) Click(field int) tea.Cmd {
	if f.Fields[field].checkbox {
		f.Fields[field].checked = !f.Fields[field].checked
	}
	return f.moveFocus(field)
}

// Submit passes the values to OnSubmit. On success it clears the password
// fields and reports done; on error it keeps the form open with Err set.
func (f *Form) Submit() (cmd tea.Cmd, done bool) {
	f.confirmYes = f.IsConfirmation()
	values := make([]string, len(f.Fields))
	for i := range f.Fields {
		values[i] = f.Fields[i].Value()
	}
	// Marked before OnSubmit runs, so a form it opens does not cancel this one.
	f.submitted = true
	cmd, err := f.OnSubmit(values)
	if err != nil {
		f.submitted = false
		f.Err = err
		return nil, false
	}
	for i := range f.Fields {
		if f.Fields[i].input.EchoMode == textinput.EchoPassword {
			f.Fields[i].input.Reset()
		}
	}
	return cmd, true
}

// Submitted reports whether the form was submitted successfully.
func (f *Form) Submitted() bool { return f.submitted }
