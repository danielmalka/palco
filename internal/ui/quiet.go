package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Two things keep a keystroke from going where it was not meant to. The key
// that closed a dialog or a form is ignored while it keeps repeating. And after
// a change the owner did not ask for, keys, pastes and clicks on the program are
// ignored for a fixed moment. ctrl+c and the prefix always go through.
const (
	quiet = 300 * time.Millisecond
	// repeatDelay is how long a held key may take to start repeating, and
	// repeatGap how far apart the repeats then come.
	repeatDelay = time.Second
	repeatGap   = 150 * time.Millisecond
)

var now = time.Now

func (m *model) holding() bool { return now().Before(m.quietUntil) }

// waitFor ignores code until it stops repeating.
func (m *model) waitFor(code rune) { m.quietKey, m.keyUntil = code, now().Add(repeatDelay) }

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

// unasked runs what an event of the connection does, and starts the pause if it
// changed what the keys would act on. Another session being shown matters only
// where the program is, or came to be, in front: what is typed in a screen of
// Palco is not meant for it.
func (m *model) unasked(do func() tea.Cmd) tea.Cmd {
	sel, screen, back, front := m.sel, m.screen, m.backID, m.onCLI()
	cmd := do()
	moved := sel != "" && m.sel != sel || screen == screenNew && m.screen != screen
	if moved && (front || m.onCLI()) ||
		m.screen == screenBack && back != "" && m.backID != back {
		m.quietUntil = now().Add(quiet)
	}
	return cmd
}

// leave goes back from a screen of Palco to the session.
func (m *model) leave() {
	m.screen, m.asked, m.closed = screenSession, nil, true
}
