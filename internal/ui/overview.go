package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// The overview, as docs/prototipo/telas.js lays out "geral": what waits for the
// owner, every session and what happened lately.

// recent is how many events the overview shows.
const recent = 6

// mark is a row of the overview that can be chosen. A session that waits has
// two: one among those waiting and one in the list of sessions.
type mark struct {
	id    string
	alert bool
}

// every is all the sessions: the ones of the sidebar, then the background.
func (m *model) every() []card { return slices.Concat(m.cards, m.hidden) }

// waiting is how many sessions wait for the owner.
func (m *model) waiting() int {
	n := 0
	for _, c := range m.every() {
		if c.needs() {
			n++
		}
	}
	return n
}

// marks are the rows in the order they are drawn.
func (m *model) marks() []mark {
	var waiting, sessions []mark
	for _, c := range m.every() {
		if c.needs() {
			waiting = append(waiting, mark{c.ID, true})
		}
		sessions = append(sessions, mark{id: c.ID})
	}
	return append(waiting, sessions...)
}

// pickFollow keeps the chosen row on the same session while the rows change.
func (m *model) pickFollow() {
	marks := m.marks()
	if slices.Contains(marks, m.row) {
		return
	}
	i := slices.IndexFunc(marks, func(k mark) bool { return k.id == m.row.id })
	switch {
	case len(marks) == 0:
		m.row = mark{}
	default:
		m.row = marks[max(0, i)]
	}
}

func (m *model) openOverview() {
	m.releaseHeld()
	m.screen, m.want, m.row = screenOverview, "", mark{}
	m.pickFollow()
}

func (m *model) pickStep(d int) {
	if marks := m.marks(); len(marks) > 0 {
		m.row = marks[(slices.Index(marks, m.row)+d+len(marks))%len(marks)]
	}
}

// goTo takes the owner to the session of id. One in the background is brought
// back first, and the overview stays until the list has it, see list.
func (m *model) goTo(id string) {
	switch {
	case m.index(id) >= 0:
		m.visit(id)
	case !m.down:
		m.await(id)
	}
}

func (m *model) overviewKey(k tea.Key) {
	switch k.Code {
	case tea.KeyEscape:
		m.leave()
	case tea.KeyUp:
		m.pickStep(-1)
	case tea.KeyDown:
		m.pickStep(1)
	case tea.KeyEnter:
		if m.row.id != "" {
			m.closed = true // the repeats of this Enter are not for the program
			m.goTo(m.row.id)
		}
	}
}

// line is one row of the scrolling part; draw is nil for a blank one.
type line struct {
	mark mark // zero for one that cannot be chosen
	draw func(y int)
}

func (m *model) overviewLines(g *grid, x, w int) []line {
	var lines []line
	title := func(text string, c color.Color) {
		lines = append(lines, line{draw: func(y int) { g.text(x+1, y, text, bold(c), w-1) }})
	}
	sessions := m.every()
	title(fmt.Sprintf("PRECISA DE VOCÊ (%d)", m.waiting()), colAmber)
	if m.waiting() == 0 {
		lines = append(lines, line{draw: func(y int) { g.text(x+2, y, "✓ nada esperando", fg(colGreen), w-2) }})
	}
	for i := range sessions {
		if c := &sessions[i]; c.needs() {
			lines = append(lines, line{mark{c.ID, true}, func(y int) { m.drawWaiting(g, c, x, y, w) }})
		}
	}
	lines = append(lines, line{})
	if len(m.past.entries) > 0 {
		lines = append(lines, line{draw: func(y int) {
			g.text(x+1, y, m.pastLine(), bold(colCyan), w-2)
			g.click(x, y, w, 1, m.openBack)
		}}, line{})
	}
	title("SESSÕES", colText)
	for i := range sessions {
		c := &sessions[i]
		lines = append(lines, line{mark{id: c.ID}, func(y int) { m.drawSession(g, c, x, y, w) }})
		lines = append(lines, taskLines(g, c.Done, c.Tasks, x, w)...)
	}
	return lines
}

// taskLines are the two lines of what a session did and has left, as the
// prototype lays them out, and a blank one after them. None without tasks.
// count is how many were done, which may be more than the names sent.
func taskLines(g *grid, count int, tasks []protocol.Task, x, w int) []line {
	var done, left []string
	for _, t := range tasks {
		if t.Done {
			done = append(done, t.Title)
		} else {
			left = append(left, t.Title)
		}
	}
	// What was done does not fit: the last one, and how many came before.
	if len(done) > 2 {
		done[0] = fmt.Sprintf("(+%d antes) %s", max(count, len(done))-1, done[len(done)-1])
	}
	var lines []line
	for i := range min(2, max(len(done), len(left))) {
		lines = append(lines, line{draw: func(y int) {
			half := w / 2
			if i < len(done) {
				g.text(x+3, y, "✓ "+done[i], fg(colGreen), half-4)
			}
			if i < len(left) {
				g.text(x+half, y, "○ "+left[i], fg(colText), w-half-1)
			}
		}})
	}
	if len(lines) > 0 {
		lines = append(lines, line{})
	}
	return lines
}

// chosenRow marks and answers for the row of k at y.
func (m *model) chosenRow(g *grid, k mark, x, y, w int) {
	if k == m.row {
		g.fill(x+1, y, w-2, 1, colSel)
		g.text(x, y, "❯", bold(colBlue), 1) // a mark besides the color
	}
	g.click(x, y, w, 1, func() { m.clicked(func() { m.goTo(k.id) }) })
}

func (m *model) drawWaiting(g *grid, c *card, x, y, w int) {
	g.fill(x+1, y, w-2, 1, colAlert)
	m.chosenRow(g, mark{c.ID, true}, x, y, w)
	g.text(x+2, y, "!", m.blink(c, bold(colAmber)), 1)
	g.text(x+4, y, provider.Symbol(c.kind()), bold(providerColor(c.kind())), 1)
	// The program's phrase is shown here and nowhere else.
	note := strings.TrimSpace(c.Note)
	if note == "" {
		note = "precisa de você"
	}
	g.text(x+6, y, c.project()+" · "+note, bold(colText), w-16)
	g.text(x+w-9, y, "ver ▶", bold(colBlue), 7)
}

func (m *model) drawSession(g *grid, c *card, x, y, w int) {
	m.chosenRow(g, mark{id: c.ID}, x, y, w)
	g.text(x+1, y, provider.Symbol(c.kind()), bold(providerColor(c.kind())), 1)
	symbol, word, color := c.state()
	// A narrow window keeps the symbol of the state only.
	end := x + w - 33
	if w < 60 {
		end = x + w - 4
		g.text(x+w-3, y, symbol, bold(color), 1)
	} else {
		g.text(x+w-31, y, symbol+" "+strings.ToLower(word), fg(color), 22)
		g.text(x+w-8, y, strings.TrimPrefix(age(c.Started), "há "), fg(colDim), 7)
	}
	at := g.text(x+3, y, c.project(), bold(colText), end-x-3)
	if c.Background {
		at = g.text(at, y, " · 2º plano", fg(colDim), end-at)
	}
	topic := c.Topic
	if topic == "" {
		topic = noData
	}
	g.text(at+2, y, topic, fg(colDim), end-at-2)
}

func (m *model) drawOverview(g *grid, x, w, h int) {
	// The activity is anchored at the bottom, and gives way in a low window.
	n := min(len(m.activity), recent, max(0, (h-4)/4))
	bottom := h - 1 - n - 1 // the line of its title
	g.text(x+1, bottom, "ATIVIDADE RECENTE", bold(colText), w-1)
	for i := range n {
		e, y := m.activity[len(m.activity)-1-i], bottom+1+i
		kind := provider.Kind(e.Kind)
		g.text(x+2, y, time.UnixMilli(e.At).Format("15:04"), fg(colDim), 5)
		g.text(x+9, y, provider.Symbol(kind), bold(providerColor(kind)), 1)
		g.text(x+11, y, e.Project+": "+e.What, fg(colText), w-12)
	}

	const top = 3
	room := bottom - 1 - top
	if room < 1 {
		return
	}
	lines := m.overviewLines(g, x, w)
	at := slices.IndexFunc(lines, func(l line) bool { return l.mark == m.row })
	// What follows the chosen line and cannot be chosen, such as its tasks, goes
	// with it.
	last := at
	for at >= 0 && last+1 < len(lines) && lines[last+1].mark == (mark{}) {
		last++
	}
	drawLines(g, lines, follow(at, last, len(lines), room), at, x, top, w, room)
}

// follow is the first line in view that keeps the chosen one, at, to last,
// above the line that may tell what is below.
func follow(at, last, n, room int) int {
	return max(0, min(last-room+2, at-1, n-room))
}

// drawLines draws the lines from first that fit in room rows, telling what is
// above and below, but never over the chosen one.
func drawLines(g *grid, lines []line, first, at, x, top, w, room int) {
	for i := first; i < min(len(lines), first+room); i++ {
		y := top + i - first
		switch {
		case i != at && i == first && first > 0:
			g.text(x+2, y, "↑ mais acima", bold(colAmber), w-2)
		case i != at && i == first+room-1 && i < len(lines)-1:
			g.text(x+2, y, "↓ mais abaixo", bold(colAmber), w-2)
		case lines[i].draw != nil:
			lines[i].draw(y)
		}
	}
}
