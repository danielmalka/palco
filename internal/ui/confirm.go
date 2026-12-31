package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// confirm is the dialog asked before a live session is closed or ended.
type confirm struct {
	id    string
	back  bool // the session is in the background: there is nowhere to leave it
	focus int
	name  string // for when the session is gone
	// again is the entry of the history asked about, instead of a session; why
	// is what the process said of its folder, and how what was chosen then.
	again    *protocol.HistoryEntry
	why, how string
}

type button struct {
	label string
	do    func()
}

// A calm session is closed without asking.
func (m *model) ask(id string, back bool) {
	m.releaseHeld()
	m.confirm, m.help = &confirm{id: id, back: back}, false
	if back {
		m.confirm.focus = 1 // "Cancelar": two Enters must not end a session
	}
	c := m.target()
	if c == nil {
		return
	}
	m.confirm.name = provider.Symbol(c.kind()) + " " + c.project()
	if c.calm() {
		m.end(id)
		m.closeConfirm() // also holds the key that asked
	}
}

func (m *model) closeConfirm() {
	if m.confirm.back {
		m.backEnd = false // the focus goes back to the list
	}
	m.confirm, m.closed = nil, true
}

// end ends a session; its card leaves with the program.
func (m *model) end(id string) {
	// A close that cannot leave must not take the card later.
	if i := m.index(id); i >= 0 && !m.down {
		m.cards[i].closing = true
	}
	m.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
}

// target is the card the dialog is about, nil once it ended or moved.
func (m *model) target() *card {
	if m.confirm == nil {
		return nil
	}
	list := m.cards
	if m.confirm.back {
		list = m.hidden
	}
	i := slices.IndexFunc(list, func(c card) bool { return c.ID == m.confirm.id })
	if i < 0 || list[i].exited {
		return nil
	}
	return &list[i]
}

func (m *model) options() []button {
	if m.confirm.again != nil {
		return m.reopenOptions()
	}
	id := m.confirm.id
	options := []button{
		{"Encerrar", func() { m.end(id) }},
		{"Cancelar", func() {}},
	}
	if !m.confirm.back {
		options = slices.Insert(options, 0, button{"Deixar em 2º plano", func() {
			m.send(protocol.Msg{Type: protocol.TypeBackground, ID: id, Background: true})
		}})
	}
	return options
}

func (m *model) pick(b button) {
	b.do()
	m.closeConfirm()
}

func (m *model) confirmKey(k tea.Key) {
	options := m.options()
	switch k.Code {
	case tea.KeyLeft, tea.KeyUp:
		m.confirm.focus = (m.confirm.focus + len(options) - 1) % len(options)
	case tea.KeyRight, tea.KeyDown, tea.KeyTab:
		m.confirm.focus = (m.confirm.focus + 1) % len(options)
	case tea.KeyEnter:
		m.pick(options[m.confirm.focus])
	case tea.KeyEscape:
		m.closeConfirm()
	}
}

// overlay is a box over the window; only what is on it answers to a click.
func (g *grid) overlay(w, h, top int, title string, border uv.Style) (x, y int) {
	width, height := g.buf.Width(), g.buf.Height()
	w, h = min(w, width), min(h, height)
	x, y = (width-w)/2, max(0, min(top, (height-h)/2))
	g.targets = nil
	g.fill(x, y, w, h, colSel)
	g.box(x, y, w, h, border)
	g.text(x+2, y, " "+title+" ", border, w-4)
	return x, y
}

func (m *model) drawConfirm(g *grid) {
	const width = 58
	if m.confirm.again != nil {
		m.drawReopen(g, width)
		return
	}
	if m.target() == nil {
		x, y := g.overlay(width, 9, 12, "Sessão encerrada", bold(colAmber))
		g.text(x+3, y+2, m.confirm.name+" já terminou.", bold(colText), width-6)
		g.button(x+3, y+6, "OK", uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}, m.closeConfirm)
		return
	}
	title, what := "Fechar sessão?", "Você pode tirar da tela sem parar o trabalho."
	if m.confirm.back {
		title, what = "Encerrar sessão?", "A CLI será parada. O trabalho em curso se perde."
	}
	x, y := g.overlay(width, 9, 12, title, bold(colAmber))
	g.text(x+3, y+2, m.confirm.name+" ainda está rodando.", bold(colText), width-6)
	g.text(x+3, y+3, what, fg(colText), width-6)
	at := x + 3
	for i, b := range m.options() {
		st := uv.Style{Fg: colText, Bg: colSide, Attrs: uv.AttrBold}
		if b.label == "Encerrar" {
			st.Fg = colRed
		}
		if i == m.confirm.focus {
			st.Fg, st.Bg = colBase, colBlue
			g.text(at-1, y+6, "❯", bold(colBlue), 1) // a mark besides the color
		}
		at = g.button(at, y+6, b.label, st, func() { m.pick(b) }) + 2
	}
}
