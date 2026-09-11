package tui

import (
	"image"
	"strings"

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
	hint := "Enter Confirmar · Esc Cancelar"
	if len(f.fields) > 0 {
		hint = "Tab Próximo · Enter Confirmar · Esc Cancelar"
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
	lines = append(lines, muted.Render(hint))
	return m.box(rect, lines, true)
}

func (m *Model) profilesView(rect image.Rectangle) string {
	lines := []string{m.heading("Servidores salvos", true), "Enter Conectar · Del Esquecer"}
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

const helpText = `Tab / Shift+Tab   Alternar foco
1 / 2 / 3        Conexões / Local / Remoto
[ / ]            Sessão anterior / próxima
n / p            Nova conexão / Salvos
s / x            Terminal SSH / Desconectar
↑ ↓ / Enter      Selecionar / Abrir / Reconectar
← / g / r        Pasta pai / Ir / Atualizar
F5 / u / d       Transferir / Enviar / Baixar
m / F2 / Del     Criar / Renomear / Excluir
t / q            Trocar tema / Sair`
