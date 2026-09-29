package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *Model) dialog(rect image.Rectangle) string {
	f := m.form
	p := m.colors()
	muted := colorStyle(p.muted)
	width, height := rect.Dx()-4, rect.Dy()-2
	lines := []string{m.heading(f.title, true)}
	if f.detail != "" {
		detail := strings.Split(ansi.Wrap(safeLine(f.detail), width, "/"), "\n")
		lines = append(lines, muted.Render(detail[0]))
		if len(detail) == 2 {
			lines = append(lines, muted.Render(detail[1]))
		} else if len(detail) > 2 {
			lines = append(lines, muted.Render("…"+detail[len(detail)-1]))
		}
	}
	rule := muted.Faint(true).Render(strings.Repeat("─", width))
	if len(f.fields) > 0 {
		lines = append(lines, rule)
		step := 2
		if formColumns(width) {
			step = 1
		}
		reserved := 2
		if f.err != nil {
			reserved++
		}
		visible := max(1, (height-len(lines)-reserved)/step)
		if len(f.fields) > visible {
			position := muted.Render(fmt.Sprintf("%d/%d", f.focus+1, len(f.fields)))
			lines[0] = align(lines[0], position, width)
		}
		start := windowStart(f.focus, visible)
		for i := start; i < min(len(f.fields), start+visible); i++ {
			field := f.fields[i]
			label, style := "  "+field.label, muted
			if i == f.focus {
				label, style = "› "+field.label, colorStyle(p.accent).Bold(true)
			}
			if step == 1 {
				pad := strings.Repeat(" ", max(1, formLabelWidth-ansi.StringWidth(label)))
				lines = append(lines, style.Render(label)+pad+field.input.View())
			} else {
				lines = append(lines, style.Render(label), "  "+field.input.View())
			}
		}
	}
	if f.err != nil {
		lines = append(lines, colorStyle(p.error).Bold(true).Render(safeLine(f.err.Error())))
	}
	for len(lines) < height-2 {
		lines = append(lines, "")
	}
	lines = append(lines, rule)
	confirm := m.actionStyle(false)
	lines = append(lines, confirm.Render(f.confirmButton())+"  "+muted.Render(cancelButton))
	return m.box(rect, lines, true)
}

const cancelButton = "[Cancelar]"

func (f *form) confirmButton() string {
	switch f.action {
	case connectAction, authenticateAction:
		return "[Conectar]"
	case editSessionAction:
		return "[Salvar]"
	case forwardAction:
		return "[Abrir túnel]"
	default:
		return "[Confirmar]"
	}
}

func (m *Model) dialogClick(mouse tea.Mouse) tea.Cmd {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft {
		return nil
	}
	l := m.layout()
	if m.form.isConfirmation() {
		switch m.confirmation(l).Hit(mouse.X, mouse.Y).ID() {
		case confirmYes:
			return m.chooseConfirmation(true)
		case confirmNo:
			return m.chooseConfirmation(false)
		}
		return nil
	}
	rect := l.main
	x := mouse.X - rect.Min.X - 2
	if mouse.Y != rect.Max.Y-2 || x < 0 {
		return nil
	}
	confirmWidth := ansi.StringWidth(m.form.confirmButton())
	if x < confirmWidth {
		return m.submit(m.form)
	}
	cancelStart := confirmWidth + 2
	if x >= cancelStart && x < cancelStart+len(cancelButton) {
		m.form = nil
	}
	return nil
}

func (m *Model) profilesView(rect image.Rectangle) string {
	lines := []string{m.heading("Servidores salvos", true), ""}
	width, rows := rect.Dx()-4, rect.Dy()-4
	if len(m.profiles) == 0 {
		lines = append(lines, "Nenhum servidor salvo.")
	}
	start := windowStart(m.profileIndex, rows)
	for i := start; i < min(len(m.profiles), start+rows); i++ {
		lines = append(lines, m.row(safeLine(profileName(m.profiles[i])), width, i == m.profileIndex, true))
	}
	return m.box(rect, lines, true)
}
