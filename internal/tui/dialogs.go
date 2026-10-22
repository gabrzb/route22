package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/tui/form"
	"ssh-client/internal/tui/theme"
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

	cancelLabel, submitLabel := "Cancelar", f.SubmitLabel
	if f.IsConfirmation() {
		cancelLabel, submitLabel = "Não", "Sim"
	}
	cancel := m.modalButton(dialogCancel, cancelLabel, f.CancelFocused())
	submit := m.modalButton(dialogSubmit, submitLabel, f.SubmitFocused())
	const gap = 2
	buttonX := rect.Min.X + (width-cancel.Width()-submit.Width()-gap)/2
	cancel.X(buttonX).Y(rect.Max.Y - cancel.Height() - 1)
	submit.X(buttonX + cancel.Width() + gap).Y(cancel.GetY())
	return lipgloss.NewCompositor(frame, cancel, submit)
}

func (m *Model) dialogBody(width, rows int) (lines []string, fieldAt []int) {
	f := m.form
	p := m.colors()
	muted := theme.Style(p.Muted)
	title := safeLine(f.Title)
	if f.IsConfirmation() {
		title += "?"
	}
	lines = []string{m.heading(title, true)}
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
			lines[0] = align(lines[0], position, width)
		}
		start := windowStart(fieldIndex, visible)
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
		lines = append(lines, theme.Style(p.Error).Bold(true).Render(safeLine(f.Err.Error())))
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
	border, buttonColor := lipgloss.RoundedBorder(), p.Muted
	if highlighted {
		border, buttonColor = lipgloss.ThickBorder(), p.Accent
	}
	if id == dialogCancel {
		buttonColor = p.Error
	}
	style := theme.Style(buttonColor).Bold(highlighted).Border(border).Padding(0, 2)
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
		return m.submit(m.form)
	case dialogCancel:
		m.form = nil
	default:
		f := m.form
		rect, _, fieldAt := m.modalLayout(m.layout())
		line := mouse.Y - rect.Min.Y - 1
		if mouse.X <= rect.Min.X || mouse.X >= rect.Max.X-1 || line < 0 || line >= len(fieldAt) || fieldAt[line] < 0 {
			return nil
		}
		return f.Click(fieldAt[line])
	}
	return nil
}

func (m *Model) profilesView(rect image.Rectangle) string {
	muted := theme.Style(m.colors().Muted)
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
