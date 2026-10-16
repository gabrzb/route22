package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	dialogCancel  = "cancel"
	dialogSubmit  = "submit"
	dialogPadding = 6 // Two frame borders, one gap and three button rows.
)

func (m *Model) modalWidth() int { return min(58, m.width-4) }

// modalLayout centers the dialog. fieldAt maps each body line to its field, or -1.
func (m *Model) modalLayout(l layout) (rect image.Rectangle, lines []string, fieldAt []int) {
	workspace := l.sidebar.Union(l.main)
	width := m.modalWidth()
	lines, fieldAt = m.dialogBody(width-4, workspace.Dy()-dialogPadding)
	height := len(lines) + dialogPadding
	x := workspace.Min.X + (workspace.Dx()-width)/2
	y := workspace.Min.Y + (workspace.Dy()-height)/2
	return image.Rect(x, y, x+width, y+height), lines, fieldAt
}

func (m *Model) modal(l layout) *lipgloss.Compositor {
	f := m.form
	rect, lines, _ := m.modalLayout(l)
	width := rect.Dx()
	lines = append(lines, "", "", "", "")
	frame := lipgloss.NewLayer(m.box(rect, lines, true)).X(rect.Min.X).Y(rect.Min.Y)

	cancelLabel, submitLabel := "Cancelar", f.submitLabel
	cancelFocused, submitFocused := f.focus == len(f.fields), f.focus == len(f.fields)+1
	if f.isConfirmation() {
		cancelLabel, submitLabel = "Não", "Sim"
		cancelFocused, submitFocused = !f.confirmYes, f.confirmYes
	}
	cancel := m.modalButton(dialogCancel, cancelLabel, cancelFocused)
	submit := m.modalButton(dialogSubmit, submitLabel, submitFocused)
	const gap = 2
	buttonX := rect.Min.X + (width-cancel.Width()-submit.Width()-gap)/2
	cancel.X(buttonX).Y(rect.Max.Y - cancel.Height() - 1)
	submit.X(buttonX + cancel.Width() + gap).Y(cancel.GetY())
	return lipgloss.NewCompositor(frame, cancel, submit)
}

func (m *Model) dialogBody(width, rows int) (lines []string, fieldAt []int) {
	f := m.form
	p := m.colors()
	muted := colorStyle(p.muted)
	title := safeLine(f.title)
	if f.isConfirmation() {
		title += "?"
	}
	lines = []string{m.heading(title, true)}
	owner := map[int]int{}
	fieldHeight := 1
	if !formColumns(width) {
		fieldHeight = 2
	}
	errorRows := 0
	if f.err != nil {
		errorRows = 1
	}
	// Separate the title from the fields when every field still fits.
	if !f.isConfirmation() && rows-len(lines)-errorRows-1 >= len(f.fields)*fieldHeight {
		lines = append(lines, "")
	}
	if !f.isConfirmation() {
		visible := (rows - len(lines) - errorRows) / fieldHeight
		fieldIndex := min(f.focus, len(f.fields)-1)
		if len(f.fields) > visible {
			position := muted.Render(fmt.Sprintf("%d/%d", fieldIndex+1, len(f.fields)))
			lines[0] = align(lines[0], position, width)
		}
		start := windowStart(fieldIndex, visible)
		for i := start; i < min(len(f.fields), start+visible); i++ {
			field := f.fields[i]
			label, style := "  "+field.label, muted
			if i == f.focus {
				label, style = "› "+field.label, colorStyle(p.accent).Bold(true)
			}
			if fieldHeight == 1 {
				pad := strings.Repeat(" ", max(1, formLabelWidth-ansi.StringWidth(label)))
				lines = append(lines, style.Render(label)+pad+field.view())
				owner[len(lines)-1] = i
			} else {
				lines = append(lines, style.Render(label), "  "+field.view())
				owner[len(lines)-2], owner[len(lines)-1] = i, i
			}
		}
	}
	if f.err != nil {
		lines = append(lines, colorStyle(p.error).Bold(true).Render(safeLine(f.err.Error())))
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

func (m *Model) modalButton(id, label string, highlighted bool) *lipgloss.Layer {
	p := m.colors()
	border, buttonColor := lipgloss.RoundedBorder(), p.muted
	if highlighted {
		border, buttonColor = lipgloss.ThickBorder(), p.accent
	}
	if id == dialogCancel {
		// Cancel and No are always red; focus shows as a thick, bold border.
		buttonColor = p.error
	}
	style := colorStyle(buttonColor).Bold(highlighted).Border(border).Padding(0, 2)
	if buttonColor != nil {
		style = style.BorderForeground(buttonColor)
	}
	return lipgloss.NewLayer(style.Render(label)).ID(id).Z(1)
}

func (m *Model) dialogClick(mouse tea.Mouse) tea.Cmd {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft {
		return nil
	}
	switch m.modal(m.layout()).Hit(mouse.X, mouse.Y).ID() {
	case dialogSubmit:
		m.form.confirmYes = m.form.isConfirmation()
		return m.submit(m.form)
	case dialogCancel:
		m.form = nil
	default:
		// A click on a field focuses it; on a checkbox it also toggles it.
		f := m.form
		rect, _, fieldAt := m.modalLayout(m.layout())
		line := mouse.Y - rect.Min.Y - 1
		if mouse.X <= rect.Min.X || mouse.X >= rect.Max.X-1 || line < 0 || line >= len(fieldAt) || fieldAt[line] < 0 {
			return nil
		}
		i := fieldAt[line]
		if f.fields[i].checkbox {
			f.fields[i].checked = !f.fields[i].checked
		}
		return f.moveFocus(i)
	}
	return nil
}

func (m *Model) profilesView(rect image.Rectangle) string {
	muted := colorStyle(m.colors().muted)
	width, rows := rect.Dx()-4, listRows(rect, shortListTop)
	matches := m.visibleProfiles()
	heading := m.heading("Servidores salvos", true)
	if m.profileSearch.Value() != "" {
		heading = align(heading, muted.Render(fmt.Sprintf("%d de %d", len(matches), len(m.profiles))), width)
	}
	lines := []string{heading, m.profileSearch.View()}
	switch {
	case len(m.profiles) == 0:
		lines = append(lines, muted.Render("  Nenhum servidor salvo"))
	case len(matches) == 0:
		lines = append(lines, muted.Render("  Nenhum servidor encontrado"))
	}
	start := windowStart(m.profileIndex, rows)
	for i := start; i < min(len(matches), start+rows); i++ {
		p := matches[i]
		label := safeLine(profileName(p))
		if p.Alias != "" {
			// Show the endpoint too, since the search also matches it.
			label += "  " + muted.Render(safeLine(profileEndpoint(p)))
		}
		lines = append(lines, m.row(label, width, i == m.profileIndex, true))
	}
	return m.box(rect, lines, true)
}

func (m *Model) confirmationKey(key string) tea.Cmd {
	f := m.form
	switch key {
	case "left":
		f.confirmYes = false
	case "right":
		f.confirmYes = true
	case "tab", "shift+tab":
		f.confirmYes = !f.confirmYes
	case "enter", "space":
		if f.confirmYes {
			return m.submit(f)
		}
		m.form = nil
	case "esc":
		m.form = nil
	}
	return nil
}
