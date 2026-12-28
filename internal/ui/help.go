package ui

func (m *model) closeHelp() {
	m.help, m.closed = false, true
}

var shortcuts = [][2]string{
	{"ctrl+] g", "aba Geral"},
	{"ctrl+] n", "nova sessão"},
	{"ctrl+] r", "segundo plano"},
	{"ctrl+] k", "sessão anterior"},
	{"ctrl+] j", "próxima sessão"},
	{"ctrl+] 1-9", "ir para a sessão"},
	{"ctrl+] x", "fechar a sessão"},
	{"ctrl+] q", "sair sem encerrar nada"},
	{"ctrl+] ?", "mostrar os atalhos"},
	{"ctrl+] ctrl+]", "enviar ctrl+] à CLI"},
}

func (m *model) drawHelp(g *grid) {
	const width = 46
	x, y := g.overlay(width, len(shortcuts)+4, 6, "Atalhos", bold(colBlue))
	for i, s := range shortcuts {
		g.text(x+3, y+2+i, s[0], bold(colCyan), 14)
		g.text(x+18, y+2+i, s[1], fg(colText), width-19)
	}
	g.click(x, y, width, len(shortcuts)+4, m.closeHelp)
}
