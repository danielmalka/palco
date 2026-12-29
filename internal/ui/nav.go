package ui

import (
	"cmp"
	"math"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/protocol"
)

func (m *model) index(id string) int {
	return slices.IndexFunc(m.cards, func(c card) bool { return c.ID == id })
}

// current is the card of the shown session, nil when there is none.
func (m *model) current() *card {
	if i := m.index(m.sel); i >= 0 {
		return &m.cards[i]
	}
	return nil
}

// ended reports that the shown session has ended.
func (m *model) ended() bool {
	c := m.current()
	return c != nil && c.exited
}

// neighbor is the card that takes the place of the one that was at i.
func (m *model) neighbor(i int) string {
	if len(m.cards) == 0 {
		return ""
	}
	return m.cards[max(0, min(i, len(m.cards)-1))].ID
}

// list takes the live sessions of the background process. Those in the
// background have no card, and an ended one stays, as only the screen knows it.
func (m *model) list(sessions []protocol.SessionInfo) {
	was := m.index(m.sel)
	var next, hidden []card
	for _, s := range sessions {
		c := card{SessionInfo: s}
		if s.Background {
			hidden = append(hidden, c)
			continue
		}
		if i := m.index(s.ID); i >= 0 {
			c = m.cards[i]
			c.SessionInfo = s
		}
		next = append(next, c)
	}
	for _, c := range m.cards {
		if c.exited && !listed(sessions, c.ID) {
			next = append(next, c)
		}
	}
	// Newest on top; the process lists from a map, so ties go by id.
	newest := func(a, b card) int {
		return cmp.Or(cmp.Compare(b.Started, a.Started), cmp.Compare(a.ID, b.ID))
	}
	slices.SortFunc(next, newest)
	slices.SortFunc(hidden, newest)
	m.cards, m.hidden = next, hidden
	m.backFollow()
	switch {
	case m.index(m.want) >= 0:
		m.arrive()
	case m.want != "" && !listed(sessions, m.want): // it will not come
		m.want = ""
	}
	// A pane whose card is gone leaves the division to the other one, without
	// bringing a neighbor in.
	for _, id := range m.split.ids {
		if m.split.on() && m.index(id) < 0 {
			m.unpane(id)
		}
	}
	if m.index(m.sel) >= 0 || m.open != nil && m.sel == "" {
		return
	}
	m.choose(m.neighbor(was))
}

func listed(sessions []protocol.SessionInfo, id string) bool {
	return slices.ContainsFunc(sessions, func(s protocol.SessionInfo) bool { return s.ID == id })
}

// opened shows the session this window asked for, ahead of the list that has it.
func (m *model) opened(id string, asked *protocol.Msg) {
	if m.index(id) < 0 {
		info := protocol.SessionInfo{ID: id, Dir: asked.Dir, Started: math.MaxInt64}
		if len(asked.Argv) > 0 {
			info.Program = asked.Argv[0]
		}
		m.cards = slices.Insert(m.cards, 0, card{SessionInfo: info})
	}
	m.choose(id)
}

// visit is the owner asking for a session: it comes to the front.
func (m *model) visit(id string) {
	// Asked on the form of a new pane, it is what goes there.
	if m.screen == screenNew && m.form.split != nil && !m.bring(id) {
		return
	}
	m.screen, m.want = screenSession, ""
	m.quietUntil, m.keyUntil, m.clickUntil = time.Time{}, time.Time{}, time.Time{} // asked for: nothing to drop
	m.choose(id)
	m.reveal() // also when it was shown already and the wheel took it away
}

// choose puts the session of id in front: with the screen divided and id out of
// view, in the focused pane.
func (m *model) choose(id string) {
	if id == m.sel {
		return
	}
	m.releaseHeld()                 // to the one being left
	at := cmp.Or(m.sel, m.openOver) // nothing is in front before the command opens
	if i := slices.Index(m.split.ids[:], at); m.split.on() && i >= 0 && id != "" && !m.split.has(id) {
		m.split.ids[i] = id
	}
	m.sel, m.notice = id, ""
	m.reveal()
	if m.attached {
		m.show()
	}
}

// closeCard removes an ended card, and asks what to do with a live one.
func (m *model) closeCard(id string) {
	i := m.index(id)
	switch {
	case i < 0:
	case !m.cards[i].exited:
		m.ask(id, false)
	default:
		m.cards = slices.Delete(m.cards, i, i+1)
		switch {
		case m.split.has(id):
			m.unpane(id)
		case id == m.sel:
			m.choose(m.neighbor(i))
		}
	}
}

// pressed reports that k is the key of the action. With caps lock the letter of
// the key counts; with shift, what it types.
func (m *model) pressed(k tea.Key, action string) bool {
	key, mod := m.set.Keys[action], k.Mod&^locks
	return k.Text == key && mod&^tea.ModShift == 0 || mod == 0 && string(k.Code) == key
}

// action is the one of k, empty when none. Leaving, the settings and the help
// come first: a repeated key never takes them away.
func (m *model) action(k tea.Key) string {
	for _, id := range []string{"sair", "config", "ajuda"} {
		if m.pressed(k, id) {
			return id
		}
	}
	for _, a := range config.Actions {
		if a.ID != "busca" && m.pressed(k, a.ID) {
			return a.ID
		}
	}
	return ""
}

// command is the key after the prefix.
func (m *model) command(k tea.Key) tea.Cmd {
	action := m.action(k)
	switch {
	case action == "ajuda":
		m.help = !m.help && m.confirm == nil && m.splitting == nil
		return nil
	case action == "sair":
		return tea.Quit
	case m.confirm != nil || m.splitting != nil:
		return nil // the dialog is answered first
	}
	open := map[string]func(){
		"geral": m.openOverview, "nova": m.openNew, "resgatar": m.openBack,
		"historico": m.openHistory, "config": m.openSettings,
	}
	if m.screen == screenSession {
		open["dividir"] = m.divide
		if m.split.on() {
			open["desfazer"] = m.undivide
			open["painel"] = func() { m.visit(m.split.other(m.sel)) }
			open["aumentar"] = func() { m.grow(shareStep) }
			open["diminuir"] = func() { m.grow(-shareStep) }
		}
	}
	i := m.index(m.sel)
	switch {
	case open[action] != nil:
		m.help = false
		open[action]()
	case action == "fechar" && m.screen == screenBack:
		m.endBack()
	case action == "fechar" && m.screen == screenSession:
		m.help = false
		m.closeCard(m.sel)
	case k.Code >= '1' && k.Code <= '9' && k.Mod&^locks == 0:
		if n := int(k.Code - '1'); n < len(m.cards) {
			m.help = false
			m.visit(m.cards[n].ID)
		}
	case (action == "proxima" || action == "anterior") && len(m.cards) > 0:
		d := 1
		if action == "anterior" {
			d = len(m.cards) - 1
		}
		m.help = false
		i = (i + d) % len(m.cards)
		// The one in the other pane is in view already.
		if m.split.has(m.sel) && m.cards[i].ID == m.split.other(m.sel) {
			i = (i + d) % len(m.cards)
		}
		m.visit(m.cards[i].ID)
	}
	return nil
}
