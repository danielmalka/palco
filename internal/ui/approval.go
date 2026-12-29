package ui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/explain"
	"github.com/danielmalka/palco/internal/protocol"
)

// The screen of what a session asks to be approved. It shows and takes the
// owner to the session: nothing done here reaches the program.

// The tests replace them.
var (
	explainCommand = explain.Command
	explainDangers = explain.Dangers
)

type approval struct {
	id     string // of the session
	asked  int    // the revision asked for, -1 when to be asked
	loaded bool
	gone   bool // answered, or the session ended
	reqs   []shownRequest
	more   int // requests that wait and were not sent
	top    int // the first line of the body in view
	room   int // lines of the body in view, as last drawn
	// built is the body laid out, kept while neither it nor the width changes:
	// the largest request is too much to lay out at every drawing.
	built *body
}

type shownRequest struct {
	protocol.Request
	parts     []explain.Part
	separated bool
	dangers   []string
}

// find is the card of id, also one in the background.
func (m *model) find(id string) *card {
	for _, cards := range [][]card{m.cards, m.hidden} {
		if i := slices.IndexFunc(cards, func(c card) bool { return c.ID == id }); i >= 0 {
			return &cards[i]
		}
	}
	return nil
}

// openRow acts on a row of the overview: of one that waits and told what for, the
// screen of the approval; else the session.
func (m *model) openRow(k mark) {
	if c := m.find(k.id); k.alert && c != nil && c.needs() && c.Requests > 0 && !m.down {
		m.releaseHeld()
		m.screen, m.want, m.appr = screenApproval, "", approval{id: k.id, asked: -1}
		return
	}
	m.goTo(k.id)
}

// syncApproval keeps the screen true to the list: what was answered leaves it,
// and what changed is asked again.
func (m *model) syncApproval() {
	a := &m.appr
	switch c := m.find(a.id); {
	case m.screen != screenApproval:
	case m.down: // nothing of before is believed
		a.asked, a.loaded, a.reqs, a.built = -1, false, nil, nil
	case c == nil || !c.needs() || c.Requests == 0:
		if !a.gone {
			a.asked, a.gone, a.reqs, a.more, a.built = -1, true, nil, 0, nil
		}
	case c.Asked != a.asked:
		if a.gone {
			a.built = nil
		}
		a.asked, a.gone = c.Asked, false
		m.send(protocol.Msg{Type: protocol.TypeRequest, ID: a.id})
	}
}

// takeRequests shows the reply, if it is of the session on the screen.
func (m *model) takeRequests(msg protocol.Msg) {
	a := &m.appr
	if m.screen != screenApproval || msg.ID != a.id || a.gone {
		return
	}
	same := slices.EqualFunc(a.reqs, msg.Requests, func(s shownRequest, r protocol.Request) bool { return s.Key == r.Key && s.At == r.At })
	if !same {
		a.top = 0 // another one is in front
	}
	a.loaded, a.gone, a.reqs, a.more = true, len(msg.Requests) == 0 && msg.More == 0, nil, msg.More
	a.built = nil
	for _, r := range msg.Requests {
		s := shownRequest{Request: r}
		if r.Kind == protocol.RequestCommand {
			// Only what is whole and as written is explained.
			if !r.Cut && !r.Altered && !r.Raw {
				s.parts, s.separated = explainCommand(r.Command)
			}
			s.dangers = explainDangers(r.Command)
		}
		removed := 0
		for _, f := range r.Files {
			if f.Deleted {
				removed++
			}
		}
		removed = max(removed, r.Deletes) // some may have been cut out
		switch {
		case removed == 1:
			s.dangers = append(s.dangers, "apaga 1 arquivo")
		case removed > 1:
			s.dangers = append(s.dangers, fmt.Sprintf("apaga %d arquivos", removed))
		}
		a.reqs = append(a.reqs, s)
	}
}

// leaveApproval takes the owner to the session, where the question is. What is
// typed until it is there, and a moment after, is not for the program.
func (m *model) leaveApproval() {
	if m.find(m.appr.id) == nil {
		m.openOverview()
		return
	}
	m.goTo(m.appr.id)
	m.shut = true // nothing typed for one on its way is kept
	if m.screen == screenSession {
		m.quietUntil = now().Add(quiet)
	}
}

func (m *model) backToOverview() {
	m.screen, m.row = screenOverview, mark{m.appr.id, true}
}

func (m *model) approvalKey(k tea.Key) {
	page := max(1, m.appr.room-1)
	switch k.Code {
	case tea.KeyEscape:
		m.closed = true
		m.backToOverview()
	case tea.KeyEnter:
		m.closed = true // the repeats of this Enter are not for the program
		m.leaveApproval()
	case tea.KeyUp:
		m.approvalScroll(-1)
	case tea.KeyDown:
		m.approvalScroll(1)
	case tea.KeyPgUp:
		m.approvalScroll(-page)
	case tea.KeyPgDown:
		m.approvalScroll(page)
	case tea.KeyHome:
		m.appr.top = 0
	case tea.KeyEnd:
		m.appr.top = maxScrollLines
	}
}

// maxScrollLines is beyond any screen; drawing brings it back to the last one.
const maxScrollLines = 1 << 30

func (m *model) approvalScroll(d int) { m.appr.top = max(0, m.appr.top+d) }
