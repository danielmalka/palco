package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/provider"
	"github.com/danielmalka/palco/internal/terminal"
)

// View draws the window, as the prototype lays it out: the sidebar, a divider,
// and on the right the tabs, a line, the header of the session, a line and the
// program; the last line is the one of the shortcuts. Until the window has
// something to show it leaves the terminal as it was, so that a failure to open
// changes nothing.
func (m *model) View() tea.View {
	var v tea.View
	if !m.attached || m.open != nil && m.sel == "" {
		return v
	}
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeCellMotion

	left := m.left()
	w := max(0, min(m.width, maxSide+left))
	h := max(0, min(m.height, maxSide+areaTop+1))
	g := m.chrome(w, h)
	c := m.current()
	views := m.views()
	// The program's lines go as they came, beside the chrome.
	raw := m.onCLI() && w > left
	lines := make([]string, h)
	for y := range lines {
		if !raw || y < areaTop || y == h-1 {
			lines[y] = g.row(y, w)
			continue
		}
		lines[y] = m.compose(g, views, y, w)
	}
	v.Content = strings.Join(lines, "\n")

	if !m.onCLI() || c.exited || m.down || !c.frame.CursorVisible {
		return v
	}
	a := views[0].area
	x, y := a.x+c.frame.CursorX, a.y+c.frame.CursorY
	if x < min(a.x+a.w, m.width) && y < min(a.y+a.h, m.height-1) {
		v.Cursor = tea.NewCursor(x, y)
		v.Cursor.Blink = !c.frame.CursorSteady
		switch c.frame.CursorShape {
		case terminal.CursorUnderline:
			v.Cursor.Shape = tea.CursorUnderline
		case terminal.CursorBar:
			v.Cursor.Shape = tea.CursorBar
		}
	}
	return v
}

// chrome is everything Palco draws itself.
func (m *model) chrome(w, h int) *grid {
	g := newGrid(w, h)
	if h == 0 {
		return g
	}
	m.sidebar(g)
	for y := range h - 1 {
		g.text(m.side(), y, "│", fg(colDim), 1)
	}
	m.right(g, m.left(), w-m.left(), h)

	g.fill(0, h-1, w, 1, colSel)
	text, st := m.status()
	g.text(1, h-1, text, st, w-1)
	switch {
	case m.confirm != nil:
		m.drawConfirm(g)
	case m.help:
		m.drawHelp(g)
	case m.splitting != nil:
		m.drawDivide(g)
	}
	return g
}

// right draws the tabs and the screen, from column x.
func (m *model) right(g *grid, x, w, h int) {
	if w <= 0 {
		return
	}
	tab := func(at int, label string, on bool, do func()) int {
		st := uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}
		if on {
			st.Fg, st.Bg = colBase, colBlue
		}
		return g.button(at, 0, label, st, do) + 1
	}
	back := "Segundo plano"
	if m.narrow() {
		back = "Fundo"
	}
	general := "Geral"
	if n := m.waiting(); n > 0 {
		general = fmt.Sprintf("Geral !%d", n)
	}
	at := tab(x+1, general, m.screen == screenOverview || m.screen == screenApproval, m.openOverview)
	at = tab(at, "Sessão", m.screen == screenSession, func() { m.screen = screenSession })
	at = tab(at, back, m.screen == screenBack, m.openBack)
	at = tab(at, "Histórico", m.screen == screenHistory, m.openHistory)
	tab(at, "Configurações", m.screen == screenSettings, m.openSettings)
	rule := strings.Repeat("─", w)
	g.text(x, 1, rule, fg(colDim), w)
	c := m.current()
	switch {
	case m.screen == screenApproval:
		m.drawApproval(g, x, w, h)
		return
	case m.screen == screenNew:
		m.drawNew(g, x, w, h)
		return
	case m.screen == screenBack:
		m.drawBack(g, x, w, h)
		return
	case m.screen == screenHistory:
		m.drawHistory(g, x, w, h)
		return
	case m.screen == screenSettings:
		m.drawSettings(g, x, w, h)
		return
	case m.screen == screenOverview && len(m.cards)+len(m.hidden)+len(m.past.entries) > 0:
		m.drawOverview(g, x, w, h)
		return
	case c == nil:
		m.drawEmpty(g, x, w)
		return
	}
	// The button takes its place first, and the header what is left.
	label, do := "Dividir", m.divide
	if m.split.on() {
		label, do = "Desfazer", m.undivide
	}
	button := x + w - ansi.StringWidth(label) - 3
	views := m.views()
	m.headers(g, views, w, h, button-1)
	g.button(button, 2, label, uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}, do)
	g.text(x, 3, rule, fg(colDim), w)
	if len(views) == 2 && views[0].area.y == views[1].area.y {
		g.text(max(views[0].area.x, views[1].area.x)-1, 3, "┼", fg(colDim), 1)
	}
	// Under a dialog or the shortcuts the programs are drawn with the rest.
	if !m.onCLI() {
		for _, v := range views {
			pane, a := m.card(v.id), v.area
			if pane == nil {
				continue
			}
			for i, line := range pane.frame.Lines[:min(len(pane.frame.Lines), max(0, min(a.h, h-1-a.y)))] {
				uv.NewStyledString(line).Draw(g.buf, uv.Rect(a.x, a.y+i, a.w, 1))
			}
		}
	}
}

// header is what a session says of itself, from x up to end.
func (m *model) header(g *grid, c *card, name uv.Style, x, y, end int) {
	at := g.text(x, y, provider.Symbol(c.kind())+" ", bold(providerColor(c.kind())), end-x)
	at = g.text(at, y, c.model(), name, end-at) + 2
	at = g.text(at, y, c.project(), fg(colCyan), end-at) + 2
	symbol, word, color := c.state()
	at = g.text(at, y, symbol+" "+strings.ToLower(word), fg(color), end-at) + 2
	// Whole or not at all: a cut percentage would read as another one.
	if percent, bar, _, ok := c.context(); ok && at+17 <= end {
		g.text(at, y, fmt.Sprintf("%s %d%%", bar, percent), fg(colDim), end-at)
	}
}

// status is the last line: what the window waits for, or how to see the
// shortcuts.
func (m *model) status() (string, uv.Style) {
	var text string
	st := fg(colDim)
	switch c := m.current(); {
	case m.farewell != "":
		text = m.farewell
	case m.down:
		text, st = "sem conexão, tentando de novo · "+m.combo("sair")+" sai", bold(colAmber)
	case m.prefix:
		text, st = m.set.Prefix+" …  aperte a tecla do atalho (Esc cancela)", bold(colAmber)
	case c != nil && c.exited && m.screen == screenSession:
		text = fmt.Sprintf("terminou: código %d · %s fecha o card · %s sai", c.code, m.combo("fechar"), m.combo("sair"))
	case m.notice != "":
		return m.notice, bold(colAmber)
	case m.warning != "":
		return m.warning, bold(colAmber)
	default:
		return m.combo("ajuda") + "  atalhos", st
	}
	if m.notice != "" {
		text += " · " + m.notice
	}
	return text, st
}
