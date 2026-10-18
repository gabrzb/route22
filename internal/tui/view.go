package tui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type palette struct {
	accent, muted, error color.Color
}

var themes = []struct {
	name, onDark, onLight string
}{
	{name: "Sem tema"},
	{"Oceano", "#70DFDC", "#09615D"},
	{"Âmbar", "#FFD184", "#805000"},
	{"Claro", "#8BCCFF", "#074775"},
}

func (m *Model) colors() palette {
	theme := themes[m.theme]
	if theme.onDark == "" {
		// Without a theme the terminal palette decides; only errors and Cancel use ANSI red.
		return palette{error: lipgloss.Red}
	}
	if m.lightTerminal {
		return palette{lipgloss.Color(theme.onLight), lipgloss.Color("#525D66"), lipgloss.Color("#991F30")}
	}
	return palette{lipgloss.Color(theme.onDark), lipgloss.Color("#ABBFC7"), lipgloss.Color("#FFA6A6")}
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
	if m.launchFrame != 0 {
		return m.launchView()
	}
	p := m.colors()
	if !m.fitsTerminal() {
		message := clip(fmt.Sprintf("Amplie o terminal para %d × %d.", minWidth, minHeight), m.width)
		return terminalView(message, false)
	}
	l := m.layout()
	title := " " + m.actionStyle(false).Render(">_") + " " + lipgloss.NewStyle().Bold(true).Render(AppName)
	if t := m.current(); t != nil {
		title += "  /  " + safeLine(t.name)
	}
	header := clip(title, m.width)
	rule := colorStyle(p.muted).Faint(true).Render(strings.Repeat("─", m.width))
	content := lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(l.sidebar), " ", m.mainView(l))
	shortcuts, _, _ := m.footerShortcuts()
	screen := header + "\n" + rule + "\n" + content + "\n" + shortcuts
	toast := m.noticeLayer(l)
	modal := m.form != nil && m.help == nil
	if toast != nil || modal {
		canvas := lipgloss.NewCanvas(m.width, m.height).Compose(lipgloss.NewLayer(screen))
		if toast != nil {
			canvas.Compose(lipgloss.NewCompositor(toast))
		}
		if modal {
			canvas.Compose(m.modal(l))
		}
		screen = canvas.Render()
	}
	v := terminalView(screen, true)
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
	p := m.colors()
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
	p := m.colors()
	if focused {
		return colorStyle(p.accent).Bold(true).Render("▸ " + title)
	}
	return lipgloss.NewStyle().Bold(true).Render(title)
}

func (m *Model) actionStyle(danger bool) lipgloss.Style {
	p := m.colors()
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
	return align(title, colorStyle(m.colors().muted).Render(total), width)
}

func (m *Model) row(label string, width int, selected, focused bool) string {
	if !selected {
		return clip("  "+label, width)
	}
	label = clip("› "+label, width)
	if focused {
		return colorStyle(m.colors().accent).Render(label)
	}
	return label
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
	p := m.colors()
	muted := colorStyle(p.muted)
	width, rows := rect.Dx()-4, sessionRows(rect)
	lines := []string{m.heading("Conexões", focused), ""}
	if len(m.tabs) == 0 {
		lines = append(lines, muted.Render("  Nenhuma"))
	}
	start, end := sessionWindow(m.active, len(m.tabs), rows)
	for i := start; i < end; i++ {
		t := m.tabs[i]
		icon := m.sessionIcon(t)
		if t.tunnel != nil {
			icon += " ⇢"
		}
		label := icon + " " + safeLine(t.name)
		lines = append(lines, m.row(label, width, i == m.active, focused))
	}
	if len(m.tabs) > 0 {
		lines = append(lines, "  "+m.actionStyle(false).Render(newSessionLabel))
	}
	return m.box(rect, lines, focused)
}

func (m *Model) overlay() bool {
	return m.form != nil || m.preview != nil || m.showProfiles || m.help != nil
}

func (m *Model) mainView(l layout) string {
	switch {
	case m.help != nil:
		return m.viewportView(l.main, "Atalhos", m.help)
	case m.preview != nil:
		return m.viewportView(l.main, safeLine(m.title), m.preview)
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

func (m *Model) viewportView(rect image.Rectangle, title string, v *viewport.Model) string {
	title = m.heading(title, true)
	if v.TotalLineCount() > v.VisibleLineCount() {
		position := fmt.Sprintf("%.0f%%", 100*v.ScrollPercent())
		title = align(title, colorStyle(m.colors().muted).Render(position), m.dialogWidth())
	}
	lines := append([]string{title, ""}, strings.Split(v.View(), "\n")...)
	return m.box(rect, lines, true)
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

func fileColumns(name string, l fileLabels, date, permissions bool, width int) string {
	right := fmt.Sprintf("%7s", l.size)
	if date {
		right += fmt.Sprintf(" %12s", l.modified)
	}
	if permissions {
		right += fmt.Sprintf(" %4s", l.permissions)
	}
	return align(name, right, width)
}

func (m *Model) fileHeader(title, dir string, count, width int, focused bool, selected fileMetadata) []string {
	muted := colorStyle(m.colors().muted)
	columns := "  Nome"
	if width >= fileColumnsMinWidth {
		date, permissions := metadataColumns(width)
		columns = fileColumns(columns, fileLabels{"Tamanho", "Modificado", "Perm"}, date, permissions, width)
	} else if count > 0 {
		columns = selected.detailLine(width)
	}
	return []string{
		m.withCount(m.heading(title, focused), count, width),
		muted.Render(pathLine(safeLine(dir), width)),
		muted.Render(columns),
	}
}

func (m *Model) fileRow(label string, metadata fileMetadata, width int, selected, focused bool) string {
	if width >= fileColumnsMinWidth {
		date, permissions := metadataColumns(width)
		label = fileColumns(label, metadata.labels(time.Now()), date, permissions, width-2)
	}
	return m.row(label, width, selected, focused)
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
	width, rows := rect.Dx()-4, listRows(rect, fileListTop)
	lines := m.fileHeader("Local", l.dir, len(l.entries), width, focused, l.metadata[l.cursor])
	if len(l.entries) == 0 {
		switch {
		case l.busy:
			lines = append(lines, "  "+m.activityIcon()+" Carregando…")
		case l.dir != "":
			lines = append(lines, colorStyle(m.colors().muted).Render("  Pasta vazia"))
		case l.notice.failed:
			lines = append(lines, colorStyle(m.colors().muted).Render("  Pasta indisponível"))
		}
	}
	start := windowStart(l.cursor, rows)
	for i := start; i < min(len(l.entries), start+rows); i++ {
		entry := l.entries[i]
		label := entryLabel(entry.Name(), entry.IsDir(), entry.Type().IsRegular())
		lines = append(lines, m.fileRow(label, l.metadata[i], width, i == l.cursor, focused))
	}
	return m.box(rect, lines, focused)
}

func (m *Model) remoteView(rect image.Rectangle) string {
	t := m.current()
	focused := m.focus == remotePane
	width, rows := rect.Dx()-4, listRows(rect, fileListTop)
	selected := fileMetadata{}
	if len(t.entries) > 0 {
		selected = remoteMetadata(t.entries[t.cursor])
	}
	lines := m.fileHeader("Remoto", t.dir, len(t.entries), width, focused, selected)
	switch {
	case t.busy && t.dir == "":
		lines = append(lines, "  "+m.activityIcon()+" Carregando…")
	case t.dir == "":
		lines = append(lines, colorStyle(m.colors().muted).Render("  Pasta indisponível"))
	case len(t.entries) == 0:
		lines = append(lines, colorStyle(m.colors().muted).Render("  Pasta vazia"))
	}
	start := windowStart(t.cursor, rows)
	for i := start; i < min(len(t.entries), start+rows); i++ {
		entry := t.entries[i]
		label := entryLabel(entry.Name, entry.IsDir(), entry.IsFile())
		lines = append(lines, m.fileRow(label, remoteMetadata(entry), width, i == t.cursor, focused))
	}
	return m.box(rect, lines, focused)
}

func safeLine(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 32, r >= 127 && r <= 159:
			return '�'
		case r == 0x061c, r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return '�'
		default:
			return r
		}
	}, s)
}

func safePreview(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = safeLine(strings.ReplaceAll(line, "\t", "    "))
	}
	return strings.Join(lines, "\n")
}
