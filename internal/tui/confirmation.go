package tui

import (
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	confirmYes = "Sim"
	confirmNo  = "Não"
)

func (m *Model) confirmation(l layout) *lipgloss.Compositor {
	f, p := m.form, m.colors()
	workspace := l.sidebar.Union(l.main)
	width := min(58, workspace.Dx()-4)
	textWidth := width - 4
	lines := []string{m.heading(f.title+"?", true)}
	if f.detail != "" {
		detail := strings.Split(ansi.Wrap(safeLine(f.detail), textWidth, "/"), "\n")
		maxRows := min(3, workspace.Dy()-7)
		if f.err != nil {
			maxRows--
		}
		if len(detail) > maxRows {
			detail = append(detail[:maxRows-1], pathLine("…"+detail[len(detail)-1], textWidth))
		}
		for _, line := range detail {
			lines = append(lines, colorStyle(p.muted).Render(line))
		}
	}
	if f.err != nil {
		lines = append(lines, colorStyle(p.error).Bold(true).Render(safeLine(f.err.Error())))
	}
	const buttonHeight = 3
	height := len(lines) + buttonHeight + 3
	x := workspace.Min.X + (workspace.Dx()-width)/2
	y := workspace.Min.Y + (workspace.Dy()-height)/2
	rect := image.Rect(x, y, x+width, y+height)
	lines = append(lines, "", "", "", "")
	frame := lipgloss.NewLayer(m.box(rect, lines, true)).X(x).Y(y)

	yes := m.confirmationButton(confirmYes, f.confirmYes)
	no := m.confirmationButton(confirmNo, !f.confirmYes)
	const gap = 2
	yesX := rect.Min.X + (width-yes.Width()-no.Width()-gap)/2
	yes.X(yesX).Y(rect.Max.Y - buttonHeight - 1)
	no.X(yesX + yes.Width() + gap).Y(yes.GetY())
	return lipgloss.NewCompositor(frame, yes, no)
}

func (m *Model) confirmationButton(label string, focused bool) *lipgloss.Layer {
	p := m.colors()
	border, buttonColor := lipgloss.RoundedBorder(), p.muted
	if focused {
		border, buttonColor = lipgloss.ThickBorder(), p.accent
		if label == confirmYes {
			switch m.form.action {
			case deleteSessionAction, deleteFileAction, deleteDirAction, forgetAction:
				buttonColor = p.error
			}
		}
	}
	style := colorStyle(buttonColor).Bold(focused).Border(border).Padding(0, 2)
	if buttonColor != nil {
		style = style.BorderForeground(buttonColor)
	}
	return lipgloss.NewLayer(style.Render(label)).ID(label).Z(1)
}

func (m *Model) confirmationKey(key string) tea.Cmd {
	f := m.form
	switch key {
	case "left":
		f.confirmYes = true
	case "right":
		f.confirmYes = false
	case "tab", "shift+tab":
		f.confirmYes = !f.confirmYes
	case "enter", "space":
		return m.chooseConfirmation(f.confirmYes)
	case "esc":
		m.form = nil
	}
	return nil
}

func (m *Model) chooseConfirmation(yes bool) tea.Cmd {
	if !yes {
		m.form = nil
		return nil
	}
	m.form.confirmYes = true
	return m.submit(m.form)
}
