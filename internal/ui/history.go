package ui

import (
	"image/color"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// The history, as docs/prototipo/telas.js lays out "historico".

const (
	// unknownType is what a background process answers to a message it does not
	// know.
	unknownType = "unknown message type"
	msgOld      = "Processo antigo em segundo plano: reinicie o Palco (palco --encerrar-tudo)."
	maxSearch   = 256 // bytes
)

// history is the history screen.
type history struct {
	query     string
	searching bool // what is typed goes to the query
	entries   []protocol.HistoryEntry
	waiting   bool // no reply yet to the last search
	fail      string
	cut       bool // older sessions were left out
	sel       int  // the chosen entry
	scroll    int
}

func (m *model) openHistory() {
	m.releaseHeld()
	m.screen, m.want, m.hist = screenHistory, "", history{}
	m.search()
}

// search asks the process, which owns the file.
func (m *model) search() {
	m.hist.waiting = true
	m.send(protocol.Msg{Type: protocol.TypeHistory, Text: m.hist.query})
}

func (m *model) found(msg protocol.Msg) {
	if msg.Text != m.hist.query {
		return // of what was typed before: another one is on its way
	}
	m.hist.entries, m.hist.waiting, m.hist.fail = msg.History, false, ""
	m.hist.cut = msg.Code == 2
	if msg.Code == 1 {
		m.hist.fail = "Não consegui ler o histórico em ~/.palco."
	}
	m.hist.sel = max(0, min(m.hist.sel, len(msg.History)-1))
	m.historyStep(0)
}

// addQuery adds to the search what was typed or pasted.
func (m *model) addQuery(s string) {
	s = protocol.Clean(strings.TrimRight(s, "\r\n"))
	if s == "" || len(m.hist.query)+len(s) > maxSearch {
		return
	}
	m.setQuery(m.hist.query + s)
}

func (m *model) setQuery(q string) {
	m.hist.query, m.hist.scroll, m.hist.sel = q, 0, 0
	m.search()
}

func (m *model) historyKey(k tea.Key) {
	h := &m.hist
	switch {
	case k.Code == tea.KeyEscape && (h.searching || h.query != ""):
		h.searching, m.closed = false, true
		m.setQuery("")
	case k.Code == tea.KeyEscape:
		m.leave()
	case k.Code == tea.KeyUp:
		m.historyStep(-1)
	case k.Code == tea.KeyDown:
		m.historyStep(1)
	case !h.searching && k.Code == tea.KeyEnter:
		// The wheel may have taken the chosen one away: it is shown first.
		if !m.chosenInView() {
			m.historyStep(0)
			m.closed = true
			return
		}
		m.askReopen(h.sel)
	case !h.searching:
		if m.pressed(k, "busca") {
			h.searching, m.closed = true, true // its repeats are not the search
		}
	case k.Code == tea.KeyEnter:
		h.searching = false
	case k.Code == tea.KeyBackspace && h.query != "":
		_, n := utf8.DecodeLastRuneInString(h.query)
		m.setQuery(h.query[:len(h.query)-n])
	case k.Mod&^(locks|tea.ModShift) == 0:
		m.addQuery(k.Text)
	}
}

// historyRoom is the rows of the list, between the search and the two footer lines.
func (m *model) historyRoom() int { return max(0, min(m.height, maxSide+areaTop+1)-7) }

func (m *model) historyScroll(d int) {
	lines, _ := m.historyLines(nil, 0, 0)
	m.hist.scroll = max(0, min(m.hist.scroll+d, len(lines)-m.historyRoom()))
}

// historyStep moves the choice and brings it into view, clear of the lines that
// say there is more.
func (m *model) historyStep(d int) {
	h := &m.hist
	h.sel = max(0, min(h.sel+d, len(h.entries)-1))
	_, at := m.historyLines(nil, 0, 0)
	room := m.historyRoom()
	margin := 0
	if room >= 3 {
		margin = 1
	}
	h.scroll = max(min(h.scroll, at-margin), at-room+1+margin)
	if h.sel == 0 && at < room-margin {
		h.scroll = 0 // with its day, and the warning above it
	}
	m.historyScroll(0) // within the list
}

// chosenInView reports that the chosen entry is on the screen.
func (m *model) chosenInView() bool {
	_, at := m.historyLines(nil, 0, 0)
	return at >= m.hist.scroll && at < m.hist.scroll+m.historyRoom()
}

var weekdays = [...]string{"DOMINGO", "SEGUNDA", "TERÇA", "QUARTA", "QUINTA", "SEXTA", "SÁBADO"}

// day names the day of t as seen at now.
func day(t, now time.Time) string {
	date := func(t time.Time) string { return t.Format("2006-01-02") }
	switch {
	case date(t) == date(now):
		return "HOJE"
	case date(t) == date(now.AddDate(0, 0, -1)):
		return "ONTEM"
	case t.Year() == now.Year():
		return weekdays[t.Weekday()] + ", " + t.Format("02/01")
	}
	return weekdays[t.Weekday()] + ", " + t.Format("02/01/2006")
}

// kindOf is the kind of a CLI of the history, which has its name or, for
// another program, the name of the program.
func kindOf(cli string) provider.Kind {
	i := slices.IndexFunc(kinds, func(k provider.Kind) bool { return k != provider.Other && provider.Name(k) == cli })
	if i < 0 {
		return provider.Other
	}
	return kinds[i]
}

func result(r string) (string, color.Color) {
	switch r {
	case "ok":
		return "✓ feito", colGreen
	case "falhou":
		return "✗ falhou", colRed
	case "encerrada":
		return "■ encerrada", colDim
	case "interrompida":
		return "! interrompida", colAmber
	}
	return "⠿ rodando", colBlue
}

// historyLines are the entries under the day of each, and the line of the chosen
// one; g is used only to draw.
func (m *model) historyLines(g *grid, x, w int) (lines []line, chosen int) {
	last := ""
	if m.hist.cut {
		lines = append(lines, line{draw: func(y int) { g.text(x+1, y, "Só as 500 sessões mais recentes.", fg(colAmber), w-1) }}, line{})
	}
	for i, e := range m.hist.entries {
		t := time.UnixMilli(e.Started)
		if d := day(t, now()); d != last {
			if last != "" {
				lines = append(lines, line{})
			}
			last = d
			lines = append(lines, line{draw: func(y int) { g.text(x+1, y, d, bold(colCyan), w-1) }})
		}
		if i == m.hist.sel {
			chosen = len(lines)
		}
		lines = append(lines, line{draw: func(y int) {
			if i == m.hist.sel {
				g.fill(x+1, y, w-2, 1, colSel)
				g.text(x, y, "❯", bold(colBlue), 1) // a mark besides the color
			}
			g.click(x+1, y, w-2, 1, func() {
				if !now().Before(m.clickUntil) { // the second of a double click
					m.clicked(func() { m.askReopen(i) })
				}
			})
			kind, title := kindOf(e.CLI), e.Title
			if kind == provider.Other { // the symbol does not tell which
				title = e.CLI + " · " + title
			}
			g.text(x+2, y, t.Format("15:04"), fg(colDim), 5)
			g.text(x+9, y, provider.Symbol(kind), bold(providerColor(kind)), 1)
			g.text(x+11, y, e.Project, bold(colText), 13)
			g.text(x+25, y, title, fg(colText), w-41)
			word, c := result(e.Result)
			g.text(x+w-15, y, word, fg(c), 14)
		}})
	}
	return lines, chosen
}

func (m *model) drawHistory(g *grid, x, w, h int) {
	s := &m.hist
	g.text(x+1, 2, "Buscar:", bold(colText), w-1)
	g.fill(x+9, 2, w-11, 1, colSel)
	value, st := s.query, fg(colText)
	switch {
	case s.searching:
		value += "▏"
	case value == "":
		value, st = "aperte "+m.set.Keys["busca"]+" ou clique aqui para buscar", fg(colDim)
	}
	g.text(x+10, 2, value, st, w-13)
	g.click(x+1, 2, w-2, 1, func() { m.hist.searching = true })

	switch {
	case s.fail != "":
		g.text(x+2, 4, s.fail, bold(colAmber), w-2)
	case len(s.entries) > 0:
		lines, chosen := m.historyLines(g, x, w)
		drawLines(g, lines, s.scroll, chosen, x, 4, w, m.historyRoom())
	case s.waiting:
		g.text(x+2, 4, "⠿ lendo…", fg(colDim), w-2)
	case s.query != "":
		g.text(x+2, 4, "Nada encontrado para essa busca.", fg(colDim), w-2)
	default:
		g.text(x+2, 4, "Nenhuma sessão no histórico ainda.", fg(colDim), w-2)
	}
	g.text(x+1, h-3, "Em ~/.palco se guarda título, projeto, CLI, datas, resultado, pasta,", fg(colDim), w-2)
	g.text(x+1, h-2, "nome digitado e identificador da conversa; nada do que foi conversado.", fg(colDim), w-2)
}

// askReopen asks how to open again the entry i, or says why it cannot.
func (m *model) askReopen(i int) {
	if i < 0 || i >= len(m.hist.entries) {
		return
	}
	e := m.hist.entries[i]
	m.hist.sel, m.hist.searching = i, false
	switch {
	case m.past.sending != "":
		m.notice = "abrindo…"
	case e.Reopen == protocol.ReopenOpen:
		m.notice = "não abre: a sessão ainda está aberta"
	case e.Reopen == protocol.ReopenLost:
		m.notice = "não abre: a pasta ou o programa não foram gravados"
	case e.Reopen != protocol.ReopenResume && e.Reopen != protocol.ReopenNew && e.Reopen != protocol.ReopenBusy:
		m.notice = msgOld // it does not say what can be done
	default:
		// The repeats of this Enter choose nothing.
		m.releaseHeld()
		m.confirm, m.help, m.closed = &confirm{again: &e}, false, true
	}
}

func (m *model) reopenOptions() []button {
	c := m.confirm
	choose := func(how string, sure bool) func() {
		return func() {
			// Nothing opens from a dialog that is not whole on the screen.
			if d := m.reopenLayout(m.gridSize()); !d.whole {
				m.notice = "aumente a janela para confirmar"
				return
			}
			m.sendReopen(&confirm{again: c.again, how: how}, sure)
		}
	}
	if c.why != "" {
		return []button{{"Abrir nessa pasta", choose(c.how, true)}, {"Cancelar", func() {}}}
	}
	fresh := button{"Começar nova", choose(protocol.ReopenNew, false)}
	if c.again.Reopen != protocol.ReopenResume {
		return []button{fresh}
	}
	return []button{{"Retomar a conversa", choose(protocol.ReopenResume, false)}, fresh}
}

func (m *model) sendReopen(c *confirm, sure bool) {
	if m.down || m.past.sending != "" {
		return
	}
	cols, rows := m.area()
	m.reopening, m.past.sending, m.notice = c, c.again.ID, "abrindo…"
	m.send(protocol.Msg{Type: protocol.TypeResume, ID: c.again.ID, Reopen: c.how, Confirmed: sure,
		Cols: cols, Rows: rows, Fg: m.fg, Bg: m.bg, Env: m.env})
}

// doubtReopen asks to confirm the folder of what was chosen, unless the owner
// walked away.
func (m *model) doubtReopen(why string) {
	c := m.reopening
	m.reopening, m.past.sending, m.notice = nil, "", ""
	if m.screen != screenHistory || m.confirm != nil || m.help {
		m.notice = "não abriu: " + why
		return
	}
	c.why = why
	m.confirm = c
	// The second click of the double one that asked is not an ok to the folder.
	m.pauseClicks(doubleClick)
	m.quietUntil = now().Add(quiet) // a key on its way was not an answer to it
}

// dialog is the question of the history as it fits in the window.
type dialog struct {
	title string
	lines []string
	warn  int // how many of the last lines are the warning
	w, h  int
	// whole is that the buttons are on the screen and, to confirm a folder, so
	// is all that was said of it.
	whole bool
}

// reopenLayout fits the dialog in a window of gw by gh: what says less goes
// first, so that the buttons stay.
func (m *model) reopenLayout(gw, gh int) dialog {
	c := m.confirm
	e := *c.again
	d := dialog{title: "Reabrir sessão", w: min(58, gw)}
	inner := max(1, d.w-6)
	warn := ""
	switch {
	case c.why != "":
		d.title, warn = "Confirmar a pasta", c.why
	case e.Reopen == protocol.ReopenBusy:
		warn = "a conversa já está aberta em outra sessão: abre uma nova"
	case e.Reopen == protocol.ReopenNew:
		warn = msgFresh
	}
	d.lines = []string{provider.Symbol(kindOf(e.CLI)) + " " + e.Project + " · " + e.CLI}
	if e.Run != "" {
		d.lines = append(d.lines, "programa: "+cutStart(e.Run, inner-10))
	}
	if c.why == "" { // the warning of a folder says which
		if e.Dir != "" {
			d.lines = append(d.lines, "pasta: "+cutStart(e.Dir, inner-7))
		}
		d.lines = append(d.lines, e.Title)
	}
	// Two borders, a blank, the buttons and the hint.
	const around = 5
	var said []string
	if warn != "" {
		said = strings.Split(ansi.Hardwrap("▲ "+warn, inner, true), "\n")
	}
	d.lines = d.lines[:max(0, min(len(d.lines), gh-around-len(said)))]
	room := max(0, gh-around)
	options := m.options()
	need := 4 // the margins of the box
	for i, b := range options {
		need += ansi.StringWidth(b.label) + 2 + 2*min(i, 1)
	}
	d.whole = gh >= around && need <= d.w && (c.why == "" || len(said) <= room)
	d.warn = min(len(said), room)
	d.lines = append(d.lines, said[:d.warn]...)
	d.h = len(d.lines) + around
	return d
}

func (m *model) drawReopen(g *grid) {
	c := m.confirm
	d := m.reopenLayout(g.buf.Width(), g.buf.Height())
	x, y := g.overlay(d.w, d.h, 12, d.title, bold(colAmber))
	for i, l := range d.lines {
		st := fg(colText)
		if i >= len(d.lines)-d.warn {
			st = bold(colAmber)
		}
		g.text(x+3, y+1+i, l, st, d.w-6)
	}
	at, row := x+3, y+max(0, min(d.h, g.buf.Height())-3)
	for i, b := range m.options() {
		st := uv.Style{Fg: colText, Bg: colSide, Attrs: uv.AttrBold}
		if i == c.focus {
			st.Fg, st.Bg = colBase, colBlue
			g.text(at-1, row, "❯", bold(colBlue), 1) // a mark besides the color
		}
		at = g.button(at, row, b.label, st, func() {
			if !now().Before(m.clickUntil) { // the second of a double click
				m.pick(b)
			}
		}) + 2
	}
	g.text(x+3, row+1, "Esc fecha sem abrir", fg(colDim), d.w-6)
}
