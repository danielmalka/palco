package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// typedTo is the text of the keys sent, and to which sessions.
func typedTo(msgs []protocol.Msg) (text, ids string) {
	for _, m := range msgs {
		if m.Type == protocol.TypeKey {
			text += string(m.Key.Code)
			if !strings.Contains(ids, m.ID) {
				ids += m.ID
			}
		}
	}
	return text, ids
}

func typeIn(m *model, pass func(time.Duration), s string) {
	for _, r := range s {
		pass(10 * ms)
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// The second click of a double one reaches no program, and what is typed after
// the first one passes at once.
func TestDoubleClickThatOpens(t *testing.T) {
	a, farol := reporting("a", "claude", "idle", false), needing("farol", "")
	for name, open := range map[string]func(*model){
		"overview": func(m *model) { pressAt(t, m, "ver ▶") },
		"background": func(m *model) {
			prefixed(m, 'r')
			pressAt(t, m, "Enter  retomar")
		},
	} {
		for _, back := range []bool{false, true} {
			if name == "background" && !back {
				continue
			}
			pass := clock(t)
			s := farol
			s.Background = back
			m, f := overview(t, 140, 40, a, s)
			pass(time.Second)
			open(m)
			list(m, a, farol)
			pass(450 * ms)
			f.take()
			click(m, 130, 20)
			m.Update(tea.MouseReleaseMsg{X: 130, Y: 20, Button: tea.MouseLeft})
			if got := f.take(); len(got) != 0 {
				t.Errorf("%s, background %v: the second click sent %+v", name, back, got)
			}
			typeIn(m, pass, "q")
			if text, ids := typedTo(f.take()); text != "q" || ids != "farol" {
				t.Errorf("%s, background %v: typed %q to %q", name, back, text, ids)
			}
			pass(200 * ms)
			click(m, 130, 20)
			if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeMouse {
				t.Errorf("%s, background %v: a later click sent %+v", name, back, got)
			}
		}
	}
}

// asks are the two ways of bringing farol back from the background.
var asks = map[string]func(*model){
	"overview": func(m *model) {
		if m.row.id != "farol" {
			press(m, tea.KeyDown, 0)
		}
		press(m, tea.KeyEnter, 0)
	},
	"background": func(m *model) {
		prefixed(m, 'r')
		press(m, tea.KeyEnter, 0)
	},
}

// asked is a window with a in front and farol asked for.
func asked(t *testing.T, pass func(time.Duration), ask func(*model), farol protocol.SessionInfo) (*model, *fake) {
	t.Helper()
	m, f := overview(t, 140, 40, reporting("a", "claude", "idle", false), away(farol))
	pass(time.Second)
	ask(m)
	f.take()
	return m, f
}

// sentTo is what reached the program: the keys typed, to whom, and anything
// else that is not the showing of a session.
func sentTo(f *fake) (text, ids string) {
	msgs := f.take()
	text, ids = typedTo(msgs)
	for _, m := range msgs {
		if m.Type != protocol.TypeKey && m.Type != protocol.TypeShow {
			text += " " + m.Type
		}
	}
	return text, ids
}

var (
	front = reporting("a", "claude", "idle", false)
	calm  = reporting("farol", "claude", "idle", false)
)

// Printable text typed while a session comes back reaches it, in order.
func TestTypingWhileASessionComesBack(t *testing.T) {
	for name, ask := range asks {
		pass := clock(t)
		m, f := asked(t, pass, ask, calm)
		typeIn(m, pass, "ab c")
		m.Update(tea.KeyPressMsg{Code: 'd', Text: "D", Mod: tea.ModShift})
		if text, ids := sentTo(f); text != "" {
			t.Errorf("%s: %q went to %q before the session was there", name, text, ids)
		}
		list(m, front, calm)
		if text, ids := sentTo(f); text != "ab cd" || ids != "farol" || m.sel != "farol" {
			t.Errorf("%s: typed %q to %q", name, text, ids)
		}
		typeIn(m, pass, "h")
		if text, _ := sentTo(f); text != "h" {
			t.Errorf("%s: after it came, typed %q", name, text)
		}

		m, f = asked(t, pass, ask, calm)
		for range maxQueued + 10 {
			m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		}
		list(m, front, calm)
		if text, _ := sentTo(f); len(text) != maxQueued {
			t.Errorf("%s: %d keys kept", name, len(text))
		}
	}
}

// Any other key may answer what the owner has not seen: it is dropped, and ends
// the queue.
func TestOnlyTextIsKept(t *testing.T) {
	key := func(code rune, mod tea.KeyMod) tea.Msg { return tea.KeyPressMsg{Code: code, Mod: mod} }
	others := map[string]tea.Msg{
		"enter": key(tea.KeyEnter, 0), "up": key(tea.KeyUp, 0), "down": key(tea.KeyDown, 0),
		"left": key(tea.KeyLeft, 0), "tab": key(tea.KeyTab, 0), "shift tab": key(tea.KeyTab, tea.ModShift),
		"backspace": key(tea.KeyBackspace, 0), "esc": key(tea.KeyEscape, 0), "ctrl+c": key('c', tea.ModCtrl),
		"alt": tea.KeyPressMsg{Code: 'y', Text: "y", Mod: tea.ModAlt}, "paste": tea.PasteMsg{Content: "y"},
	}
	for name, ask := range asks {
		for what, other := range others {
			pass := clock(t)
			m, f := asked(t, pass, ask, calm)
			typeIn(m, pass, "ab")
			m.Update(other)
			typeIn(m, pass, "cd")
			list(m, front, calm)
			if text, ids := sentTo(f); text != "ab" || ids != "farol" || m.sel != "farol" {
				t.Errorf("%s, %s: sent %q to %q", name, what, text, ids)
			}
		}
	}
}

// A session that waits for the owner takes nothing typed ahead: a "y" would
// approve.
func TestNothingAheadForASessionThatNeedsTheOwner(t *testing.T) {
	blocked := needing("farol", "")
	for name, ask := range asks {
		for when, states := range map[string][2]protocol.SessionInfo{
			"asked": {blocked, calm}, "arriving": {calm, blocked},
		} {
			pass := clock(t)
			m, f := asked(t, pass, ask, states[0])
			typeIn(m, pass, "1y")
			list(m, front, states[1])
			if text, ids := sentTo(f); text != "" || m.sel != "farol" {
				t.Errorf("%s, %s: sent %q to %q", name, when, text, ids)
			}
		}
	}
}

// The queue holds for a second, and nothing is left of it once the session is
// not coming.
func TestTheQueueDoesNotLast(t *testing.T) {
	for name, ask := range asks {
		pass := clock(t)
		m, f := asked(t, pass, ask, calm)
		typeIn(m, pass, "ab")
		pass(time.Second)
		typeIn(m, pass, "c")
		if text, ids := sentTo(f); text != "" {
			t.Errorf("%s: late, %q went to %q", name, text, ids)
		}
		list(m, front, calm)
		if text, ids := sentTo(f); text != "" || m.sel != "farol" {
			t.Errorf("%s: after a second, sent %q to %q", name, text, ids)
		}
		typeIn(m, pass, "d")
		if text, _ := sentTo(f); text != "d" {
			t.Errorf("%s: once on screen, typed %q", name, text)
		}

		for how, fail := range map[string]func(*model){
			"connection lost": func(m *model) { m.lost(); m.down = false },
			"error":           func(m *model) { m.from(protocol.Msg{Type: protocol.TypeError, ID: "farol", Text: "no"}) },
			"not listed":      func(m *model) { list(m, front) },
			"another session": func(m *model) { prefixed(m, '1') },
		} {
			m, f = asked(t, pass, ask, calm)
			typeIn(m, pass, "ab")
			fail(m)
			if m.want != "" {
				t.Errorf("%s, %s: still waiting", name, how)
			}
			f.take()
			list(m, front, calm)
			if text, ids := sentTo(f); text != "" || m.sel != "a" {
				t.Errorf("%s, %s: sent %q to %q, shown %s", name, how, text, ids, m.sel)
			}
		}

		// Another screen: the queue is not for it.
		m, f = asked(t, pass, ask, calm)
		typeIn(m, pass, "ab")
		prefixed(m, 'n')
		list(m, front, calm)
		if text, ids := sentTo(f); text != "" {
			t.Errorf("%s, another screen: %q went to %q", name, text, ids)
		}
	}
}

// With no connection nothing is asked, so nothing is waited for.
func TestAskedWithNoConnection(t *testing.T) {
	pass := clock(t)
	m, _ := overview(t, 140, 40, reporting("a", "claude", "idle", false), away(calm))
	pass(time.Second)
	m.down = true
	for _, ask := range asks {
		ask(m)
		if m.want != "" {
			t.Error("waiting with no connection")
		}
		m.screen = screenOverview
	}
}

// The ages on the overview and on the background move on by themselves, once a
// minute, and nothing runs for the other screens.
func TestAgesAreRedrawn(t *testing.T) {
	m, _ := overview(t, 140, 40, reporting("a", "claude", "idle", false))
	if m.screen != screenOverview || !m.ticking {
		t.Fatal("no timer on the overview")
	}
	if _, cmd := m.Update(minute{}); cmd == nil || !m.ticking {
		t.Error("the timer stopped on the overview")
	}
	press(m, tea.KeyEscape, 0)
	if _, cmd := m.Update(minute{}); cmd != nil || m.ticking {
		t.Error("the timer goes on over a session")
	}
	if cmd := prefixed(m, 'r'); cmd == nil || !m.ticking {
		t.Error("no timer on the background")
	}
}

// The chosen row stays with its session when the rows above it change.
func TestOverviewSelectionKept(t *testing.T) {
	a, b := needing("aurora", ""), needing("farol", "")
	b.Started--
	m, _ := overview(t, 140, 40, a, b)
	press(m, tea.KeyDown, 0)
	if m.row != (mark{"farol", true}) {
		t.Fatalf("chosen %+v", m.row)
	}
	// It no longer waits: its row is the one in the list of sessions.
	b.State = "working"
	list(m, a, b)
	if m.row != (mark{id: "farol"}) || !strings.Contains(chosen(m), "farol") {
		t.Errorf("chosen %+v, %q", m.row, chosen(m))
	}
}
