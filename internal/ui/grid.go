package ui

import (
	"image/color"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

// grid is what Palco draws itself, one cell per character, with the places that
// answer to a click.
type grid struct {
	buf     uv.ScreenBuffer
	targets []target
}

type target struct {
	x, y, w, h int
	do         func()
}

func newGrid(w, h int) *grid {
	g := &grid{buf: uv.NewScreenBuffer(w, h)}
	g.buf.Method = ansi.GraphemeWidth
	g.fill(0, 0, w, h, colBase)
	return g
}

func (g *grid) fill(x, y, w, h int, bg color.Color) {
	blank := uv.Cell{Content: " ", Width: 1, Style: uv.Style{Fg: colText, Bg: bg}}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			g.buf.SetCell(i, j, &blank)
		}
	}
}

// text writes s from x, cut with an ellipsis at limit columns, and returns the
// column after it. It keeps the background already there unless st has one.
// Whatever it gets is cleaned: names come from outside.
func (g *grid) text(x, y int, s string, st uv.Style, limit int) int {
	// Variation selectors change the width of a symbol from terminal to terminal.
	s = strings.NewReplacer("\ufe0e", "", "\ufe0f", "").Replace(protocol.Clean(s))
	limit = min(limit, g.buf.Width()-x)
	if limit <= 0 {
		return x
	}
	for s = ansi.Truncate(s, limit, "…"); s != ""; {
		cluster, width := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		if cluster == "" {
			break
		}
		s = s[len(cluster):]
		old := g.buf.CellAt(x, y)
		if width == 0 || old == nil {
			continue
		}
		style := st
		if style.Fg == nil {
			style.Fg = colText
		}
		if style.Bg == nil {
			style.Bg = old.Style.Bg
		}
		g.buf.SetCell(x, y, &uv.Cell{Content: cluster, Width: width, Style: style})
		x += width
	}
	return x
}

// button is a label that answers to a click; it returns the column after it.
func (g *grid) button(x, y int, label string, st uv.Style, do func()) int {
	end := g.text(x, y, " "+label+" ", st, g.buf.Width())
	g.click(x, y, end-x, 1, do)
	return end
}

func (g *grid) box(x, y, w, h int, st uv.Style) {
	if w < 2 || h < 2 {
		return
	}
	edge := strings.Repeat("─", w-2)
	g.text(x, y, "╭"+edge+"╮", st, w)
	for j := y + 1; j < y+h-1; j++ {
		g.text(x, j, "│", st, 1)
		g.text(x+w-1, j, "│", st, 1)
	}
	g.text(x, y+h-1, "╰"+edge+"╯", st, w)
}

func (g *grid) click(x, y, w, h int, do func()) {
	g.targets = append(g.targets, target{x, y, w, h, do})
}

// cut erases the first w columns from line y down, and what answers there.
func (g *grid) cut(y, w int, bg color.Color) {
	g.fill(0, y, w, g.buf.Height()-y, bg)
	for i := range g.targets {
		g.targets[i].h = max(0, min(g.targets[i].h, y-g.targets[i].y))
	}
}

// hit is the action at a cell; what was added last is on top.
func (g *grid) hit(x, y int) func() {
	for i := len(g.targets) - 1; i >= 0; i-- {
		if t := g.targets[i]; x >= t.x && x < t.x+t.w && y >= t.y && y < t.y+t.h {
			return t.do
		}
	}
	return nil
}

// row is the first n columns of a line, as styled text.
func (g *grid) row(y, n int) string { return g.span(y, 0, n) }

// span is the columns from from up to to of a line, as styled text.
func (g *grid) span(y, from, to int) string {
	return g.buf.Line(y)[from:to].Render()
}
