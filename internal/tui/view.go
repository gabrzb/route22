package tui

import (
	"fmt"
	"image"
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
	{name: "Sem tema"},
	{"Oceano", lipgloss.Color("#70DFDC"), lipgloss.Color("#F0F5F5"), lipgloss.Color("#ABBFC7"), lipgloss.Color("#FFA6A6"), lipgloss.Color("#14232C"), lipgloss.Color("#22505C"), lipgloss.Color("#FFFFFF")},
	{"Âmbar", lipgloss.Color("#FFD184"), lipgloss.Color("#FCF4E5"), lipgloss.Color("#C8BBA6"), lipgloss.Color("#FFA69B"), lipgloss.Color("#231B13"), lipgloss.Color("#544021"), lipgloss.Color("#FFFFFF")},
	{"Claro", lipgloss.Color("#074775"), lipgloss.Color("#18232D"), lipgloss.Color("#4E5D6A"), lipgloss.Color("#991F30"), lipgloss.Color("#F5F8FB"), lipgloss.Color("#C5DEEE"), lipgloss.Color("#142534")},
}

func colorStyle(c color.Color) lipgloss.Style {
	style := lipgloss.NewStyle()
	if c != nil {
		style = style.Foreground(c)
	}
	return style
}

func clip(s string, width int) string { return ansi.Truncate(s, max(1, width), "…") }

func pathLine(s string, width int) string {
	if length := ansi.StringWidth(s); length > width {
		return ansi.TruncateLeft(s, length-width+1, "…")
	}
	return s
}

func (m *Model) View() tea.View {
	p := themes[m.theme]
	if !m.fitsTerminal() {
		message := clip(fmt.Sprintf("Amplie o terminal para %d × %d.", minWidth, minHeight), m.width)
		if m.overlay() {
			message += "\n" + clip("Esc voltar", m.width)
		}
		return terminalView(message, false)
	}
	l := m.layout()
	title := colorStyle(p.accent).Bold(true).Render(" SSH Client")
	if t := m.current(); t != nil {
		title += "  /  " + safeLine(t.name)
	}
	header := align(title, colorStyle(p.muted).Render(p.name+" "), m.width)
	content := lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(l.sidebar), " ", m.mainView(l))
	out := colorStyle(p.text)
	if p.background != nil {
		out = out.Background(p.background)
	}
	return terminalView(out.Render(header+"\n\n"+content+"\n"+m.footer()), !m.overlay())
}

func terminalView(content string, mouse bool) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	if mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func align(left, right string, width int) string {
	left = clip(left, width-ansi.StringWidth(right)-1)
	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}

func (m *Model) box(rect image.Rectangle, lines []string, focused bool) string {
	p := themes[m.theme]
	width, height := rect.Dx()-4, rect.Dy()-2
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Width(rect.Dx()).Height(rect.Dy())
	if focused && p.accent != nil {
		box = box.BorderForeground(p.accent)
	} else if p.muted != nil {
		box = box.BorderForeground(p.muted)
	}
	for i := range lines {
		lines[i] = " " + clip(lines[i], width)
	}
	return box.Render(strings.Join(lines[:min(len(lines), height)], "\n"))
}

func (m *Model) heading(title string, focused bool) string {
	p := themes[m.theme]
	if focused {
		return colorStyle(p.accent).Bold(true).Render("▸ " + title)
	}
	return lipgloss.NewStyle().Bold(true).Render(title)
}

func (m *Model) row(label string, width int, selected, focused bool) string {
	if !selected {
		return clip("  "+label, width)
	}
	label = clip("› "+label, width)
	style := lipgloss.NewStyle().Bold(true).Width(width)
	if focused {
		p := themes[m.theme]
		if p.selected == nil {
			style = style.Reverse(true)
		} else {
			style = style.Background(p.selected).Foreground(p.selectedText)
		}
	}
	return style.Render(label)
}

func sessionIcon(t *tab) string {
	switch {
	case t.conn != nil:
		return "●"
	case t.busy:
		return "◌"
	default:
		return "○"
	}
}

func (m *Model) sidebarView(rect image.Rectangle) string {
	focused := m.focus == sessionPane && !m.overlay()
	p := themes[m.theme]
	muted := colorStyle(p.muted)
	width, rows := rect.Dx()-4, rect.Dy()-4
	lines := []string{m.heading("Conexões", focused), muted.Render("n Nova")}
	if len(m.tabs) == 0 {
		lines = append(lines, muted.Render("Sem conexões"))
	}
	start := windowStart(m.active, rows)
	for i := start; i < min(len(m.tabs), start+rows); i++ {
		t := m.tabs[i]
		icon := sessionIcon(t)
		label := icon + " " + safeLine(t.name)
		lines = append(lines, m.row(label, width, i == m.active, focused))
	}
	return m.box(rect, lines, focused)
}

func (m *Model) overlay() bool {
	return m.form != nil || m.preview != nil || m.showProfiles
}

func (m *Model) mainView(l layout) string {
	switch {
	case m.form != nil:
		return m.dialog(l.main)
	case m.preview != nil:
		lines := []string{m.heading(safeLine(m.title), true), ""}
		lines = append(lines, strings.Split(m.preview.View(), "\n")...)
		lines = append(lines, "↑↓ Rolar · Esc Voltar")
		return m.box(l.main, lines, true)
	case m.showProfiles:
		return m.profilesView(l.main)
	}
	local := m.localView(l.local)
	remote := m.remoteView(l.remote)
	if l.local.Min.Y == l.remote.Min.Y {
		return lipgloss.JoinHorizontal(lipgloss.Top, local, " ", remote)
	}
	return lipgloss.JoinVertical(lipgloss.Left, local, "", remote)
}

func entryLabel(name string, dir, regular bool) string {
	switch {
	case dir:
		return "▸ " + safeLine(name) + "/"
	case regular:
		return "  " + safeLine(name)
	default:
		return "· " + safeLine(name)
	}
}

func (m *Model) fileHeader(title, dir string, width int, focused bool) []string {
	muted := colorStyle(themes[m.theme].muted)
	return []string{
		m.heading(title, focused),
		muted.Render(pathLine(safeLine(dir), width)),
		muted.Render("Nome"),
	}
}

func (m *Model) localView(rect image.Rectangle) string {
	l := m.local
	focused := m.focus == localPane
	width, rows := rect.Dx()-4, rect.Dy()-5
	lines := m.fileHeader("Local", l.dir, width, focused)
	if len(l.entries) == 0 {
		switch {
		case l.busy:
			lines = append(lines, "Carregando…")
		case l.dir != "":
			lines = append(lines, "Pasta vazia")
		case l.err != nil:
			lines = append(lines, "Pasta indisponível")
		}
	}
	start := windowStart(l.cursor, rows)
	for i := start; i < min(len(l.entries), start+rows); i++ {
		entry := l.entries[i]
		lines = append(lines, m.row(entryLabel(entry.Name(), entry.IsDir(), entry.Type().IsRegular()), width, i == l.cursor, focused))
	}
	return m.box(rect, lines, focused)
}

func (m *Model) remoteView(rect image.Rectangle) string {
	t := m.current()
	focused := m.focus == remotePane
	width, rows := rect.Dx()-4, rect.Dy()-5
	dir := ""
	if t != nil {
		dir = t.dir
	}
	lines := m.fileHeader("Remoto", dir, width, focused)
	switch {
	case t == nil:
		lines = append(lines, "n Nova conexão")
	case t.conn == nil && t.busy:
		lines = append(lines, "Conectando…")
	case t.conn == nil:
		lines = append(lines, "Sessão desconectada", "1 · Enter Reconectar")
	case t.conn.Files == nil:
		lines = append(lines, "SFTP indisponível", "s Abrir terminal SSH")
	case t.busy && t.dir == "":
		lines = append(lines, "Carregando…")
	case len(t.entries) == 0 && t.dir != "":
		lines = append(lines, "Pasta vazia")
	}
	if t != nil {
		start := windowStart(t.cursor, rows)
		for i := start; i < min(len(t.entries), start+rows); i++ {
			entry := t.entries[i]
			label := entryLabel(entry.Name, entry.IsDir(), entry.IsFile())
			if entry.IsFile() && width >= 22 {
				label = align(label, fmt.Sprintf("%d B", entry.Size), width-2)
			}
			lines = append(lines, m.row(label, width, i == t.cursor, focused))
		}
	}
	return m.box(rect, lines, focused)
}

func (m *Model) footer() string {
	p := themes[m.theme]
	statusStyle := colorStyle(p.muted)
	global := " Tab Foco  [ ] Sessões  n Nova  p Salvos  s SSH  t Tema  ? Ajuda"
	if m.width < 66 {
		global = " Tab Foco  n Nova  p Salvos  t Tema  ? Ajuda"
	}
	context := " 1 Conexões   2 Local   3 Remoto"
	status := ""
	t := m.current()
	if t != nil {
		status = t.notice
		if t.failed {
			statusStyle = colorStyle(p.error).Bold(true)
		}
	}
	switch m.focus {
	case sessionPane:
		context = " ● Conectada   ◌ Conectando   ○ Desconectada"
	case localPane:
		context = " Enter Abrir   ← Voltar   g Ir   r Atualizar   F5 Enviar"
		if m.local.err != nil {
			status = m.local.err.Error()
			statusStyle = colorStyle(p.error).Bold(true)
		}
	case remotePane:
		context = " Enter Abrir   ← Voltar   g Ir   F5 Baixar   F2 Renomear   Del Excluir"
	}
	if m.overlay() {
		global = " Esc Voltar"
		context = ""
	}
	if m.settingsErr != nil {
		status = "SQLite: " + m.settingsErr.Error()
		statusStyle = colorStyle(p.error).Bold(true)
	}
	notice := strings.Split(ansi.Wrap(safeLine(status), m.width-2, ""), "\n")
	lines := make([]string, 4)
	for i := range min(2, len(notice)) {
		lines[i] = " " + statusStyle.Render(clip(notice[i], m.width-2))
	}
	lines[2] = colorStyle(p.muted).Render(clip(context, m.width))
	lines[3] = colorStyle(p.muted).Render(clip(global, m.width))
	return strings.Join(lines, "\n")
}
