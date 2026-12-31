package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"path/filepath"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
	"github.com/danielmalka/palco/internal/terminal"
)

// The sidebar, as docs/prototipo/barra.js lays it out.
const (
	sideWidth = 34
	cardWidth = sideWidth - 2
	textWidth = cardWidth - 2
	cardsTop  = 2
	// cardsBelow are the lines under the cards: the count of the hidden ones and
	// the two buttons that come with the new-session and background screens.
	cardsBelow = 5
	noData     = "sem dado"
)

// card is a session in the sidebar. An ended one stays until the owner closes it.
type card struct {
	protocol.SessionInfo
	closing bool // ended from the dialog: the card leaves with the program
	exited  bool
	code    int
	frame   terminal.Frame // the last one received
}

func (c *card) kind() provider.Kind { return provider.Of(c.Program) }

func (c *card) project() string { return filepath.Base(c.Dir) }

// folder is the one it was opened in, as asked: Dir may have lost something.
func (c *card) folder() string { return cmp.Or(c.Path, c.Dir) }

// model is the model line; a shell has no model.
func (c *card) model() string {
	switch {
	case c.kind() == provider.Shell:
		return filepath.Base(c.Program)
	case c.Model != "":
		return c.Model
	}
	return "modelo: " + noData
}

// context is how much of its context the session used, as the program counts
// it: the percentage, the bar of eight blocks and its color. ok is false when the program did not tell.
func (c *card) context() (percent int, bar string, col color.Color, ok bool) {
	if c.Window <= 0 || c.Used < 0 || c.Used > c.Window || c.Percent < 0 || c.Percent > 100 {
		return 0, "", nil, false
	}
	percent = c.Percent
	full := (percent*8 + 50) / 100
	if percent > 0 {
		full = max(full, 1)
	}
	col = colGreen
	if percent >= 70 {
		col = colAmber
	}
	return percent, "ctx " + strings.Repeat("█", full) + strings.Repeat("░", 8-full), col, true
}

// figures is the percentage and the tokens used. The window is said only when
// they give that percentage: it may be counted over a smaller one.
func (c *card) figures(percent int) string {
	s := fmt.Sprintf("%d%% %s", percent, thousands(c.Used))
	if off := percent*c.Window - c.Used*100; off > -c.Window && off < c.Window {
		s += "/" + thousands(c.Window)
	}
	return s
}

func thousands(n int) string { return fmt.Sprintf("%dk", (n+500)/1000) }

// needs reports that the program waits for the owner.
func (c *card) needs() bool { return !c.exited && c.State == "blocked" }

// calm reports that closing the session loses no work, as far as it told. Only
// Claude Code is believed: in a shell any output can fake a report, and the
// "done" of Codex does not mean that nothing runs.
func (c *card) calm() bool {
	return c.kind() == provider.Claude && !c.exited && !c.Busy && (c.State == "idle" || c.State == "done")
}

// state is the symbol, word and color of the state; each has its own symbol.
func (c *card) state() (string, string, color.Color) {
	switch {
	case c.exited && c.code == 0, !c.exited && c.State == "done":
		return "✓", "terminou", colGreen
	case c.exited, c.State == "error":
		return "✗", "erro", colRed
	case c.State == "blocked":
		return "!", "PRECISA DE VOCÊ", colAmber
	case c.State == "working":
		return "⠿", "trabalhando", colBlue
	case c.State == "idle":
		return "○", "ocioso", colDim
	}
	return "?", noData, colDim
}

// blink is the style of the mark of a card that needs the owner.
func (m *model) blink(c *card, st uv.Style) uv.Style {
	if c.needs() && m.faded {
		st.Fg = colFaded
	}
	return st
}

// twoLines breaks s at words into at most two lines; the second is cut.
func twoLines(s string, width int) []string {
	lines := strings.Split(ansi.Wrap(protocol.Clean(s), width, ""), "\n")
	if len(lines) > 2 {
		lines = []string{lines[0], strings.Join(lines[1:], " ")}
	}
	return lines
}

func (c *card) phraseLines() []string {
	if c.Topic == "" {
		return []string{noData}
	}
	return twoLines(c.Topic, textWidth)
}

func (c *card) height() int { return 5 + len(c.phraseLines()) }

// cardsEnd is the line under the last one a card may use.
func (m *model) cardsEnd() int {
	if m.narrow() {
		return m.height - 1 - cardsBelow + 1 // one button only
	}
	return m.height - 1 - cardsBelow
}

// take is the lines a card uses in the list: an icon of the rail has two and a
// blank one.
func (m *model) take(c *card) int {
	if m.narrow() {
		return 3
	}
	return c.height()
}

// fits is how many cards fit from first on: at least one, cut short when the
// window is too low.
func (m *model) fits(first int) int {
	y, n := cardsTop, 0
	for i := first; i < len(m.cards); i++ {
		if y += m.take(&m.cards[i]); y > m.cardsEnd() {
			break
		}
		n++
	}
	if n == 0 && first < len(m.cards) {
		return 1
	}
	return n
}

// lastFirst is the furthest the list scrolls.
func (m *model) lastFirst() int {
	first := 0
	for first+m.fits(first) < len(m.cards) {
		first++
	}
	return first
}

func (m *model) scroll(d int) { m.roll = max(0, min(m.roll+d, m.lastFirst())) }

// reveal brings the card of the chosen session into view.
func (m *model) reveal() {
	i := m.index(m.sel)
	if i < 0 {
		return
	}
	m.scroll(0)
	m.roll = min(m.roll, i)
	for i >= m.roll+m.fits(m.roll) {
		m.roll++
	}
}

func (m *model) sidebar(g *grid) {
	rows, side, narrow := m.height-1, m.side(), m.narrow()
	g.fill(0, 0, side, rows, colSide)
	at := 1
	if narrow {
		at = 0
	}
	named := g.text(at, 0, "Palco", bold(colBlue), side)
	if !narrow {
		g.text(named+2, 0, m.meter.text, fg(colDim), side-named-2)
	}
	first := max(0, min(m.roll, m.lastFirst()))
	end := first + m.fits(first)
	y := cardsTop
	for i := first; i < end; i++ {
		c := &m.cards[i]
		if narrow {
			m.drawIcon(g, c, y)
		} else {
			m.drawCard(g, c, y)
		}
		y += m.take(c)
	}
	// A card too tall for a low window is cut above what comes under the list.
	if limit := max(cardsTop, m.cardsEnd()); y > limit && limit < rows {
		g.cut(limit, side, colSide)
	}
	more := func(y int, text string, d int) {
		g.fill(0, y, side, 1, colSide)
		g.text(2*at, y, text, bold(colAmber), side)
		g.click(0, y, side, 1, func() { m.scroll(d) })
	}
	above, below := "↑ mais %d acima", "↓ mais %d abaixo"
	if narrow {
		above, below = "↑ %d", "↓ %d"
	}
	if first > 0 {
		more(1, fmt.Sprintf(above, first), -1)
	}
	if rest := len(m.cards) - end; rest > 0 {
		more(max(cardsTop, m.cardsEnd()), fmt.Sprintf(below, rest), 1)
	}
	st := uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}
	switch {
	case rows-3 <= cardsTop:
	case narrow:
		g.button(1, rows-3, "+", st, m.openNew)
	default:
		g.button(1, rows-3, "+ Nova sessão", st, m.openNew)
		g.button(1, rows-2, fmt.Sprintf("⇡ Segundo plano (%d)", len(m.hidden)), st, m.openBack)
	}
}

// drawIcon is the card on the rail: provider, state and context.
func (m *model) drawIcon(g *grid, c *card, y int) {
	id := c.ID
	if c.ID == m.sel {
		g.fill(0, y, railWidth, 2, colSel)
		g.text(0, y, "❯", bold(colBlue), 1)
	} else if c.needs() {
		g.fill(0, y, railWidth, 2, colAlert)
	}
	g.text(1, y, provider.Symbol(c.kind()), bold(providerColor(c.kind())), 1)
	symbol, _, color := c.state()
	g.text(3, y, symbol, m.blink(c, bold(color)), 1)
	used := "--"
	if percent, _, _, ok := c.context(); ok {
		used = fmt.Sprintf("%d%%", percent)
	}
	g.text(1, y+1, used, fg(colDim), 4)
	g.click(0, y, railWidth, 2, func() { m.visitCard(id) })
}

// visitCard is a click on a card. When it moves the program's area, as by
// dividing the screen, a second click would fall on what was not there.
func (m *model) visitCard(id string) {
	// The second click of a double one may fall on the icon of another.
	if now().Before(m.clickUntil) {
		return
	}
	was := m.views()[0].area
	m.visit(id)
	if m.views()[0].area != was {
		m.pauseClicks(doubleClick)
	}
}

func (m *model) drawCard(g *grid, c *card, y int) {
	h, id, line := c.height(), c.ID, y+1
	bg, edge := colSide, fg(colDim)
	if c.needs() {
		bg, edge = colAlert, bold(colAmber)
	}
	if c.ID == m.sel {
		bg = colSel
		if !c.needs() {
			edge = fg(colBlue)
		}
	}
	g.fill(1, y, cardWidth, h, bg)
	g.box(1, y, cardWidth, h, edge)
	g.text(3, y, " "+c.project()+" ", fg(colDim), cardWidth-4)
	// A mark besides the color tells which card is shown.
	if c.ID == m.sel {
		g.text(0, line, "❯", bold(colBlue), 1)
	}
	g.text(2, line, provider.Symbol(c.kind()), bold(providerColor(c.kind())), 1)
	model := bold(colText)
	if c.kind() != provider.Shell && c.Model == "" {
		model = fg(colDim)
	}
	g.text(4, line, c.model(), model, 24)
	g.text(cardWidth-1, line, "×", fg(colDim), 1)
	for i, text := range c.phraseLines() {
		st := fg(colText)
		if c.Topic == "" {
			st = fg(colDim)
		}
		g.text(2, y+2+i, text, st, textWidth)
	}
	if percent, bar, col, ok := c.context(); ok {
		g.text(2, y+h-3, bar, fg(col), textWidth)
		g.text(15, y+h-3, c.figures(percent), fg(colDim), textWidth-13)
	} else {
		g.text(2, y+h-3, "contexto: "+noData, fg(colDim), textWidth)
	}
	symbol, word, color := c.state()
	g.text(2, y+h-2, symbol+" "+word, m.blink(c, bold(color)), textWidth)
	// The progress is apart from the context: a count at the end of the state.
	if c.Total > 0 && c.Done >= 0 && c.Done <= c.Total {
		count := fmt.Sprintf("%d/%d", c.Done, c.Total)
		g.text(cardWidth-1-len(count), y+h-2, count, fg(colDim), len(count))
	}
	g.click(1, y, cardWidth, h, func() { m.visitCard(id) })
	g.click(cardWidth-2, line, 3, 1, func() { m.closeCard(id) })
}
