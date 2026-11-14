package components

import (
	"fmt"
	"image"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// Layer IDs of the dialog buttons, for hit testing clicks.
const (
	ButtonCancel = "cancel"
	ButtonSubmit = "submit"
)

// DialogPadding is the dialog height beyond its body: two frame borders, one
// gap and three button rows.
const DialogPadding = 6

// FormBody renders the title, the fields that fit in rows and the error of a
// form. fieldAt maps each body line to its field, or -1.
func FormBody(p theme.Palette, f *form.Form, width, rows int) (lines []string, fieldAt []int) {
	muted := theme.Style(p.Muted)
	title := SafeLine(f.Title)
	if f.IsConfirmation() {
		title += "?"
	}
	lines = []string{Heading(p, title, true)}
	lines = append(lines, formDetails(f.Details, width, rows-len(lines))...)
	owner := map[int]int{}
	fieldHeight := 1
	if !form.Inline(width) {
		fieldHeight = 2
	}
	errorRows := 0
	if f.Err != nil {
		errorRows = 1
	}
	if !f.IsConfirmation() && rows-len(lines)-errorRows-1 >= len(f.Fields)*fieldHeight {
		lines = append(lines, "")
	}
	if !f.IsConfirmation() {
		visible := (rows - len(lines) - errorRows) / fieldHeight
		fieldIndex := min(f.Focus(), len(f.Fields)-1)
		if len(f.Fields) > visible {
			position := muted.Render(fmt.Sprintf("%d/%d", fieldIndex+1, len(f.Fields)))
			lines[0] = Align(lines[0], position, width)
		}
		start := WindowStart(fieldIndex, visible)
		for i := start; i < min(len(f.Fields), start+visible); i++ {
			field := f.Fields[i]
			label, style := "  "+field.Label, muted
			if i == f.Focus() {
				label, style = "› "+field.Label, theme.Style(p.Accent).Bold(true)
			}
			if fieldHeight == 1 {
				pad := strings.Repeat(" ", max(1, form.LabelWidth-ansi.StringWidth(label)))
				lines = append(lines, style.Render(label)+pad+field.View())
				owner[len(lines)-1] = i
			} else {
				lines = append(lines, style.Render(label), "  "+field.View())
				owner[len(lines)-2], owner[len(lines)-1] = i, i
			}
		}
	}
	if f.Err != nil {
		lines = append(lines, theme.Style(p.Error).Bold(true).Render(SafeLine(f.Err.Error())))
	}
	fieldAt = make([]int, len(lines))
	for line := range fieldAt {
		if field, ok := owner[line]; ok {
			fieldAt[line] = field
		} else {
			fieldAt[line] = -1
		}
	}
	return lines, fieldAt
}

// Button draws a dialog button. Cancel is always red so it is never mistaken
// for the action.
func Button(p theme.Palette, id, label string, highlighted bool) *lipgloss.Layer {
	border, buttonColor := lipgloss.RoundedBorder(), p.Border
	if highlighted {
		border, buttonColor = lipgloss.ThickBorder(), p.Button
	}
	if id == ButtonCancel {
		buttonColor = p.ButtonDanger
	}
	style := theme.Style(buttonColor).Bold(highlighted).Border(border).Padding(0, 2)
	if buttonColor != nil {
		style = style.BorderForeground(buttonColor)
	}
	return lipgloss.NewLayer(style.Render(label)).ID(id).Z(1)
}

// Dialog draws the form's body from FormBody in a frame at rect, with the
// Cancel and submit buttons centered at the bottom.
func Dialog(p theme.Palette, f *form.Form, rect image.Rectangle, body []string) *lipgloss.Compositor {
	width := rect.Dx()
	lines := append(body, "", "", "", "")
	frame := lipgloss.NewLayer(Box(p, rect, lines, true)).X(rect.Min.X).Y(rect.Min.Y)

	cancelLabel, submitLabel := "Cancel", f.SubmitLabel
	if f.IsConfirmation() {
		cancelLabel, submitLabel = "No", "Yes"
	}
	cancel := Button(p, ButtonCancel, cancelLabel, f.CancelFocused())
	submit := Button(p, ButtonSubmit, submitLabel, f.SubmitFocused())
	const gap = 2
	buttonX := rect.Min.X + (width-cancel.Width()-submit.Width()-gap)/2
	cancel.X(buttonX).Y(rect.Max.Y - cancel.Height() - 1)
	submit.X(buttonX + cancel.Width() + gap).Y(cancel.GetY())
	return lipgloss.NewCompositor(frame, cancel, submit)
}

// formDetails wraps the details to width, after a blank line when it fits,
// keeping at most rows lines.
func formDetails(details []string, width, rows int) []string {
	var wrapped []string
	for _, d := range details {
		wrapped = append(wrapped, strings.Split(ansi.Wrap(SafeLine(d), max(1, width), ""), "\n")...)
	}
	if len(wrapped) == 0 || rows <= 0 {
		return nil
	}
	if len(wrapped) < rows {
		return append([]string{""}, wrapped...)
	}
	return wrapped[:rows]
}
