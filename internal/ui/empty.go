package ui

import (
	"fmt"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawEmpty is the area with no session: how to open one or bring one back.
func (m *model) drawEmpty(g *grid, x, w int) {
	width := min(52, w)
	cx := x + max(0, w/2-26)
	if width < 4 {
		return
	}
	g.box(cx, 10, width, 11, fg(colDim))
	g.text(cx+2, 10, " nenhuma sessão ", bold(colDim), width-4)
	g.text(cx+4, 13, "Nada aberto por aqui ainda.", fg(colText), width-5)
	g.text(cx+4, 15, m.combo("nova")+"  abre uma sessão nova", fg(colDim), width-5)
	back := m.combo("resgatar") + "  vê o segundo plano"
	if n := len(m.hidden); n > 0 {
		back = fmt.Sprintf("%s  retoma uma das %d em 2º plano", m.combo("resgatar"), n)
	}
	g.text(cx+4, 16, back, fg(colDim), width-5)
	if width < 34 {
		return
	}
	g.button(cx+4, 18, "Nova sessão", uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}, m.openNew)
	g.button(cx+22, 18, "Resgatar", uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}, m.openBack)
}
