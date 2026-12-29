package ui

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/config"
)

func (m *model) closeHelp() {
	m.help, m.closed = false, true
}

// combo is how the shortcut of an action is typed.
func (m *model) combo(action string) string { return m.set.Prefix + " " + m.set.Keys[action] }

func (m *model) shortcuts() [][2]string {
	var list [][2]string
	row := func(id string) {
		for _, a := range config.Actions {
			if a.ID == id {
				list = append(list, [2]string{m.combo(id), a.Label})
			}
		}
	}
	for _, id := range []string{"geral", "nova", "resgatar", "historico", "config", "anterior", "proxima"} {
		row(id)
	}
	list = append(list, [2]string{m.set.Prefix + " 1-9", "ir para a sessão"})
	for _, id := range []string{"dividir", "painel", "aumentar", "diminuir", "desfazer", "fechar", "sair", "ajuda"} {
		row(id)
	}
	return append(list,
		[2]string{m.set.Prefix + " " + m.set.Prefix, "enviar " + m.set.Prefix + " à CLI"},
		[2]string{m.set.Keys["busca"], "buscar no histórico, sem prefixo"})
}

func (m *model) drawHelp(g *grid) {
	list := m.shortcuts()
	keys := 14
	for _, s := range list {
		keys = max(keys, ansi.StringWidth(s[0]))
	}
	width := keys + 39
	x, y := g.overlay(width, len(list)+4, 6, "Atalhos", bold(colBlue))
	for i, s := range list {
		g.text(x+3, y+2+i, s[0], bold(colCyan), keys)
		g.text(x+4+keys, y+2+i, s[1], fg(colText), width-keys-5)
	}
	g.click(x, y, width, len(list)+4, m.closeHelp)
}
