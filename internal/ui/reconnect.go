package ui

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// lost handles a dropped connection. A session being opened has no id to look
// for.
func (m *model) lost() tea.Cmd {
	_ = m.conn.Close()
	m.down = true
	m.want = "" // and what was typed for it goes too
	m.past.sending = ""
	if m.asked != nil {
		m.asked, m.form.fail = nil, "a conexão caiu antes de a sessão abrir"
	}
	if m.open != nil {
		m.err = errors.New("a conexão caiu antes de a sessão abrir")
		return tea.Quit
	}
	return retryLater()
}

// resume takes a new connection. It never opens a session. With the shown one
// gone and no card left to turn to, the screen ends.
func (m *model) resume(r reconnected) tea.Cmd {
	// Trying again would take the screen of the other version over and over.
	if version := (*protocol.VersionError)(nil); errors.As(r.err, &version) {
		m.err = version
		return tea.Quit
	}
	if r.err != nil {
		m.notice = r.err.Error()
		return retryLater()
	}
	c, was := m.current(), m.sel
	sessions := r.reply.Sessions
	gone := c != nil && !c.exited && !listed(sessions, was)
	if gone && len(sessions) == 0 &&
		!slices.ContainsFunc(m.cards, func(c card) bool { return c.exited }) {
		_ = r.conn.Close()
		m.err = errors.New(msgGone)
		return tea.Quit
	}
	m.conn, m.down, m.notice = r.conn, false, ""
	m.past = pastList{} // the list that follows has it, if there is any
	m.reopening = nil
	if m.confirm != nil && m.confirm.again != nil {
		m.closeConfirm()
	}
	// What the process before said of the history may not hold for this one.
	if m.screen == screenHistory {
		m.hist.entries = nil // asked again below
	}
	m.watched = ""
	if gone {
		m.held = 0 // there is nobody to release to
	}
	// The division of this window stands, unless the process now shows one only.
	if m.maxPanes = r.reply.Panes; m.maxPanes < 2 {
		m.split = split{}
	}
	m.list(sessions)
	if m.sel == was && m.attached {
		m.show() // list showed it otherwise
	}
	if gone {
		m.notice = msgGone
	}
	if m.screen == screenBack && m.backID != "" { // the preview asked for may be lost
		m.backID = ""
		m.backFollow()
	}
	m.releaseHeld()
	m.start()
	if m.screen == screenHistory {
		m.search()
	}
	return recv(m.conn)
}
