package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// openBack shows the sessions in the background.
func (m *model) openBack() {
	m.releaseHeld()
	m.screen, m.backID, m.backEnd, m.peek = screenBack, "", false, ""
	m.backFollow()
}

// backIndex is the chosen row of the screen, -1 when there is none.
func (m *model) backIndex() int {
	for i := range m.backRows() {
		if m.backRow(i) == m.backID {
			return i
		}
	}
	return min(0, m.backRows()-1)
}

// backFollow keeps a row chosen, and asks for the preview of a live session when
// the choice changes.
func (m *model) backFollow() {
	if i := m.backIndex(); m.screen == screenBack && i >= 0 && m.backRow(i) != m.backID {
		m.backChoose(i)
	}
}

func (m *model) backChoose(i int) {
	m.backID, m.backEnd, m.peek = m.backRow(i), false, ""
	m.past.armed, m.past.doubt = "", ""
	if i < len(m.hidden) {
		m.send(protocol.Msg{Type: protocol.TypePeek, ID: m.backID})
	}
}

// takeBack brings the chosen session back to the sidebar, list shows it, or
// opens again one from before the restart.
func (m *model) takeBack() {
	i := m.backIndex()
	if e, ok := m.pastAt(i); ok {
		m.resumePast(e)
		return
	}
	if i < 0 {
		return
	}
	id := m.hidden[i].ID
	m.leave()
	m.await(id)
}

// endBack ends the chosen session, after asking, or dismisses the chosen entry
// from before the restart, which runs nothing.
func (m *model) endBack() {
	i := m.backIndex()
	if e, ok := m.pastAt(i); ok {
		m.closed = true
		if m.past.sending == "" {
			m.send(protocol.Msg{Type: protocol.TypeClose, ID: e.ID})
		}
		return
	}
	if i >= 0 {
		m.ask(m.hidden[i].ID, true)
	}
}

func (m *model) backKey(k tea.Key) {
	n, i := m.backRows(), m.backIndex()
	switch {
	case k.Code == tea.KeyEscape:
		m.leave()
	case n == 0:
	case k.Code == tea.KeyUp:
		m.backChoose((i + n - 1) % n)
	case k.Code == tea.KeyDown:
		m.backChoose((i + 1) % n)
	case k.Code == tea.KeyLeft || k.Code == tea.KeyRight:
		m.backEnd = !m.backEnd
	case k.Code == tea.KeyEnter && m.backEnd:
		m.endBack()
	case k.Code == tea.KeyEnter:
		m.takeBack()
	}
}

// age says how long ago a session was opened, the only time known.
func age(started int64) string {
	switch d := time.Since(time.UnixMilli(started)); {
	case d < time.Minute:
		return "agora"
	case d < time.Hour:
		return fmt.Sprintf("há %d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("há %d h", int(d.Hours()))
	default:
		return fmt.Sprintf("há %d dias", int(d.Hours())/24)
	}
}

func (m *model) drawBack(g *grid, x, w, h int) {
	g.text(x+1, 2, fmt.Sprintf("RODANDO EM SEGUNDO PLANO (%d)", len(m.hidden)), bold(colText), w-1)
	g.text(x+1, 3, "Continuam vivas sem aba.", fg(colDim), w-2)
	y := 5
	if len(m.hidden) == 0 {
		g.text(x+2, y, "✓ nenhuma", fg(colGreen), w-2)
		y += 2
	}
	n, sel := m.backRows(), m.backIndex()
	if n == 0 {
		return
	}
	// Three lines each, leaving room for the preview and the buttons, which in a
	// low window give way to the list from before the restart.
	reserve := 11
	if len(m.past.entries) > 0 {
		reserve = 4
		if h >= 32 {
			reserve = 13
		}
	}
	chosen, _ := m.pastAt(sel)
	doubt := m.doubtLines(chosen, w-4)
	if doubt != nil {
		reserve = max(reserve, len(doubt)+4)
	}
	shown := max(1, min(n, (h-1-y-reserve)/3))
	first := max(0, min(sel, n-shown))
	for i := first; i < first+shown; i++ {
		id := i
		e, past := m.pastAt(i)
		if past && (i == first || i == len(m.hidden)) {
			g.text(x+1, y, "ABERTAS ANTES DE REINICIAR", bold(colText), w-1)
			y += 2
		}
		if i == sel {
			g.fill(x+1, y, w-2, 2, colSel)
			g.text(x+2, y, "❯", bold(colBlue), 1)
		}
		g.click(x+1, y, w-2, 2, func() { m.backChoose(id) })
		if past {
			m.drawPast(g, e, x, y, w)
			y += 3
			continue
		}
		c := &m.hidden[i]
		g.text(x+4, y, provider.Symbol(c.kind()), bold(providerColor(c.kind())), 1)
		// The state and the age take the right edge when there is room.
		room := w - 7
		if w >= 60 {
			room = w - 40
			symbol, word, color := c.state()
			g.text(x+w-30, y, symbol+" "+strings.ToLower(word), fg(color), 20)
			g.text(x+w-9, y, age(c.Started), fg(colDim), 9)
		}
		g.text(x+6, y, c.project()+" · "+c.model(), bold(colText), room)
		g.text(x+6, y+1, strings.Join(c.phraseLines(), " "), fg(colDim), w-8)
		y += 3
	}
	if rest := n - shown; rest > 0 {
		// Only the sides that have some.
		var out []string
		if first > 0 {
			out = append(out, fmt.Sprintf("↑ mais %d acima", first))
		}
		if below := rest - first; below > 0 {
			out = append(out, fmt.Sprintf("↓ mais %d abaixo", below))
		}
		g.text(x+2, y-1, strings.Join(out, " · "), bold(colAmber), w-2)
	}
	y++
	if e, past := m.pastAt(sel); past {
		y = min(y, h-2-len(doubt))
		for i, text := range doubt {
			g.text(x+2, y+i, text, bold(colAmber), w-4)
		}
		y += len(doubt)
		m.pastButtons(g, e, x, min(y, h-2))
		return
	}
	var lines []string
	if m.peek != "" {
		lines = strings.Split(m.peek, "\n")
	}
	// The box gives way to the buttons in a low window.
	if height := min(len(lines)+4, h-1-y-2); height >= 3 && w >= 8 {
		g.box(x+1, y, w-2, height, fg(colDim))
		g.text(x+3, y, " prévia: "+m.hidden[sel].project()+" ", bold(colDim), w-6)
		for i, line := range lines[:max(0, min(len(lines), height-3))] {
			g.text(x+3, y+2+i, line, fg(colText), w-6)
		}
		y += height + 1
	}
	y = min(y, h-2)
	take := uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}
	end := uv.Style{Fg: colRed, Bg: colSel, Attrs: uv.AttrBold}
	mark := x
	if m.backEnd {
		take.Fg, take.Bg = colText, colSel
		end.Fg, end.Bg = colBase, colBlue
	}
	at := g.button(x+1, y, "Enter  retomar", take, func() { m.clicked(m.takeBack) }) + 2
	g.button(at, y, "Encerrar", end, m.endBack)
	if m.backEnd {
		mark = at - 1
	}
	g.text(mark, y, "❯", bold(colBlue), 1)
}
