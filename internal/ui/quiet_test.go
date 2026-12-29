package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// Outside these tests of the pause, every event comes long after the one before.
var ticks = time.Unix(0, 0)

func stepping() time.Time { ticks = ticks.Add(time.Minute); return ticks }

func init() { now = stepping }

// clock is a time the test moves by hand.
func clock(t *testing.T) func(time.Duration) {
	at := time.Unix(1000, 0)
	now = func() time.Time { return at }
	t.Cleanup(func() { now = stepping })
	return func(d time.Duration) { at = at.Add(d) }
}

const ms = time.Millisecond

var errGone = errors.New("gone")

// sentAfter is what an Enter, a paste and a click on the program's area send.
func sentAfter(m *model, f *fake) []protocol.Msg {
	f.take()
	press(m, tea.KeyEnter, 0)
	m.Update(tea.PasteMsg{Content: "x"})
	m.Update(tea.MouseClickMsg{X: 60, Y: 30, Button: tea.MouseLeft})
	return f.take()
}

// An Enter meant for the dialog of a session that ended reaches no other.
func TestEndedUnderTheDialog(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40, three...)
	click(m, 31, 9) // the × of "mid", with "new" shown
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "mid"})
	wants(t, m, "estudio-pipa já terminou.")
	pass(time.Second)
	f.take()
	press(m, tea.KeyEnter, 0)
	if m.confirm != nil || len(f.take()) != 0 {
		t.Fatal("the Enter went on")
	}
	pass(100 * ms)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 0 {
		t.Errorf("leaked: %+v", got)
	}
	pass(time.Second)
	if got := sentAfter(m, f); len(got) != 3 {
		t.Errorf("after the pause: %+v", got)
	}
}

// A held Enter stops at the dialog it answered, through the repeat delay of the
// keyboard and for as long as it repeats.
func TestHeldEnter(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40, three...)
	prefixed(m, 'x')
	press(m, tea.KeyEnter, 0) // "Deixar em 2º plano"
	hidden := three[1]
	hidden.Background = true
	f.take()
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], three[2], hidden}})
	f.take()
	pass(500 * ms)
	for range 40 {
		press(m, tea.KeyEnter, 0)
		pass(40 * ms)
	}
	if got := f.take(); len(got) != 0 {
		t.Fatalf("leaked: %+v", got)
	}
	pass(quiet)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].ID != "mid" {
		t.Errorf("after the pause: %+v", got)
	}
}

// What is shown changing on its own drops what was on its way; asking for a
// session drops nothing.
func TestPauseOnUnaskedChange(t *testing.T) {
	clock(t)
	rest := []protocol.SessionInfo{three[0], three[2]}
	for name, change := range map[string]func(m *model){
		"gone from the list": func(m *model) { m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: rest}) },
		"gone while down": func(m *model) {
			m.Update(incoming{conn: m.conn, err: errGone})
			m.Update(reconnected{conn: m.conn, reply: protocol.Msg{Sessions: rest}})
		},
		"form opened": func(m *model) {
			m.screen, m.asked = screenNew, &protocol.Msg{Argv: []string{"sh"}}
			m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "z"})
		},
	} {
		m, f := window(t, 140, 40, three...)
		change(m)
		if got := sentAfter(m, f); len(got) != 0 {
			t.Errorf("%s: leaked %+v", name, got)
		}
	}
	for name, ask := range map[string]func(m *model){
		"card":   func(m *model) { click(m, 10, 10) },
		"number": func(m *model) { prefixed(m, '2') },
		"j":      func(m *model) { prefixed(m, 'j') },
		"k":      func(m *model) { prefixed(m, 'k') },
		"card over a pause": func(m *model) {
			prefixed(m, 'x')
			press(m, tea.KeyEscape, 0)
			click(m, 10, 10)
		},
	} {
		m, f := window(t, 140, 40, three...)
		ask(m)
		if got := sentAfter(m, f); len(got) != 3 {
			t.Errorf("%s: sent %+v", name, got)
		}
	}
	// The preview's session changing under the list too.
	m, f := window(t, 140, 40, three[0], background("b1", "/w/a"), background("b2", "/w/b"))
	prefixed(m, 'r')
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], background("b2", "/w/b")}})
	f.take()
	press(m, tea.KeyEnter, 0)
	if got := f.take(); slices.Contains(types(got), protocol.TypeBackground) {
		t.Errorf("took back another: %+v", got)
	}
}

// Two Enters on "Encerrar" of the background screen end nothing.
func TestEndFromBackgroundStartsOnCancel(t *testing.T) {
	m, f := window(t, 140, 40, three[0], background("b1", "/w/a"))
	prefixed(m, 'r')
	f.take()
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	wants(t, m, "❯ Cancelar ")
	press(m, tea.KeyEnter, 0)
	if got := f.take(); m.confirm != nil || len(got) != 0 {
		t.Fatalf("sent %+v", got)
	}
	press(m, tea.KeyEnter, 0) // the focus is back on the list
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeBackground {
		t.Errorf("sent %+v", got)
	}
}

// "outro comando" reads quotes as a shell does, and an open one is said.
func TestCommandWithQuotes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	m, f := window(t, 140, 40)
	m.dir = home
	m.openNew()
	m.form.kind = len(kinds) - 1
	m.form.command = `vim 'a b`
	press(m, tea.KeyEnter, 0)
	wants(t, m, "✗ aspas abertas")
	m.form.command = `vim 'a b' ~/x`
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || !slices.Equal(got[0].Argv, []string{"vim", "a b", home + "/x"}) {
		t.Errorf("sent %+v", got)
	}
}

// Boxes and columns are where the prototype has them.
func TestPrototypePlaces(t *testing.T) {
	m, _ := window(t, 140, 40, three[0], background("b1", "/w/a"))
	prefixed(m, '?')
	if row := rowsOf(m)[6]; !strings.Contains(row, "╭─ Atalhos ") {
		t.Errorf("help not on row 6: %q", row)
	}
	press(m, tea.KeyEscape, 0)
	prefixed(m, 'r')
	row := rowsOf(m)[5]
	// The right side starts at column 35 and is 105 wide.
	if column(t, row, "? sem dado") != 35+105-30 || column(t, row, "há 2 h") != 35+105-9 {
		t.Errorf("columns: %q", row)
	}
}

// What the owner closes holds the key that closed it, and nothing else.
func TestClosedByTheOwner(t *testing.T) {
	pass := clock(t)
	for name, closing := range map[string]func(m *model){
		"form":   func(m *model) { m.openNew(); press(m, tea.KeyEscape, 0) },
		"help":   func(m *model) { prefixed(m, '?'); press(m, tea.KeyEscape, 0) },
		"back":   func(m *model) { m.openBack(); press(m, tea.KeyEscape, 0) },
		"dialog": func(m *model) { prefixed(m, 'x'); press(m, tea.KeyEscape, 0) },
	} {
		m, f := window(t, 140, 40, three...)
		closing(m)
		f.take()
		pass(900 * ms) // the first repeat, then one each 40 ms
		for range 10 {
			press(m, tea.KeyEscape, 0)
			pass(40 * ms)
		}
		if got := f.take(); len(got) != 0 {
			t.Errorf("%s: leaked %+v", name, got)
		}
		pass(time.Second)
		closing(m)
		f.take()
		m.Update(tea.PasteMsg{Content: "x"})
		m.Update(tea.MouseClickMsg{X: 60, Y: 30, Button: tea.MouseLeft})
		if got := f.take(); len(got) != 2 {
			t.Errorf("%s: paste and click sent %+v", name, got)
		}
		// Typing at once, 30 ms apart, arrives whole, Esc included after it.
		for _, r := range "abcdefghijklmnopqrst" {
			press(m, r, 0)
			pass(30 * ms)
		}
		press(m, tea.KeyEscape, 0)
		if got := f.take(); len(got) != 21 {
			t.Errorf("%s: %d of 21 keys", name, len(got))
		}
		closing(m)
		f.take()
		pass(repeatDelay)
		press(m, tea.KeyEscape, 0)
		if got := f.take(); len(got) != 1 {
			t.Errorf("%s: a new press: %+v", name, got)
		}
	}
}

// After a change nobody asked for, 300 ms and no more; ctrl+c goes through.
func TestTypingAfterAChange(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40, three...)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], three[2]}})
	f.take()
	press(m, 'c', tea.ModCtrl)
	if got := f.take(); len(got) != 1 {
		t.Errorf("ctrl+c: %+v", got)
	}
	pass(100 * ms)
	press(m, 'l', 0)
	if got := f.take(); len(got) != 0 {
		t.Errorf("leaked %+v", got)
	}
	pass(250 * ms)
	for _, r := range "almno" {
		press(m, r, 0)
		pass(30 * ms)
	}
	if got := f.take(); len(got) != 5 {
		t.Errorf("%d of 5 keys", len(got))
	}
}

// A shown session that leaves while a screen of Palco is in front drops nothing
// of what is typed there.
func TestNoPauseAwayFromTheProgram(t *testing.T) {
	clock(t)
	rest := []protocol.SessionInfo{three[0], three[2]}
	for name, open := range map[string]func(m *model){
		"form": func(m *model) { m.openNew(); m.form.kind, m.form.field = len(kinds)-1, fieldCommand },
		"back": func(m *model) { m.openBack() },
	} {
		m, _ := window(t, 140, 40, three...)
		open(m)
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: rest})
		if m.sel == "new" || m.holding() {
			t.Errorf("%s: shown %s, holding %v", name, m.sel, m.holding())
		}
		m.Update(tea.PasteMsg{Content: "vim"})
		if name == "form" && !strings.Contains(m.form.command, "vim") {
			t.Errorf("the paste was dropped: %q", m.form.command)
		}
	}
}

// The Enter that sends the form is held too, the pause counted from the answer.
func TestHeldEnterOnTheForm(t *testing.T) {
	pass := clock(t)
	for _, first := range []time.Duration{500 * ms, 900 * ms} {
		m, f := window(t, 140, 40)
		m.dir = t.TempDir()
		m.openNew()
		press(m, tea.KeyEnter, 0)
		pass(50 * ms)
		m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "n"})
		f.take()
		pass(first - 50*ms)
		for range 20 {
			press(m, tea.KeyEnter, 0)
			pass(40 * ms)
		}
		if got := f.take(); len(got) != 0 {
			t.Fatalf("%v: leaked %+v", first, got)
		}
		press(m, 'a', 0)
		press(m, tea.KeyEnter, 0) // another key ended the wait
		if got := f.take(); len(got) != 2 || got[0].ID != "n" {
			t.Errorf("%v: after it: %+v", first, got)
		}
	}
}
