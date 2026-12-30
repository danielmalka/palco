package ui

import (
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

const (
	paneCols = 60 // the least of each pane side by side
	paneRows = 5  // the least of each pane for both to show
	// The percent of the first pane, as made and as accepted when kept.
	evenShare, minShare, maxShare = 50, 20, 80
	shareStep                     = 5 // by key

	msgOneSize = "o processo em segundo plano é antigo: encerre as sessões uma vez para dividir a tela"
	msgTwo     = "o limite é de dois painéis"
)

// split is the screen divided between two sessions, ids in the order drawn: left
// or top first. The zero value is no division. The focused one is model.sel,
// always one of the two.
type split struct {
	ids     [2]string
	stacked bool // one above the other, as asked
	share   int  // percent of the first
}

func (s split) on() bool { return s.ids[0] != "" }

func (s split) has(id string) bool { return s.on() && (s.ids[0] == id || s.ids[1] == id) }

func (s split) other(id string) string {
	if s.ids[0] == id {
		return s.ids[1]
	}
	return s.ids[0]
}

// first is the size of the first pane out of usable, which has the least for
// each.
func (s split) first(usable, least int) int {
	return min(max(usable*s.share/100, least), usable-least)
}

// kept is the division as the process keeps it for the next window.
type kept struct {
	V       int      `json:"v"`
	Stacked bool     `json:"stacked,omitempty"`
	IDs     []string `json:"ids"`
	Share   int      `json:"share"`
	Focus   int      `json:"focus"`
}

// layout is the text of the division, empty without one.
func (m *model) layout() string {
	if !m.split.on() {
		return ""
	}
	focus := max(0, slices.Index(m.split.ids[:], m.sel))
	data, _ := json.Marshal(kept{1, m.split.stacked, m.split.ids[:], m.split.share, focus})
	return string(data)
}

// restore takes a kept division. The text is not trusted: what is not one of
// ours is no division. A session of it that is gone is dropped by list.
func (m *model) restore(text string) {
	var k kept
	if json.Unmarshal([]byte(text), &k) != nil || k.V != 1 || len(k.IDs) != 2 ||
		k.IDs[0] == "" || k.IDs[1] == "" || k.IDs[0] == k.IDs[1] ||
		k.Share < minShare || k.Share > maxShare || k.Focus < 0 || k.Focus > 1 {
		return
	}
	m.split = split{ids: [2]string{k.IDs[0], k.IDs[1]}, stacked: k.Stacked, share: k.Share}
	m.sel = k.IDs[k.Focus]
}

// fitsAside reports that two panes go side by side with a sidebar of that width.
func (m *model) fitsAside(side int) bool { return (m.width-side-2)/2 >= paneCols }

// narrowFor reports that the sidebar is a rail of icons with the division s: also
// when only that makes the panes fit side by side.
func (m *model) narrowFor(s split) bool {
	return m.width < narrowBelow ||
		s.on() && !s.stacked && !m.fitsAside(sideWidth) && m.fitsAside(railWidth)
}

type rect struct{ x, y, w, h int }

// view is a pane as drawn: the area of its program, and the line of its header
// from head.x, head.w wide.
type view struct {
	id         string
	area, head rect
}

// viewsOf are the panes drawn with the division s and the focus on id, the
// focused one first. Drawing, cursor, mouse and every size sent come from here.
func (m *model) viewsOf(s split, id string) []view {
	side := sideWidth
	if m.narrowFor(s) {
		side = railWidth
	}
	x := side + 1
	w := max(1, min(m.width-x, maxSide))
	h := max(1, min(m.height-areaTop-1, maxSide))
	whole := view{id, rect{x, areaTop, w, h}, rect{x, 2, max(0, m.width-x), 1}}
	if !s.on() {
		return []view{whole}
	}
	views := [2]view{}
	if !s.stacked && m.fitsAside(side) {
		if h < paneRows {
			return []view{whole}
		}
		usable := min(m.width-x, maxSide) - 1 // the divider
		first := s.first(usable, paneCols)
		for i, at := range [2]rect{{x, areaTop, first, h}, {x + first + 1, areaTop, usable - first, h}} {
			views[i] = view{s.ids[i], at, rect{at.x, 2, at.w, 1}}
		}
	} else {
		usable := h - 1 // the header of the one below
		if usable < 2*paneRows {
			return []view{whole}
		}
		first := s.first(usable, paneRows)
		views[0] = view{s.ids[0], rect{x, areaTop, w, first}, whole.head}
		views[1] = view{s.ids[1], rect{x, areaTop + first + 1, w, usable - first}, rect{x, areaTop + first, w, 1}}
	}
	if views[1].id == id {
		views[0], views[1] = views[1], views[0]
	}
	return views[:]
}

func (m *model) views() []view { return m.viewsOf(m.split, m.sel) }

// area is the size of the focused program.
func (m *model) area() (cols, rows int) {
	a := m.views()[0].area
	return a.w, a.h
}

func (m *model) card(id string) *card {
	if i := m.index(id); i >= 0 {
		return &m.cards[i]
	}
	return nil
}

// show asks for the frames of the sessions in view, at the current sizes and
// colors. An ended one is not asked for: the process no longer has it.
func (m *model) show() {
	if m.sel == "" {
		return
	}
	var panes []protocol.Pane
	for _, v := range m.views() {
		if c := m.card(v.id); c == nil || !c.exited {
			panes = append(panes, protocol.Pane{ID: v.id, Cols: v.area.w, Rows: v.area.h})
		}
	}
	if len(panes) == 0 {
		return
	}
	msg := protocol.Msg{Type: protocol.TypeShow, ID: panes[0].ID, Cols: panes[0].Cols, Rows: panes[0].Rows,
		Layout: m.layout(), Fg: m.fg, Bg: m.bg}
	if len(panes) > 1 {
		msg.Beside = panes[1:]
	}
	m.send(msg)
}

// unpane takes id out of the division: the other one has the whole area.
func (m *model) unpane(id string) {
	if !m.split.has(id) {
		return
	}
	other := m.split.other(id)
	m.split = split{}
	if id == m.sel {
		m.choose(other)
		return
	}
	m.redivided()
}

// undivide ends the division and keeps both sessions, the focused one in view.
func (m *model) undivide() {
	m.split = split{}
	m.redivided()
}

// redivided follows a change of the division that keeps the focus.
func (m *model) redivided() {
	m.releaseHeld() // where it was
	m.reveal()      // the sidebar may have changed
	if m.attached {
		m.show()
	}
}

// room are the cells the two panes share along the division, and the least of
// each.
func room(views []view) (usable, least int) {
	a, b := views[0].area, views[1].area
	if a.y == b.y {
		return a.w + b.w, paneCols
	}
	return a.h + b.h, paneRows
}

// bounded keeps share within what is accepted and near what leaves each pane
// its least: split.first settles the cell the percent cannot say.
func bounded(share, usable, least int) int {
	return min(max(share, minShare, least*100/usable), maxShare, ((usable-least)*100+usable-1)/usable)
}

// grow gives the focused pane step percent more.
func (m *model) grow(step int) {
	views := m.views()
	if len(views) < 2 {
		return
	}
	if m.sel == m.split.ids[1] {
		step = -step
	}
	usable, least := room(views)
	// From what is drawn: the window may have shrunk since the share was set.
	share := bounded(bounded(m.split.share, usable, least)+step, usable, least)
	if share != m.split.share {
		m.split.share = share
		m.redivided()
	}
}

// Where the new pane goes, as offered.
var directions = []struct {
	name            string
	stacked, before bool
	arrow           rune
}{
	{"direita", false, false, tea.KeyRight},
	{"esquerda", false, true, tea.KeyLeft},
	{"em cima", true, true, tea.KeyUp},
	{"embaixo", true, false, tea.KeyDown},
}

// dividing is the choice of the direction, and then what the form is for.
type dividing struct {
	from            string // the session that stays
	focus           int    // in directions
	stacked, before bool
}

// with is the division that brings id beside from.
func (d *dividing) with(id string) split {
	s := split{ids: [2]string{d.from, id}, stacked: d.stacked, share: evenShare}
	if d.before {
		s.ids = [2]string{id, d.from}
	}
	return s
}

// divide asks for the direction. The button and the shortcut both come here.
func (m *model) divide() {
	switch {
	case m.current() == nil:
	case m.maxPanes < 2:
		m.notice = msgOneSize
	case m.split.on():
		m.notice = msgTwo
	default:
		m.releaseHeld()
		m.splitting = &dividing{from: m.sel}
		m.splitting.focus = m.offered()[0]
	}
}

// offered are the directions that fit the window.
func (m *model) offered() []int {
	if m.fitsAside(railWidth) {
		return []int{0, 1, 2, 3}
	}
	return []int{2, 3}
}

func (m *model) closeDivide() { m.splitting, m.closed = nil, true }

// direct takes the direction and opens the form of what goes in the new pane,
// with the folder of the session that stays.
func (m *model) direct(i int) {
	d := m.splitting
	d.stacked, d.before = directions[i].stacked, directions[i].before
	m.closeDivide()
	c := m.card(d.from)
	if c == nil {
		return
	}
	m.openNew()
	m.form.split = d
	if dir := c.folder(); dir != "" {
		if !slices.Contains(m.form.dirs, dir) {
			m.form.dirs = append(m.form.dirs, dir)
		}
		m.form.dir = slices.Index(m.form.dirs, dir)
	}
}

func (m *model) divideKey(k tea.Key) {
	d, offered := m.splitting, m.offered()
	at := max(0, slices.Index(offered, d.focus))
	switch k.Code {
	case tea.KeyEscape:
		m.closeDivide()
	case tea.KeyEnter:
		m.direct(offered[at])
	case tea.KeyTab:
		d.focus = offered[(at+1)%len(offered)]
	default:
		if i := slices.IndexFunc(offered, func(i int) bool { return directions[i].arrow == k.Code }); i >= 0 {
			d.focus = offered[i]
		}
	}
}

func (m *model) drawDivide(g *grid) {
	const width = 58
	x, y := g.overlay(width, 8, 8, "Dividir a tela", bold(colBlue))
	g.text(x+3, y+2, "Onde fica o painel novo?", fg(colText), width-6)
	at := x + 3
	for _, i := range m.offered() {
		st := uv.Style{Fg: colText, Bg: colSide, Attrs: uv.AttrBold}
		if i == m.splitting.focus {
			st.Fg, st.Bg = colBase, colBlue
			g.text(at-1, y+4, "❯", bold(colBlue), 1) // a mark besides the color
		}
		at = g.button(at, y+4, directions[i].name, st, func() { m.direct(i) }) + 1
	}
	g.text(x+3, y+6, "setas escolhem · Enter confirma · Esc cancela", fg(colDim), width-6)
}

// bring puts the session of id in the pane the form is for, and reports whether
// it goes on to be shown. The same one twice is refused: a terminal has one size.
func (m *model) bring(id string) bool {
	d := m.form.split
	if id == d.from {
		m.form.fail = "essa sessão já está na tela: escolha outra"
		return false
	}
	if m.asked != nil {
		m.send(protocol.Msg{Type: protocol.TypeCancel})
	}
	m.part(d, id)
	return true
}

// part divides the screen with id, when the session that stays is still in front.
func (m *model) part(d *dividing, id string) {
	if d != nil && m.sel == d.from && !m.split.on() {
		m.releaseHeld() // where it was
		m.split = d.with(id)
	}
}

// headers draws the header of each pane, and the lines between them. end is where
// the button of line 2 starts.
func (m *model) headers(g *grid, views []view, w, h, end int) {
	for _, v := range views {
		c := m.card(v.id)
		if c == nil {
			continue
		}
		to := v.head.x + v.head.w
		if v.head.y == 2 {
			to = min(to, end)
		} else {
			g.text(v.head.x, v.head.y, strings.Repeat("─", v.head.w), fg(colDim), v.head.w)
		}
		name := bold(colText)
		// A sign besides the color tells which pane has the focus.
		if len(views) == 2 && v.id == m.sel {
			name = bold(colBlue)
			g.text(v.head.x, v.head.y, "❯", name, 1)
		}
		m.header(g, c, name, v.head.x+1, v.head.y, to)
	}
	if len(views) == 2 && views[0].area.y == views[1].area.y {
		x := max(views[0].area.x, views[1].area.x) - 1
		for y := 2; y < h-1; y++ {
			g.text(x, y, "│", fg(colDim), 1)
		}
	}
}

// compose is line y of the window with the programs as they came, beside the
// chrome. A frame of a larger size may still be the last one, and a line shorter
// than its pane is completed when something follows it.
func (m *model) compose(g *grid, views []view, y, w int) string {
	if len(views) == 2 && views[0].area.x > views[1].area.x {
		views = []view{views[1], views[0]}
	}
	var line strings.Builder
	at := 0
	for _, v := range views {
		a := v.area
		if y < a.y || y >= a.y+a.h || a.x >= w {
			continue
		}
		var text string
		if c := m.card(v.id); c != nil && y-a.y < len(c.frame.Lines) {
			text = c.frame.Lines[y-a.y]
		}
		text = m.highlight(v.id, y-a.y, text) // before it is measured: it fills the area
		room := min(a.w, w-a.x)
		if ansi.StringWidth(text) > room {
			text = ansi.Truncate(text, room, "")
		}
		line.WriteString(g.span(y, at, a.x))
		line.WriteString(text)
		at = a.x + room
		if at < w {
			line.WriteString(strings.Repeat(" ", max(0, room-ansi.StringWidth(text))))
		}
	}
	if at < w {
		line.WriteString(g.span(y, at, w))
	}
	return line.String()
}
