package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/explain"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// The approval screen, as docs/prototipo/telas.js lays out "aprovar".

const (
	noteR21 = "A explicação ajuda a entender e não garante segurança. Vale a pergunta que a CLI mostra."
	// partColumn and noteColumn are those of the table of the parts.
	partColumn = 22
	noteColumn = 45
)

// body is the scrolling part of the screen, one closure for each line.
type body struct {
	g     *grid
	x, w  int
	lines []func(y int)
	head  int // how many of the first lines are alerts
}

func (b *body) add(draw func(y int)) { b.lines = append(b.lines, draw) }
func (b *body) blank()               { b.add(nil) }

// text writes s from column at, wrapped by words, on a background when bg is
// not nil.
func (b *body) text(at int, s string, st uv.Style, bg color.Color) {
	for _, row := range strings.Split(ansi.Wrap(protocol.Clean(s), max(1, b.w-at-1), ""), "\n") {
		b.row(at, row, st, bg)
	}
}

// code writes s whole, cut where the width ends: nothing of it is left out.
func (b *body) code(at int, s string, st uv.Style, bg color.Color) {
	for _, row := range hard(s, b.w-at-2) {
		b.row(at, row, st, bg)
	}
}

func (b *body) row(at int, s string, st uv.Style, bg color.Color) {
	b.add(func(y int) {
		if bg != nil {
			b.g.fill(b.x+1, y, b.w-2, 1, bg)
		}
		b.g.text(b.x+at, y, s, st, b.w-at-1)
	})
}

// hard cuts s into rows of at most width cells.
func hard(s string, width int) []string {
	return strings.Split(ansi.Hardwrap(protocol.Clean(s), max(2, width), true), "\n")
}

// box frames what inner adds, with a title.
func (b *body) box(title string, st uv.Style, bg color.Color, inner func()) {
	edge := func(left, right, title string) {
		b.add(func(y int) {
			if bg != nil {
				b.g.fill(b.x+1, y, b.w-2, 1, bg)
			}
			b.g.text(b.x+1, y, left+strings.Repeat("─", max(0, b.w-4))+right, st, b.w-2)
			if title != "" {
				b.g.text(b.x+3, y, " "+title+" ", uv.Style{Fg: st.Fg, Attrs: uv.AttrBold}, b.w-6)
			}
		})
	}
	edge("╭", "╮", title)
	from := len(b.lines)
	inner()
	for i := from; i < len(b.lines); i++ {
		draw := b.lines[i]
		b.lines[i] = func(y int) {
			if bg != nil {
				b.g.fill(b.x+1, y, b.w-2, 1, bg)
			}
			if draw != nil {
				draw(y)
			}
			b.g.text(b.x+1, y, "│", st, 1)
			b.g.text(b.x+b.w-2, y, "│", st, 1)
		}
	}
	edge("╰", "╯", "")
}

// summaryRows is how much of the phrase about a request is shown, so that it
// never takes the place of what runs.
const summaryRows = 4

func (b *body) request(s *shownRequest) {
	title, summary := "O que vai ser feito", s.Summary
	switch {
	case summary == "":
		summary = "..."
	case s.Said:
		title += ", segundo o agente"
	default:
		title += ", segundo a CLI"
	}
	frame, st := fg(colDim), fg(colText)
	if len(s.dangers) > 0 {
		frame, st = fg(colRed), bold(colText)
	}
	rows := strings.Split(ansi.Wrap(protocol.Clean(summary), max(1, b.w-7), ""), "\n")
	if len(rows) > summaryRows {
		rows = rows[:summaryRows]
		rows[summaryRows-1] = ansi.Truncate(rows[summaryRows-1], max(1, b.w-8), "") + "…"
	}
	b.box(title, frame, nil, func() {
		for _, row := range rows {
			b.row(3, row, st, nil)
		}
	})
	b.blank()
	switch s.Kind {
	case protocol.RequestCommand:
		b.command(s)
	case protocol.RequestEdit:
		for _, f := range s.Files {
			b.file(f)
		}
		if len(s.Files) == 0 {
			b.text(2, "arquivos: "+noData, fg(colDim), nil)
		}
	default:
		b.text(2, s.Tool+": "+noData, fg(colText), nil)
	}
}

// alerts is everything the owner must see before answering, of all the requests,
// the dangers first. Each text comes once, with the requests it is of.
func (b *body) alerts(a *approval) {
	var texts []string
	of := map[string][]string{}
	add := func(i int, text string) {
		if of[text] == nil {
			texts = append(texts, text)
		}
		of[text] = append(of[text], fmt.Sprint(i+1))
	}
	for i, s := range a.reqs {
		if s.Long {
			add(i, "comando longo demais para conferir: veja na sessão")
		}
		for _, d := range s.dangers {
			add(i, "PERIGO: "+d)
		}
	}
	dangers := len(texts)
	for i, s := range a.reqs {
		if s.Altered {
			what := "o pedido"
			if s.Kind == protocol.RequestCommand {
				what = "o comando"
			}
			add(i, what+" tem caracteres escondidos, marcados no texto")
		}
		if s.Lookalike {
			add(i, "tem letras parecidas de outro alfabeto")
		}
		if s.Cut && !s.Long {
			add(i, "cortado: veja na sessão")
		}
		for _, n := range s.Notes {
			add(i, n)
		}
	}
	if a.more > 0 {
		what := "pedidos não mostrados"
		if a.more == 1 {
			what = "pedido não mostrado"
		}
		b.text(2, fmt.Sprintf("▲ mais %d %s: veja na sessão", a.more, what), bold(colAmber), nil)
	}
	for n, text := range texts {
		which := ""
		if len(a.reqs) > 1 {
			which = " (pedido " + strings.Join(of[text], ", ") + ")"
		}
		if n < dangers {
			b.text(3, "▲ "+text+which, uv.Style{Fg: colBase, Attrs: uv.AttrBold}, colRed)
		} else {
			b.text(2, "▲ "+text+which, bold(colAmber), nil)
		}
	}
}

func (b *body) command(s *shownRequest) {
	if s.Dir != "" {
		b.code(2, "na pasta "+s.Dir, fg(colDim), nil)
	}
	frame, back := fg(colBlue), colCode
	if len(s.dangers) > 0 {
		frame, back = bold(colRed), colDanger
	}
	if !s.separated {
		if !s.Cut {
			b.text(2, "não separei o comando", bold(colAmber), nil)
		}
		b.box("comando", frame, back, func() {
			for _, line := range strings.Split(s.Command, "\n") {
				b.code(3, strings.ReplaceAll(line, "\t", "⇥"), fg(colText), nil)
			}
		})
		return
	}
	parts := slices.DeleteFunc(slices.Clone(s.parts), func(p explain.Part) bool { return p.Kind == "espaço" })
	b.box("comando", frame, back, func() { b.parts(parts) })
	b.blank()
	for i, p := range parts {
		b.explanation(i+1, p)
	}
}

// visible marks the line breaks and tabs inside a part, which run too.
func visible(s string) string { return strings.NewReplacer("\n", "↵", "\t", "⇥").Replace(s) }

// parts lays the pieces of the command side by side, each with its number under
// it. One wider than the box goes on in the next rows.
func (b *body) parts(parts []explain.Part) {
	type piece struct {
		at, number int
		text       string
		st         uv.Style
	}
	width, at := max(2, b.w-8), 0
	var row []piece
	flush := func() {
		pieces := row
		b.add(func(y int) {
			for _, p := range pieces {
				b.g.text(b.x+4+p.at, y, p.text, p.st, width)
			}
		})
		b.add(func(y int) {
			for _, p := range pieces {
				if p.number > 0 {
					b.g.text(b.x+4+p.at, y, fmt.Sprintf("╰%d", p.number), fg(p.st.Fg), width)
				}
			}
		})
		b.blank()
		row, at = nil, 0
	}
	b.blank()
	for i, p := range parts {
		number := i + 1
		for _, chunk := range hard(visible(p.Text), width) {
			w := max(2, ansi.StringWidth(chunk))
			if at+w > width && at > 0 {
				flush()
			}
			st := bold(partColor(p.Kind))
			if p.Danger {
				st = uv.Style{Fg: colRed, Attrs: uv.AttrBold, Underline: uv.UnderlineSingle}
			}
			row = append(row, piece{at, number, chunk, st})
			at, number = at+w+4, 0
		}
	}
	if len(row) > 0 {
		flush()
	}
}

// explanation is the lines of one part in the table: the part whole, over as
// many as it takes, and what it does beside it, or under it in a narrow window.
func (b *body) explanation(n int, p explain.Part) {
	col, kind := partColor(p.Kind), p.Kind
	if p.Danger {
		col, kind = colRed, "PERIGO"
	}
	narrow := b.w < noteColumn+20
	width, noteAt := noteColumn-partColumn-1, noteColumn
	if narrow {
		width, noteAt = b.w-partColumn-1, 5
	}
	text := hard(visible(p.Text), width)
	note := strings.Split(ansi.Wrap(protocol.Clean(p.Note), max(10, b.w-noteAt-1), ""), "\n")
	rows := len(text)
	if !narrow {
		rows = max(rows, len(note))
	}
	for i := range rows {
		b.add(func(y int) {
			if i == 0 {
				b.g.text(b.x+2, y, fmt.Sprint(n), bold(col), 3)
				b.g.text(b.x+5, y, kind, fg(col), partColumn-6)
			}
			if i < len(text) {
				b.g.text(b.x+partColumn, y, text[i], bold(col), width)
			}
			if !narrow && i < len(note) {
				b.g.text(b.x+noteColumn, y, note[i], fg(colText), b.w-noteColumn-1)
			}
		})
	}
	if narrow && p.Note != "" {
		for _, line := range note {
			b.row(noteAt, line, fg(colText), nil)
		}
	}
}

func partColor(kind string) color.Color {
	switch kind {
	case "programa", "subcomando":
		return colBlue
	case "opção", "atribuição":
		return colPurple
	case "caminho":
		return colCyan
	case "argumento", "redirecionamento":
		return colAmber
	case "operador":
		return colDim
	}
	return colText
}

// heading says who asks and what for.
func (a *approval) heading() string {
	switch {
	case a.gone:
		return "pedido já respondido"
	case len(a.reqs) > 1 || a.more > 0:
		if n := len(a.reqs) + a.more; n > 1 {
			return fmt.Sprintf("tem %d pedidos", n)
		}
		return "tem 1 pedido"
	case len(a.reqs) == 0:
		return "pede aprovação"
	}
	switch r := a.reqs[0]; r.Kind {
	case protocol.RequestCommand:
		return "quer rodar um comando"
	case protocol.RequestEdit:
		return "quer editar arquivos"
	default:
		return "quer usar " + r.Tool
	}
}

// approvalBody is the lines that scroll, drawn on g.
func (m *model) approvalBody(g *grid, x, w int) *body {
	a := &m.appr
	if a.built != nil && a.built.x == x && a.built.w == w {
		a.built.g = g
		return a.built
	}
	b := &body{g: g, x: x, w: w}
	a.built = b
	switch {
	case a.gone:
		b.text(2, "✓ pedido já respondido", fg(colGreen), nil)
	case !a.loaded:
		b.text(2, "carregando o pedido…", fg(colDim), nil)
	}
	b.alerts(a)
	b.head = len(b.lines)
	if b.head > 0 && len(a.reqs) > 0 {
		b.blank()
	}
	if len(a.reqs) > 1 {
		b.text(2, fmt.Sprintf("%d pedidos, do mais antigo ao mais novo; a CLI pergunta um de cada vez.", len(a.reqs)+a.more), bold(colAmber), nil)
		b.blank()
	}
	for i := range a.reqs {
		if len(a.reqs) > 1 {
			b.text(2, fmt.Sprintf("pedido %d de %d · %s", i+1, len(a.reqs)+a.more, a.reqs[i].Tool), bold(colCyan), nil)
		}
		b.request(&a.reqs[i])
		b.blank()
	}
	// The blank line at the end is not worth a scroll.
	if n := len(b.lines); n > 0 && len(a.reqs) > 0 {
		b.lines = b.lines[:n-1]
	}
	return b
}

func (m *model) drawApproval(g *grid, x, w, h int) {
	a := &m.appr
	if c := m.find(a.id); c != nil {
		at := g.text(x+1, 2, provider.Symbol(c.kind())+" ", bold(providerColor(c.kind())), w-1)
		g.text(at, 2, c.project()+" · "+c.model()+" "+a.heading(), bold(colText), x+w-at)
	} else {
		g.text(x+1, 2, a.heading(), bold(colText), w-1)
	}
	note := strings.Split(ansi.Wrap(noteR21, max(1, w-3), ""), "\n")
	buttons := h - 2
	for i, line := range note {
		g.text(x+1, buttons-len(note)+i, line, fg(colDim), w-2)
	}
	const top = 4
	indicator := buttons - len(note) - 1
	room := max(0, indicator-top)
	built := m.approvalBody(g, x, w)
	lines, alerts := built.lines, built.head
	a.room = room
	a.top = max(0, min(a.top, len(lines)-room))
	for i := range min(room, len(lines)-a.top) {
		if draw := lines[a.top+i]; draw != nil {
			draw(top + i)
		}
	}
	if room > 0 && len(lines) > room {
		more := "↓ mais abaixo"
		switch {
		case a.top+room >= len(lines):
			more = "↑ mais acima"
		case a.top > 0:
			more = "↑ mais acima · ↓ mais abaixo"
		}
		if a.top+room < alerts {
			more = "▲ há mais alertas abaixo"
		}
		g.text(x+2, indicator, fmt.Sprintf("%s · linhas %d–%d de %d · ↑↓ PgUp PgDn", more, a.top+1, a.top+room, len(lines)), bold(colAmber), w-3)
	}
	blue := uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}
	at := g.button(x+1, buttons, "Enter  ir para a sessão ▶", blue, func() { m.clicked(m.leaveApproval) }) + 3
	at = g.button(at, buttons, "Esc  voltar", uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}, m.backToOverview) + 3
	g.text(at, buttons, "aprova-se na sessão", fg(colDim), x+w-at)
}
