package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// Two things keep a keystroke from going where it was not meant to. The key
// that closed a dialog or a form is ignored while it keeps repeating. And after
// a change the owner did not ask for, keys, pastes and clicks on the program are
// ignored for a fixed moment. ctrl+c and the prefix always go through.
const (
	// What is typed for a session that is coming back is kept up to maxQueued
	// keys, and for queueFor.
	maxQueued = 256
	queueFor  = time.Second
	quiet     = 300 * time.Millisecond
	// repeatDelay is how long a held key may take to start repeating, and
	// repeatGap how far apart the repeats then come.
	repeatDelay = time.Second
	repeatGap   = 150 * time.Millisecond
)

var now = time.Now

func (m *model) holding() bool { return now().Before(m.quietUntil) }

// waitFor ignores code until it stops repeating.
func (m *model) waitFor(code rune) {
	m.quietKey, m.keyUntil, m.late.on = code, now().Add(repeatDelay), false
}

// The letter of a shortcut may also be the first one typed to the program, as
// the "j" of "json" after the prefix and "j". So it is not ignored at once: it
// is held for letterWait. Come again in that time, the key is held down and all
// of it is ignored; else it is given to the program, in its order. A digit or
// Enter may answer a question, and is ignored as above.
const letterWait = 150 * time.Millisecond

type late struct {
	on  bool     // the key waited for is a letter
	key *tea.Key // held back
	sel string   // for this session
	at  time.Time
	seq int // of the timer of the key held
}

// heldDue ends the wait of the key held.
type heldDue struct{ seq int }

// again handles the letter of the shortcut coming while it is waited for, and
// reports whether it did. A terminal that tells repeats needs no wait.
func (m *model) again(k tea.Key) (bool, tea.Cmd) {
	at := now()
	if !m.late.on || k.Code != m.quietKey || !at.Before(m.keyUntil) || m.prefix || m.isPrefix(k) {
		return false, nil
	}
	switch {
	case k.IsRepeat:
		m.keyUntil = at.Add(repeatGap)
	case m.tellsRepeats: // pressed again
		m.late.on, m.keyUntil = false, time.Time{}
		return false, nil
	case m.needsOwner(m.sel): // as a digit: it may answer the question
		return false, nil
	case m.late.key != nil && at.Sub(m.late.at) <= letterWait: // held down
		m.late.on, m.late.key, m.keyUntil = false, nil, at.Add(repeatGap)
	default:
		m.flush()
		m.late.key, m.late.sel, m.late.at = &k, m.sel, at
		m.late.seq++
		m.keyUntil = at.Add(letterWait)
		seq := m.late.seq
		return true, tea.Tick(letterWait, func(time.Time) tea.Msg { return heldDue{seq} })
	}
	return true, nil
}

// flush gives the program the key held, unless what is in front changed.
func (m *model) flush() {
	k := m.late.key
	m.late.key = nil
	if k != nil && m.sel == m.late.sel && m.onCLI() && !m.holding() && !m.needsOwner(m.sel) {
		m.input(keyMsg(*k))
	}
}

// due ends the wait: what was held was typed.
func (m *model) due(d heldDue) {
	if d.seq == m.late.seq && m.late.key != nil {
		m.flush()
		m.late.on, m.keyUntil = false, time.Time{}
	}
}

// drop reports that a key is to be ignored. Another key ends the wait for the
// repeats.
func (m *model) drop(code rune) bool {
	if at := now(); code == m.quietKey && at.Before(m.keyUntil) {
		m.keyUntil = at.Add(repeatGap)
		return true
	}
	m.keyUntil = time.Time{}
	return m.holding()
}

// doubleClick is how long after a click that opens a session another one is
// taken for its second: the default of Windows is 500 ms.
const doubleClick = 600 * time.Millisecond

// clicked opens a session by a click. What is typed after it passes.
func (m *model) clicked(open func()) {
	open()
	m.clickUntil = now().Add(doubleClick)
}

// pauseClicks ignores clicks on the program for at least d.
func (m *model) pauseClicks(d time.Duration) {
	if until := now().Add(d); until.After(m.clickUntil) {
		m.clickUntil = until
	}
}

// await asks for the session of id to come back from the background. What is
// typed meanwhile is for it, unless it waits for the owner.
func (m *model) await(id string) {
	if m.down {
		return
	}
	m.want, m.wantOn, m.queued = id, m.screen, nil
	m.queueUntil, m.shut = now().Add(queueFor), m.needsOwner(id)
	m.send(protocol.Msg{Type: protocol.TypeBackground, ID: id})
}

func (m *model) needsOwner(id string) bool {
	return slices.ContainsFunc(m.every(), func(c card) bool { return c.ID == id && c.needs() })
}

// awaiting reports that what is typed is for a session on its way: the owner is
// still where he asked for it.
func (m *model) awaiting() bool {
	return m.want != "" && m.screen == m.wantOn && m.confirm == nil && !m.help
}

// keep queues printable text. Anything else may answer what the owner has not
// seen yet: it is dropped, and so is all that comes after it.
func (m *model) keep(k tea.Key) {
	m.shut = m.shut || k.Text == "" || k.Mod&^(locks|tea.ModShift) != 0 ||
		strings.ContainsFunc(k.Text, func(r rune) bool { return !unicode.IsPrint(r) })
	if !m.shut && len(m.queued) < maxQueued {
		m.queued = append(m.queued, keyMsg(k))
	}
}

// arrive puts in front the session asked for, and gives it what was typed.
func (m *model) arrive() {
	typed := m.queued
	// Too late, he went another way, or a "y" would now approve something.
	if !m.awaiting() || !now().Before(m.queueUntil) || m.needsOwner(m.want) {
		typed = nil
	}
	if m.screen == screenApproval {
		m.quietUntil = now().Add(quiet) // it was asked for from there
	}
	if m.screen == screenOverview || m.screen == screenApproval {
		m.screen = screenSession
	}
	// A click aimed at what was there before does not reach it.
	m.pauseClicks(quiet)
	m.choose(m.want)
	m.reveal()
	m.want, m.queued, m.arrived = "", nil, true
	for _, msg := range typed {
		m.input(msg)
	}
}

// unasked runs what an event of the connection does, and starts the pause if it
// changed what the keys would act on. Another session being shown matters only
// where the program is, or came to be, in front: what is typed in a screen of
// Palco is not meant for it.
func (m *model) unasked(do func() tea.Cmd) tea.Cmd {
	sel, screen, back, front, picked := m.sel, m.screen, m.backID, m.onCLI(), m.row.id
	area := m.views()[0].area
	m.arrived = false
	// The session of the command line is the first one, and was asked for.
	first := sel == "" && m.open != nil
	cmd := do()
	m.pickFollow()
	moved := !first && m.sel != sel || screen == screenNew && m.screen != screen
	// A session the owner asked for is not a change he did not ask for.
	if !m.arrived && (moved && (front || m.onCLI()) ||
		m.screen == screenBack && back != "" && m.backID != back ||
		m.screen == screenOverview && picked != "" && m.row.id != picked) {
		m.quietUntil = now().Add(quiet)
	}
	m.pauseIfMoved(area)
	return cmd
}

// pauseIfMoved pauses clicks when the focused area is no longer was: the pointer
// may be over something else now. Also under a screen of Palco, which may be left
// before the pause ends. Keys still go to the same session.
func (m *model) pauseIfMoved(was rect) {
	if m.views()[0].area != was {
		m.pauseClicks(quiet)
	}
}

// leave goes back from a screen of Palco to the session.
func (m *model) leave() {
	m.screen, m.closed = screenSession, true
}
