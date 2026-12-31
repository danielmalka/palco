package ui

import (
	"fmt"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// The sessions that were open before a restart, listed under the ones in the
// background. Nothing opens one but the owner choosing it.

const msgFresh = "a conversa não volta: abre uma sessão nova"

// untitled is the title of the history of a CLI that names none.
const untitled = "sem título"

type pastList struct {
	entries []protocol.HistoryEntry // as the background process told
	sending string                  // the entry asked to open again
	// armed is the entry without a conversation chosen once: a second Enter opens
	// it.
	armed string
	// doubt is the entry whose folder the process asked to have confirmed, and why
	// what it said of it.
	doubt, why string
	// failed is why the entry failedID did not open.
	failed, failedID string
}

// pastAt is the entry at row i of the background screen, whose first rows are
// the sessions in the background; ok is false for those.
func (m *model) pastAt(i int) (protocol.HistoryEntry, bool) {
	if i -= len(m.hidden); i < 0 || i >= len(m.past.entries) {
		return protocol.HistoryEntry{}, false
	}
	return m.past.entries[i], true
}

func (m *model) backRows() int { return len(m.hidden) + len(m.past.entries) }

func (m *model) backRow(i int) string {
	if e, ok := m.pastAt(i); ok {
		return e.ID
	}
	return m.hidden[i].ID
}

// resumePast asks for e to be opened again. Without a conversation, the first
// time only says that it does not come back.
func (m *model) resumePast(e protocol.HistoryEntry) {
	m.closed = true // the repeats of this Enter confirm and open nothing
	if m.down || m.past.sending != "" {
		return
	}
	sure := m.past.doubt == e.ID
	if !e.Resumable && !sure && m.past.armed != e.ID {
		m.past.armed = e.ID
		m.notice = "Enter de novo abre uma sessão nova, sem a conversa"
		return
	}
	cols, rows := m.area()
	m.past.sending, m.past.armed, m.past.doubt, m.past.failed, m.notice = e.ID, "", "", "", "abrindo…"
	m.reopening = nil
	m.send(protocol.Msg{Type: protocol.TypeResume, ID: e.ID, Confirmed: sure, Cols: cols, Rows: rows, Fg: m.fg, Bg: m.bg, Env: m.env})
}

// reopened shows the session asked for, unless the owner walked away: the list
// brings it then.
func (m *model) reopened(id string) {
	m.past.sending, m.notice = "", ""
	from := screenBack
	if m.reopening != nil { // asked on the history
		from, m.reopening = screenHistory, nil
	}
	if m.screen != from || m.confirm != nil || m.help {
		return
	}
	m.screen = screenSession
	m.opened(id, &protocol.Msg{})
	m.waitFor('\r') // the Enter that asked may still be down
}

func (m *model) refused(text string) {
	m.past.failedID, m.past.failed = m.past.sending, protocol.Clean(text)
	m.past.sending, m.notice = "", "não abriu: "+protocol.Clean(text)
}

// doubted asks for a second Enter, with the folder whole on the screen.
func (m *model) doubted(why string) {
	if m.reopening != nil {
		m.doubtReopen(protocol.Clean(why))
		return
	}
	m.past.doubt, m.past.why, m.past.sending = m.past.sending, protocol.Clean(why), ""
	m.notice = "Enter de novo abre nessa pasta"
	// A key on its way was not an answer to it.
	m.quietUntil = now().Add(quiet)
}

// doubtLines is why e waits for a confirmation, nil when it does not.
func (m *model) doubtLines(e protocol.HistoryEntry, w int) []string {
	if m.past.doubt != e.ID {
		return nil
	}
	return strings.Split(ansi.Hardwrap("▲ "+m.past.why, max(1, w), true), "\n")
}

// cutStart is the end of s that fits in n cells.
func cutStart(s string, n int) string {
	if over := ansi.StringWidth(s) - n; over > 0 {
		return ansi.TruncateLeft(s, over+1, "…")
	}
	return s
}

func (m *model) drawPast(g *grid, e protocol.HistoryEntry, x, y, w int) {
	kind := kindOf(e.CLI)
	g.text(x+4, y, provider.Symbol(kind), bold(providerColor(kind)), 1)
	room := w - 7
	dir, when := protocol.Clean(e.Dir), time.UnixMilli(e.Started).Format("02/01 15:04")
	// Without a title, when and where take its line, and are said there only.
	title, bare := e.Title, e.Title == untitled
	if bare {
		title = when + " em " + cutStart(dir, max(8, w-24))
	} else if w >= 60 {
		room = w - 22
		g.text(x+w-15, y, when, fg(colDim), 14)
	}
	at := g.text(x+6, y, e.Project+" · "+e.CLI, bold(colText), room)
	// The end of the folder is what tells it apart.
	if left := x + 6 + room - at - 3; !bare && left > 8 && dir != "" {
		g.text(at, y, " · "+cutStart(dir, left), fg(colDim), left+3)
	}
	warn := !e.Resumable && m.past.failedID != e.ID
	switch {
	case m.past.failedID == e.ID && m.past.failed != "" && bare:
		// The reason under what tells the entry apart, in the line left between entries.
		g.text(x+6, y+1, title, fg(colDim), w-8)
		g.text(x+6, y+2, "✗ "+m.past.failed, fg(colRed), w-8)
	case m.past.failedID == e.ID && m.past.failed != "":
		g.text(x+6, y+1, "✗ "+m.past.failed, fg(colRed), w-8)
	case warn && bare: // the warning goes up, beside the name
		g.text(at+3, y, "▲ "+msgFresh, fg(colAmber), x+w-2-at-3)
		g.text(x+6, y+1, title, fg(colDim), w-8)
	case warn:
		at := g.text(x+6, y+1, "▲ "+msgFresh, fg(colAmber), w-8)
		g.text(at, y+1, " · "+title, fg(colDim), x+w-2-at)
	default:
		g.text(x+6, y+1, title, fg(colDim), w-8)
	}
}

// pastLine tells the overview how many wait to be opened again.
func (m *model) pastLine() string {
	n := len(m.past.entries)
	text := fmt.Sprintf("↺ %d sessões abertas antes de reiniciar · %s  segundo plano", n, m.combo("resgatar"))
	if n == 1 {
		text = fmt.Sprintf("↺ 1 sessão aberta antes de reiniciar · %s  segundo plano", m.combo("resgatar"))
	}
	return text
}

// pastButtons are the ones under the list when an entry of the past is chosen.
func (m *model) pastButtons(g *grid, e protocol.HistoryEntry, x, y int) {
	label := "Enter  retomar"
	switch {
	case m.past.doubt == e.ID:
		label = "Enter  abrir nessa pasta"
	case !e.Resumable:
		label = "Enter  abrir nova"
	}
	take := uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}
	end := uv.Style{Fg: colRed, Bg: colSel, Attrs: uv.AttrBold}
	if m.backEnd {
		take.Fg, take.Bg = colText, colSel
		end.Fg, end.Bg = colBase, colBlue
	}
	at := g.button(x+1, y, label, take, func() {
		// The second click of a double one confirms nothing.
		if now().Before(m.clickUntil) {
			return
		}
		m.clicked(func() { m.resumePast(e) })
	}) + 2
	g.button(at, y, "Encerrar", end, func() {
		// The second click of a double one would take out the next entry.
		if now().Before(m.clickUntil) {
			return
		}
		m.clicked(m.endBack)
	})
	mark := x
	if m.backEnd {
		mark = at - 1
	}
	g.text(mark, y, "❯", bold(colBlue), 1)
}
