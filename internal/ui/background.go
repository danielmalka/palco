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

// backIndex is the chosen session of the list, -1 when it is empty.
func (m *model) backIndex() int {
	for i, c := range m.hidden {
		if c.ID == m.backID {
			return i
		}
	}
	return min(0, len(m.hidden)-1)
}

// backFollow keeps a session of the list chosen, and asks for its preview when
// the choice changes.
func (m *model) backFollow() {
	if i := m.backIndex(); m.screen == screenBack && i >= 0 && m.hidden[i].ID != m.backID {
		m.backChoose(i)
	}
}

func (m *model) backChoose(i int) {
	m.backID, m.peek = m.hidden[i].ID, ""
	m.send(protocol.Msg{Type: protocol.TypePeek, ID: m.backID})
}

// takeBack brings the chosen session back to the sidebar; list shows it.
func (m *model) takeBack() {
	i := m.backIndex()
	if i < 0 {
		return
	}
	m.want = m.hidden[i].ID
	m.leave()
	m.send(protocol.Msg{Type: protocol.TypeBackground, ID: m.want})
}

func (m *model) endBack() {
	if i := m.backIndex(); i >= 0 {
		m.ask(m.hidden[i].ID, true)
	}
}

func (m *model) backKey(k tea.Key) {
	n, i := len(m.hidden), m.backIndex()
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
	if len(m.hidden) == 0 {
		g.text(x+2, 5, "✓ nenhuma", fg(colGreen), w-2)
		return
	}
	sel := m.backIndex()
	// Three lines each, leaving room for the preview and the buttons.
	shown := max(1, min(len(m.hidden), (h-1-5-11)/3))
	first := max(0, min(sel, len(m.hidden)-shown))
	y := 5
	for i := first; i < first+shown; i++ {
		c, id := &m.hidden[i], i
		if i == sel {
			g.fill(x+1, y, w-2, 2, colSel)
			g.text(x+2, y, "❯", bold(colBlue), 1)
		}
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
		g.click(x+1, y, w-2, 2, func() { m.backChoose(id) })
		y += 3
	}
	if rest := len(m.hidden) - shown; rest > 0 {
		g.text(x+2, y-1, fmt.Sprintf("↑ mais %d acima · ↓ mais %d abaixo", first, rest-first), bold(colAmber), w-2)
	}
	y++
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
	at := g.button(x+1, y, "Enter  retomar", take, m.takeBack) + 2
	g.button(at, y, "Encerrar", end, m.endBack)
	if m.backEnd {
		mark = at - 1
	}
	g.text(mark, y, "❯", bold(colBlue), 1)
}
