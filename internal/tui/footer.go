package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	moveSelection = shortcut("↑ ↓", "Selecionar")
	parentFolder  = shortcut("←", "Pasta pai")
	nextPane      = shortcut("F6", "Mudar painel")
	scrollContent = shortcut("↑ ↓", "Rolar")
	back          = shortcut("Esc", "Voltar")
)

func (m *Model) footerBindings() ([]key.Binding, string) {
	switch {
	case m.help != nil:
		return []key.Binding{scrollContent, back}, ""
	case m.form != nil && m.form.isConfirmation():
		return []key.Binding{shortcut("← →", "Escolher"), shortcut("Enter", "OK"), shortcut("Esc", "Cancelar")}, "F1"
	case m.form != nil && m.form.focus < len(m.form.fields) && m.form.fields[m.form.focus].checkbox:
		return []key.Binding{shortcut("Espaço", "Marcar"), shortcut("Tab", "Mover foco"), shortcut("Enter", "OK"), shortcut("Esc", "Cancelar")}, "F1"
	case m.form != nil:
		return []key.Binding{shortcut("Tab", "Mover foco"), shortcut("Enter", "OK"), shortcut("Esc", "Cancelar")}, "F1"
	case m.preview != nil:
		return []key.Binding{scrollContent, back}, "?"
	case m.showProfiles:
		return []key.Binding{moveSelection, shortcut("Enter", "Conectar"), shortcut("Esc", "Limpar/Voltar"), shortcut("Delete", "Esquecer")}, "?"
	case m.shellFocused():
		return []key.Binding{shortcut("Ctrl+]", "Voltar à sessão")}, ""
	}

	switch {
	case m.focus == sessionActionsFocus:
		return []key.Binding{moveSelection, shortcut("Enter", "Executar"), shortcut("←", "Conexões")}, "?"
	case m.browsing() && m.focus == localPane:
		return []key.Binding{moveSelection, shortcut("Enter", "Abrir"), shortcut("F5", "Enviar"), parentFolder,
			nextPane, shortcut("r", "Atualizar")}, "?"
	case m.browsing() && m.focus == remotePane:
		return []key.Binding{moveSelection, shortcut("Enter", "Abrir"), shortcut("F5", "Baixar"), parentFolder,
			nextPane, shortcut("F2", "Renomear"), shortcut("Delete", "Excluir")}, "?"
	}

	bindings := []key.Binding{shortcut("n", "Nova"), shortcut("p", "Salvos")}
	if t := m.current(); t != nil {
		bindings = []key.Binding{moveSelection}
		switch {
		case m.browsing():
			bindings = append(bindings, nextPane)
		case t.showShell:
			bindings = append(bindings, shortcut("s", "Terminal SSH"))
		default:
			bindings = append(bindings, shortcut("→", "Ações"))
		}
		bindings = append(bindings, shortcut("Tab", "Próxima"))
		if !t.busy {
			bindings = append(bindings, shortcut("Enter", "Abrir"))
		}
		bindings = append(bindings, shortcut("n", "Nova"), shortcut("p", "Salvos"), shortcut("Delete", "Excluir"))
	}
	return bindings, "?"
}

func (m *Model) footerShortcuts() (text string, helpStart, helpEnd int) {
	bindings, helpKey := m.footerBindings()
	p := m.colors()
	h := help.New()
	h.ShortSeparator = " · "
	h.Styles = help.Styles{
		ShortKey: colorStyle(p.accent).Bold(true), ShortDesc: colorStyle(p.muted), ShortSeparator: colorStyle(p.muted),
	}
	button := ""
	if helpKey != "" {
		button = h.ShortHelpView([]key.Binding{shortcut(helpKey, "Ajuda")})
	} else if m.shellFocused() {
		// The remote shell owns '?' and function keys while it has focus.
		button = colorStyle(p.accent).Bold(true).Render("Ajuda")
	}
	width := m.width
	if button != "" {
		width -= ansi.StringWidth(h.ShortSeparator + button)
	}
	h.SetWidth(max(1, width))
	text = h.ShortHelpView(bindings)
	if text != "" && button != "" {
		text += h.Styles.ShortSeparator.Render(h.ShortSeparator)
	}
	start := ansi.StringWidth(text)
	text += button
	left := max(0, (m.width-ansi.StringWidth(text))/2)
	if button != "" {
		helpStart, helpEnd = left+start, left+ansi.StringWidth(text)
	}
	return strings.Repeat(" ", left) + text, helpStart, helpEnd
}

func (m *Model) footerHelpClicked(mouse tea.Mouse) bool {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft || mouse.Y != m.height-1 {
		return false
	}
	_, start, end := m.footerShortcuts()
	return mouse.X >= start && mouse.X < end
}

// noticeLayer shows the current notice as a toast over the bottom right of the
// workspace, so no rows stay reserved for it while nothing is reported.
func (m *Model) noticeLayer(l layout) *lipgloss.Layer {
	n := m.footerNotice(time.Now())
	if n.text == "" {
		return nil
	}
	const maxLines = 2
	textWidth := max(1, l.main.Dx()-6) // inside the panel border, with the toast border and padding
	lines := strings.Split(ansi.Wrap(safeLine(n.text), textWidth, ""), "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		lines[maxLines-1] = clip(lines[maxLines-1]+" …", textWidth)
	}
	p := m.colors()
	c := p.accent
	if n.failed {
		c = p.error
	}
	box := colorStyle(c).Border(lipgloss.RoundedBorder()).Padding(0, 1)
	if c != nil {
		box = box.BorderForeground(c)
	}
	toast := box.Render(strings.Join(lines, "\n"))
	// Sit just inside the bottom right corner of the main panel.
	return lipgloss.NewLayer(toast).X(l.main.Max.X - 1 - lipgloss.Width(toast)).Y(l.main.Max.Y - 1 - lipgloss.Height(toast)).Z(1)
}
