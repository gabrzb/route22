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
		return terminalView(message, false)
	}
	l := m.layout()
	title := " " + m.actionStyle(false).Render(">_") + " " + lipgloss.NewStyle().Bold(true).Render("SSH Client")
	if t := m.current(); t != nil {
		title += "  /  " + safeLine(t.name)
	}
	header := align(title, colorStyle(p.muted).Render(p.name+" "), m.width)
	rule := colorStyle(p.muted).Faint(true).Render(strings.Repeat("─", m.width))
	content := lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(l.sidebar), " ", m.mainView(l))
	out := colorStyle(p.text)
	if p.background != nil {
		out = out.Background(p.background)
	}
	v := terminalView(out.Render(header+"\n"+rule+"\n"+content+"\n"+m.footer()), m.form != nil || !m.overlay())
	if m.shellFocused() && m.current().shell.screen != nil {
		if cursor, visible := m.current().shell.screen.Cursor(); visible {
			v.Cursor = tea.NewCursor(l.main.Min.X+2+cursor.X, l.main.Min.Y+2+cursor.Y)
		}
	}
	return v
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
	border, borderColor := lipgloss.RoundedBorder(), p.muted
	if focused {
		borderColor = p.accent
		if p.accent == nil {
			border = lipgloss.ThickBorder()
		}
	}
	box := lipgloss.NewStyle().Border(border).Width(rect.Dx()).Height(rect.Dy())
	if borderColor != nil {
		box = box.BorderForeground(borderColor)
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

func (m *Model) actionStyle(danger bool) lipgloss.Style {
	p := themes[m.theme]
	if danger {
		return colorStyle(p.error).Bold(true)
	}
	return colorStyle(p.accent).Bold(true)
}

func (m *Model) withCount(title string, count, width int) string {
	total := fmt.Sprint(count)
	if ansi.StringWidth(title)+len(total)+2 > width {
		return title
	}
	return align(title, colorStyle(themes[m.theme].muted).Render(total), width)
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

func (m *Model) activityIcon() string {
	if m.activity != nil {
		return m.activity.View()
	}
	return "◌"
}

func (m *Model) sessionIcon(t *tab) string {
	switch {
	case t.conn != nil:
		return "●"
	case t.busy:
		return m.activityIcon()
	default:
		return "○"
	}
}

func (m *Model) sidebarView(rect image.Rectangle) string {
	focused := m.focus == sessionPane && !m.overlay()
	p := themes[m.theme]
	muted := colorStyle(p.muted)
	width, rows := rect.Dx()-4, rect.Dy()-4
	lines := []string{m.withCount(m.heading("Conexões", focused), len(m.tabs), width), ""}
	if len(m.tabs) == 0 {
		lines = append(lines, muted.Render("Sem conexões"))
	} else {
		lines[1] = m.actionStyle(false).Render("+ Nova")
	}
	start := windowStart(m.active, rows)
	for i := start; i < min(len(m.tabs), start+rows); i++ {
		t := m.tabs[i]
		icon := m.sessionIcon(t)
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
		title := m.heading(safeLine(m.title), true)
		if m.preview.TotalLineCount() > m.preview.VisibleLineCount() {
			position := fmt.Sprintf("%.0f%%", 100*m.preview.ScrollPercent())
			title = align(title, colorStyle(themes[m.theme].muted).Render(position), m.dialogWidth())
		}
		lines := []string{title, ""}
		lines = append(lines, strings.Split(m.preview.View(), "\n")...)
		return m.box(l.main, lines, true)
	case m.showProfiles:
		return m.profilesView(l.main)
	}
	if t := m.current(); t != nil && t.showShell {
		return m.shellView(t, l.main)
	}
	if !m.browsing() {
		return m.sessionView(l.main)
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

func (m *Model) fileHeader(title, dir string, count, width int, focused, sizes bool) []string {
	muted := colorStyle(themes[m.theme].muted)
	columns := "  Nome"
	if sizes {
		columns = align(columns, "Tamanho", width)
	}
	return []string{
		m.withCount(m.heading(title, focused), count, width),
		muted.Render(pathLine(safeLine(dir), width)),
		muted.Render(columns),
	}
}

func fileSize(size uint64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size) / 1024
	for _, unit := range []string{"KiB", "MiB", "GiB", "TiB", "PiB"} {
		if value < 1024 {
			return strings.Replace(fmt.Sprintf("%.1f %s", value, unit), ".", ",", 1)
		}
		value /= 1024
	}
	return strings.Replace(fmt.Sprintf("%.1f EiB", value), ".", ",", 1)
}

func (m *Model) localView(rect image.Rectangle) string {
	l := m.local
	focused := m.focus == localPane
	width, rows := rect.Dx()-4, rect.Dy()-5
	lines := m.fileHeader("Local", l.dir, len(l.entries), width, focused, false)
	if len(l.entries) == 0 {
		switch {
		case l.busy:
			lines = append(lines, m.activityIcon()+" Carregando…")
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
	showSize := width >= 22
	lines := m.fileHeader("Remoto", t.dir, len(t.entries), width, focused, showSize)
	switch {
	case t.busy && t.dir == "":
		lines = append(lines, m.activityIcon()+" Carregando…")
	case t.dir == "":
		lines = append(lines, "Pasta indisponível")
	case len(t.entries) == 0:
		lines = append(lines, "Pasta vazia")
	}
	start := windowStart(t.cursor, rows)
	for i := start; i < min(len(t.entries), start+rows); i++ {
		entry := t.entries[i]
		label := entryLabel(entry.Name, entry.IsDir(), entry.IsFile())
		if entry.IsFile() && showSize {
			label = align(label, fileSize(entry.Size), width-2)
		}
		lines = append(lines, m.row(label, width, i == t.cursor, focused))
	}
	return m.box(rect, lines, focused)
}

func (m *Model) footer() string {
	p := themes[m.theme]
	statusStyle := colorStyle(p.muted)
	status := ""
	t := m.current()
	if t != nil {
		status = t.notice
		if t.busy && status != "" {
			status = m.activityIcon() + " " + status
		}
		if t.failed {
			statusStyle = colorStyle(p.error).Bold(true)
		}
	}
	if m.browsing() && m.focus == localPane {
		if m.local.busy {
			status = m.activityIcon() + " Lendo arquivos locais"
		} else if m.local.err != nil {
			status = m.local.err.Error()
			statusStyle = colorStyle(p.error).Bold(true)
		}
	}
	if m.settingsErr != nil {
		status = "SQLite: " + m.settingsErr.Error()
		statusStyle = colorStyle(p.error).Bold(true)
	}
	notice := strings.Split(ansi.Wrap(safeLine(status), m.width-2, ""), "\n")
	lines := make([]string, 3)
	for i := range min(2, len(notice)) {
		lines[i] = " " + statusStyle.Render(clip(notice[i], m.width-2))
	}
	if !m.overlay() {
		lines[2] = " " + m.actionStyle(false).Render("?") + colorStyle(p.muted).Render(" Ajuda")
	}
	return strings.Join(lines, "\n")
}
