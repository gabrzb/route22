package tui

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type palette struct {
	name                       string
	accent, text, muted, error color.Color
	background                 color.Color
	selected, selectedText     color.Color
}

var themes = []palette{
	{"Oceano", lipgloss.Color("#70DFDC"), lipgloss.Color("#F0F5F5"), lipgloss.Color("#ABBFC7"), lipgloss.Color("#FFA6A6"), lipgloss.Color("#14232C"), lipgloss.Color("#22505C"), lipgloss.Color("#FFFFFF")},
	{"Âmbar", lipgloss.Color("#FFD184"), lipgloss.Color("#FCF4E5"), lipgloss.Color("#C8BBA6"), lipgloss.Color("#FFA69B"), lipgloss.Color("#231B13"), lipgloss.Color("#544021"), lipgloss.Color("#FFFFFF")},
	{"Claro", lipgloss.Color("#074775"), lipgloss.Color("#18232D"), lipgloss.Color("#4E5D6A"), lipgloss.Color("#991F30"), lipgloss.Color("#F5F8FB"), lipgloss.Color("#C5DEEE"), lipgloss.Color("#142534")},
}

func (m *Model) rows() int { return max(1, m.height-10) }

func (m *Model) View() tea.View {
	p := themes[m.theme]
	accent := lipgloss.NewStyle().Foreground(p.accent).Bold(true)
	muted := lipgloss.NewStyle().Foreground(p.muted)
	clip := func(s string) string { return ansi.Truncate(s, max(1, m.width-4), "…") }

	lines := []string{accent.Render("SSH CLIENT") + muted.Render("  /  "+p.name), ""}
	switch {
	case m.form != nil:
		f := m.form
		lines = append(lines, accent.Render(clip(f.title)))
		if f.detail != "" {
			detail := ansi.Wrap(safeLine(f.detail), max(1, m.width-4), "/")
			for _, line := range strings.Split(detail, "\n") {
				lines = append(lines, muted.Render(clip(line)))
			}
		}
		for i, field := range f.fields {
			style := muted
			if i == f.focus {
				style = accent
			}
			lines = append(lines, style.Render(clip(field.label)), clip(field.input.View()))
		}
		if f.err != nil {
			lines = append(lines, lipgloss.NewStyle().Foreground(p.error).Render(clip(safeLine(f.err.Error()))))
		}
		if len(f.fields) == 0 {
			lines = append(lines, "", muted.Render("Enter confirmar  Esc cancelar"))
		} else {
			lines = append(lines, "", muted.Render("Tab próximo campo  Enter enviar  Esc cancelar"))
		}
	case m.preview != nil:
		lines = append(lines, accent.Render(clip(safeLine(m.title))), "")
		lines = append(lines, strings.Split(m.preview.View(), "\n")...)
		lines = append(lines, muted.Render("↑↓ rolar  Esc voltar"))
	case m.showHelp:
		lines = append(lines, accent.Render("Atalhos"), "",
			"n  Nova conexão       p  Servidores salvos",
			"Tab / Shift+Tab       Alternar conexão",
			"s  Terminal SSH       x  Desconectar",
			"↓ ↑  Selecionar       Enter  Abrir ou ver texto",
			"←  Pasta pai          g  Ir para pasta",
			"r  Atualizar          m  Criar pasta",
			"d  Baixar arquivo     u  Enviar arquivo",
			"F2 Renomear           Delete Excluir",
			"t  Trocar tema        q  Sair", "", muted.Render("Esc voltar"))
	case m.showProfiles:
		lines = append(lines, accent.Render("Servidores salvos"), "")
		if len(m.profiles) == 0 {
			lines = append(lines, muted.Render("Nenhum servidor salvo."))
		}
		start := max(0, m.profileIndex-m.rows()+1)
		for i := start; i < min(len(m.profiles), start+m.rows()); i++ {
			lines = append(lines, m.row(clip(safeLine(profileName(m.profiles[i]))), i == m.profileIndex))
		}
		lines = append(lines, "", muted.Render("Enter conectar  Delete esquecer  n novo  Esc voltar"))
	default:
		lines = append(lines, m.browser(clip)...)
	}
	if m.settingsErr != nil {
		lines = append(lines, lipgloss.NewStyle().Foreground(p.error).Render(clip(safeLine("SQLite: "+m.settingsErr.Error()))))
	}
	for i, line := range lines {
		lines[i] = "  " + clip(line)
	}
	out := lipgloss.NewStyle().Foreground(p.text).Background(p.background).Width(m.width).Height(m.height)
	v := tea.NewView(out.Render(strings.Join(lines, "\n")))
	v.AltScreen = true
	return v
}

func (m *Model) row(label string, selected bool) string {
	if !selected {
		return "  " + label
	}
	p := themes[m.theme]
	return lipgloss.NewStyle().Foreground(p.selectedText).Background(p.selected).Bold(true).
		Width(max(1, m.width-4)).Render("› " + label)
}

func (m *Model) browser(clip func(string) string) []string {
	p := themes[m.theme]
	accent := lipgloss.NewStyle().Foreground(p.accent).Bold(true)
	muted := lipgloss.NewStyle().Foreground(p.muted)
	t := m.current()
	if t == nil {
		return []string{accent.Render("Conexões SSH"), "", "Nenhuma conexão aberta.",
			"", muted.Render("n nova conexão  p salvos  t tema  ? atalhos  q sair")}
	}
	session := fmt.Sprintf("%d/%d  %s", m.active+1, len(m.tabs), safeLine(t.name))
	lines := []string{accent.Render(clip(session))}
	if t.dir != "" {
		lines = append(lines, muted.Render(clip(safeLine(t.dir))), "")
		if len(t.entries) == 0 {
			lines = append(lines, muted.Render("Pasta vazia."))
		}
		rows := m.rows()
		if t.failed {
			rows = max(1, rows-2)
		}
		start := max(0, t.cursor-rows+1)
		for i := start; i < min(len(t.entries), start+rows); i++ {
			e := t.entries[i]
			name := safeLine(e.Name)
			switch {
			case e.IsDir():
				name += "/"
			case e.IsFile():
				size := fmt.Sprintf("%d B", e.Size)
				if space := m.width - 8 - ansi.StringWidth(size); space > 0 {
					name = ansi.Truncate(name, space, "…")
					name += strings.Repeat(" ", max(1, space-ansi.StringWidth(name))) + " " + size
				}
			default:
				name += "  [especial]"
			}
			lines = append(lines, m.row(ansi.Truncate(name, max(1, m.width-6), "…"), i == t.cursor))
		}
	}
	status := muted
	if t.failed {
		status = status.Foreground(p.error)
	}
	lines = append(lines, "")
	notice := strings.Split(ansi.Wrap(safeLine(t.notice), max(1, m.width-4), ""), "\n")
	for _, line := range notice[:min(3, len(notice))] {
		lines = append(lines, status.Render(clip(line)))
	}
	lines = append(lines, "", muted.Render("Tab conexões  n nova  p salvos  s terminal  ? atalhos"))
	if t.dir != "" {
		lines = append(lines, muted.Render("Enter abrir  d baixar  u enviar  F2 renomear  Del excluir"))
	}
	return lines
}
