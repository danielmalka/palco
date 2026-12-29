package ui

import (
	"image/color"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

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
	m.historyScroll(0)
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
	m.hist.query, m.hist.scroll = q, 0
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
		m.historyScroll(-1)
	case k.Code == tea.KeyDown:
		m.historyScroll(1)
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
	last := len(m.historyLines(nil, 0, 0)) - m.historyRoom()
	m.hist.scroll = max(0, min(m.hist.scroll+d, last))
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

// historyLines are the entries under the day of each; g is used only to draw.
func (m *model) historyLines(g *grid, x, w int) []line {
	var lines []line
	last := ""
	if m.hist.cut {
		lines = append(lines, line{draw: func(y int) { g.text(x+1, y, "Só as 500 sessões mais recentes.", fg(colAmber), w-1) }}, line{})
	}
	for _, e := range m.hist.entries {
		t := time.UnixMilli(e.Started)
		if d := day(t, now()); d != last {
			if last != "" {
				lines = append(lines, line{})
			}
			last = d
			lines = append(lines, line{draw: func(y int) { g.text(x+1, y, d, bold(colCyan), w-1) }})
		}
		lines = append(lines, line{draw: func(y int) {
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
	return lines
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
		drawLines(g, m.historyLines(g, x, w), s.scroll, -1, x, 4, w, m.historyRoom())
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
