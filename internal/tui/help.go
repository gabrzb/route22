package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"ssh-client/internal/tui/theme"
)

var shortcutGroups = []struct {
	title    string
	bindings []key.Binding
}{
	{"Sessões SSH", []key.Binding{
		shortcut("Tab / Shift+Tab", "Próxima sessão / sessão anterior"),
		shortcut("[ / ]", "Sessão anterior / próxima sessão"),
		shortcut("← / → / F6", "Mover foco entre conexões e ações"),
		shortcut("↑ ↓ / Enter", "Selecionar / executar ação"),
		shortcut("n / p", "Nova conexão / servidores salvos"),
		shortcut("s / f", "Abrir terminal SSH / abrir SFTP"),
		shortcut("l", "Abrir ou encerrar túnel TCP"),
		shortcut("Ctrl+]", "Voltar à sessão com o shell aberto"),
		shortcut("e / x", "Editar configuração / desconectar"),
		shortcut("Enter / Delete", "Abrir sessão / excluir na barra lateral"),
	}},
	{"SFTP", []key.Binding{
		shortcut("F6", "Alternar o foco"),
		shortcut("1 / 2 / 3", "Conexões / Local / Remoto"),
		shortcut("↑ ↓ / Enter", "Selecionar / abrir"),
		shortcut("← / g / r", "Pasta pai / ir para pasta / atualizar"),
		shortcut("F5 / u / d", "Transferir / enviar / baixar"),
		shortcut("m / F2 / Delete", "Criar pasta / renomear / excluir"),
		shortcut("Esc", "Voltar à sessão SSH"),
	}},
	{"Formulários e listas", []key.Binding{
		shortcut("↑ ↓", "Mudar de campo; ↓ no último vai aos botões"),
		shortcut("Tab / Shift+Tab", "Mover foco entre campos e botões"),
		shortcut("← →", "Alternar entre botões quando em foco"),
		shortcut("Enter / Esc", "Confirmar / cancelar formulário"),
		shortcut("Enter / Delete", "Conectar / esquecer servidor salvo"),
		shortcut("Digite / Esc", "Buscar servidor salvo / limpar a busca"),
		shortcut("↑ ↓ / Esc", "Rolar a prévia ou a ajuda / fechar"),
		shortcut("Espaço", "Marcar ou desmarcar Salvar senha"),
		shortcut("F1", "Abrir ajuda durante a edição"),
		shortcut("t / q", "Trocar tema / sair"),
	}},
}

var shortcutKeys = strings.NewReplacer(" / ", " ", "←", "left", "→", "right", "↑", "up", "↓", "down")

func shortcut(label, description string) key.Binding {
	keys := strings.Fields(shortcutKeys.Replace(strings.ToLower(label)))
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(label, description))
}

func helpText(p theme.Palette, width int) string {
	h := help.New()
	keyStyle := theme.Style(p.Accent).Bold(true)
	descStyle := theme.Style(p.Muted)
	h.Styles = help.Styles{FullKey: keyStyle, FullDesc: descStyle, ShortKey: keyStyle, ShortDesc: descStyle}

	var sections []string
	for _, group := range shortcutGroups {
		content := h.FullHelpView([][]key.Binding{group.bindings})
		if ansi.StringWidth(strings.SplitN(content, "\n", 2)[0]) > width {
			rows := make([]string, 0, len(group.bindings))
			for _, binding := range group.bindings {
				rows = append(rows, ansi.Wrap(h.ShortHelpView([]key.Binding{binding}), width, ""))
			}
			content = strings.Join(rows, "\n")
		}
		sections = append(sections, keyStyle.Render(group.title)+"\n"+content)
	}
	return strings.Join(sections, "\n\n") + "\n\n" +
		descStyle.Render("● Conectada   ⠋ Conectando   ○ Desconectada   ⇢ Túnel ativo")
}

func (m *Model) openHelp() {
	v := viewport.New()
	v.SoftWrap = true
	m.help = &v
	m.resizeHelp()
}

func (m *Model) resizeHelp() {
	m.resizeViewport(m.help)
	m.help.SetContent(helpText(m.colors(), m.dialogWidth()))
}
