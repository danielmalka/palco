package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

func reporting(id, program, state string, busy bool) protocol.SessionInfo {
	s := info(id, program, "/w/"+id, 10)
	s.State, s.Busy = state, busy
	return s
}

// side is the sidebar of the window.
func side(m *model) string {
	rows := rowsOf(m)
	for i := range rows {
		rows[i] = ansi.Truncate(rows[i], m.side(), "")
	}
	return strings.Join(rows, "\n")
}

func TestStateOnTheCard(t *testing.T) {
	m, _ := window(t, 140, 40, reporting("a", "claude", "", false))
	for state, want := range map[string]string{
		"": "? sem dado", "working": "⠿ trabalhando", "idle": "○ ocioso", "done": "✓ terminou",
		"error": "✗ erro", "blocked": "! PRECISA DE VOCÊ",
	} {
		s := reporting("a", "claude", state, false)
		s.Topic = "topic of " + state
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{s}})
		if got := side(m); !strings.Contains(got, want) || !strings.Contains(got, s.Topic) {
			t.Errorf("%q: no %q in\n%s", state, want, got)
		}
	}
	// A program that left says how it left, whatever it had reported.
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{reporting("a", "claude", "blocked", true)}})
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "a"})
	if got := side(m); !strings.Contains(got, "✓ terminou") || strings.Contains(got, "PRECISA") || m.someoneNeeds() {
		t.Errorf("exited:\n%s", got)
	}
}

func TestCardThatNeedsTheOwner(t *testing.T) {
	// The second card is not the shown one.
	other := reporting("z", "codex", "blocked", true)
	other.Started = 1
	for _, c := range []struct{ w, h, x, y, mark int }{{140, 40, 2, 12, 2}, {80, 24, 3, 5, 3}} {
		m, _ := window(t, c.w, c.h, reporting("a", "claude", "idle", false))
		if m.blinking {
			t.Fatal("a timer with nothing to blink")
		}
		cmd := m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{
			reporting("a", "claude", "idle", false), other}})
		if cmd == nil || !m.blinking {
			t.Fatal("no timer")
		}
		if c.w >= narrowBelow {
			c.y = 2 + 6 + 4 // under the first card: the state line of the second
		}
		on := cellAt(m, c.mark, c.y)
		if on.Style.Bg != colAlert || on.Style.Fg != colAmber || on.Content != "!" {
			t.Errorf("%dx%d: %+v\n%s", c.w, c.h, on, side(m))
		}
		m.Update(blink{})
		if off := cellAt(m, c.mark, c.y); off.Style.Fg != colFaded || off.Content != "!" || !m.blinking {
			t.Errorf("off: %+v", off)
		}
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{reporting("a", "claude", "idle", false)}})
		m.Update(blink{})
		if m.blinking || m.faded {
			t.Error("the timer went on")
		}
	}
}

func TestClosingACalmSession(t *testing.T) {
	for _, c := range []struct {
		state string
		busy  bool
		asks  bool
	}{
		{"idle", false, false}, {"done", false, false},
		{"idle", true, true}, {"done", true, true}, {"working", true, true},
		{"blocked", true, true}, {"error", false, true}, {"", false, true},
	} {
		for _, back := range []bool{false, true} {
			s := reporting("a", "claude", c.state, c.busy)
			s.Background = back
			m, f := window(t, 140, 40, s)
			if back {
				prefixed(m, 'r')
				f.take()
			}
			prefixed(m, 'x')
			got := f.take()
			closed := len(got) == 1 && got[0].Type == protocol.TypeClose && got[0].ID == "a"
			if closed == c.asks || (m.confirm != nil) != c.asks {
				t.Errorf("%+v background=%v: sent %+v, asking %v", c, back, got, m.confirm != nil)
			}
			if !c.asks && !back {
				m.from(protocol.Msg{Type: protocol.TypeExited, ID: "a", Code: 129})
				if len(m.cards) != 0 {
					t.Error("the closed card stayed")
				}
			}
		}
	}
}

// The dialog asked about a busy session stays when the session ends, calm or
// not, instead of closing on its own.
func TestDialogSurvivesACalmEnd(t *testing.T) {
	m, f := window(t, 140, 40, reporting("a", "claude", "working", true))
	prefixed(m, 'x')
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{reporting("a", "claude", "idle", false)}})
	f.take()
	if m.confirm == nil {
		t.Fatal("the dialog closed")
	}
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "a"})
	wants(t, m, "a já terminou.")
}

// Any output can fake a report, a file shown in a shell for one, and the "done"
// of Codex does not mean that nothing runs: only Claude Code is closed unasked.
func TestOtherProgramsAlwaysAsk(t *testing.T) {
	for _, program := range []string{"codex", "opencode", "bash", "vim"} {
		for _, state := range []string{"idle", "done"} {
			m, f := window(t, 140, 40, reporting("a", program, state, false))
			prefixed(m, 'x')
			if got := f.take(); m.confirm == nil || len(got) != 0 {
				t.Errorf("%s %s: sent %+v without asking", program, state, got)
			}
		}
	}
}

func TestREADMEExplainsTheStates(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"⠿ trabalhando", "! PRECISA DE VOCÊ", "○ ocioso", "✓ terminou", "✗ erro", "? sem dado",
		"Sessões abertas antes da atualização"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("README without %q", want)
		}
	}
}
