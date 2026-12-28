package ui

import (
	"cmp"
	"math"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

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
	m.screen, m.asked, m.want = screenSession, nil, ""
	m.quietUntil, m.keyUntil, m.clickUntil = time.Time{}, time.Time{}, time.Time{} // asked for: nothing to drop
	m.choose(id)
	m.reveal() // also when it was shown already and the wheel took it away
}

// choose shows the session of id.
func (m *model) choose(id string) {
	if id == m.sel {
		return
	}
	m.releaseHeld() // to the one being left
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
		if id == m.sel {
			m.choose(m.neighbor(i))
		}
	}
}

// command is the key after the prefix.
func (m *model) command(k tea.Key) tea.Cmd {
	if k.Code == '?' || k.Text == "?" {
		m.help = !m.help && m.confirm == nil
		return nil
	}
	if k.Mod&^locks != 0 {
		return nil
	}
	if k.Code == 'q' {
		return tea.Quit
	}
	if m.confirm != nil {
		return nil // the dialog is answered first
	}
	i := m.index(m.sel)
	switch {
	case k.Code == 'n':
		m.help = false
		m.openNew()
	case k.Code == 'r':
		m.help = false
		m.openBack()
	case k.Code == 'g':
		m.help = false
		m.openOverview()
	case k.Code == 'x' && m.screen == screenBack:
		m.endBack()
	case k.Code == 'x' && m.screen == screenSession:
		m.help = false
		m.closeCard(m.sel)
	case k.Code >= '1' && k.Code <= '9':
		if n := int(k.Code - '1'); n < len(m.cards) {
			m.help = false
			m.visit(m.cards[n].ID)
		}
	case (k.Code == 'j' || k.Code == 'k') && len(m.cards) > 0:
		d := 1
		if k.Code == 'k' {
			d = len(m.cards) - 1
		}
		m.help = false
		m.visit(m.cards[(i+d)%len(m.cards)].ID)
	}
	return nil
}
