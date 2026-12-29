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
	// The program's lines go as they came, beside the chrome.
	raw := m.onCLI() && w > left
	lines := make([]string, h)
	for y := range lines {
		if !raw || y < areaTop || y == h-1 {
			lines[y] = g.row(y, w)
			continue
		}
		var line string
		if i := y - areaTop; i < len(c.frame.Lines) {
			line = c.frame.Lines[i]
		}
		// A frame of a larger size may still be the last one.
		if ansi.StringWidth(line) > w-left {
			line = ansi.Truncate(line, w-left, "")
		}
		lines[y] = g.row(y, left) + line
	}
	v.Content = strings.Join(lines, "\n")

	if !m.onCLI() || c.exited || m.down || !c.frame.CursorVisible {
		return v
	}
	x, y := left+c.frame.CursorX, areaTop+c.frame.CursorY
	if x < m.width && y < m.height-1 {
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
	end := x + w
	at = g.text(x+1, 2, provider.Symbol(c.kind())+" ", bold(providerColor(c.kind())), end-x-1)
	at = g.text(at, 2, c.model(), bold(colText), end-at) + 2
	at = g.text(at, 2, c.project(), fg(colCyan), end-at) + 2
	symbol, word, color := c.state()
	at = g.text(at, 2, symbol+" "+strings.ToLower(word), fg(color), end-at) + 2
	// Whole or not at all: a cut percentage would read as another one.
	if percent, bar, _, ok := c.context(); ok && at+17 <= end {
		g.text(at, 2, fmt.Sprintf("%s %d%%", bar, percent), fg(colDim), end-at)
	}
	g.text(x, 3, rule, fg(colDim), w)
	// Under a dialog or the shortcuts the program is drawn with the rest.
	if !m.onCLI() {
		for i, line := range c.frame.Lines[:min(len(c.frame.Lines), max(0, h-1-areaTop))] {
			uv.NewStyledString(line).Draw(g.buf, uv.Rect(x, areaTop+i, w, 1))
		}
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
