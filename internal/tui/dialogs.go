package tui

import (
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *Model) dialog(rect image.Rectangle) string {
	f := m.form
	p := themes[m.theme]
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
	if len(f.fields) > 0 {
		visible := max(1, (height-len(lines)-2)/2)
		start := windowStart(f.focus, visible)
		for i := start; i < min(len(f.fields), start+visible); i++ {
			field := f.fields[i]
			style := muted
			if i == f.focus {
				style = colorStyle(p.accent).Bold(true)
			}
			lines = append(lines, style.Render(field.label), field.input.View())
		}
	}
	if f.err != nil {
		lines = append(lines, colorStyle(p.error).Bold(true).Render(safeLine(f.err.Error())))
	}
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	lines = append(lines, m.heading(f.confirmButton(), false)+"  "+cancelButton)
	return m.box(rect, lines, true)
}

const cancelButton = "[Cancelar]"

func (f *form) confirmButton() string {
	switch f.action {
	case connectAction:
		return "[Conectar]"
	case editSessionAction:
		return "[Salvar]"
	case deleteSessionAction, deleteFileAction, deleteDirAction, forgetAction:
		return "[Excluir]"
	default:
		return "[Confirmar]"
	}
}

func (m *Model) dialogClick(mouse tea.Mouse) tea.Cmd {
	if !m.fitsTerminal() || mouse.Button != tea.MouseLeft {
		return nil
	}
	rect := m.layout().main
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

const helpText = `Sessões SSH
Tab / Shift+Tab    Próxima sessão / Sessão anterior
[ / ]              Sessão anterior / Próxima sessão
← / → / F6         Mover foco entre a barra lateral e as ações
↑ ↓ / Enter        Mover seleção / Executar ação
n / p              Nova conexão / Servidores salvos
s / f              Abrir terminal SSH / Abrir SFTP
Ctrl+]             Sair do painel SSH mantendo o shell aberto
e / x              Editar configuração / Desconectar
Enter / Delete     Reconectar / Excluir na barra lateral
● Conectada · ◌ Conectando · ○ Desconectada

SFTP
F6                 Alternar o foco
1 / 2 / 3          Conexões / Local / Remoto
↑ ↓ / Enter        Selecionar / Abrir
← / g / r          Pasta pai / Ir para pasta / Atualizar
F5 / u / d         Transferir / Enviar / Baixar
m / F2 / Delete    Criar pasta / Renomear / Excluir
Esc                Voltar à sessão SSH

Formulários e listas
Tab / Enter / Esc  Próximo campo / Confirmar / Cancelar
Enter / Delete     Conectar / Esquecer servidor salvo
↑ ↓ / Esc          Rolar a prévia ou a ajuda / Fechar
t / q              Trocar tema / Sair`
