package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

func (m *model) lines(id string, lines ...string) {
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: id, Frame: &terminal.Frame{Lines: lines}})
}

// drag goes from the cell a to the cell b of the window, and returns what the
// release copied, empty for nothing.
func drag(m *model, a, b cell) string {
	m.Update(tea.MouseClickMsg{X: a.x, Y: a.y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: b.x, Y: b.y, Button: tea.MouseLeft})
	_, cmd := m.Update(tea.MouseReleaseMsg{X: b.x, Y: b.y, Button: tea.MouseLeft})
	return copied(cmd)
}

func copied(cmd tea.Cmd) string {
	if cmd == nil {
		return ""
	}
	return fmt.Sprint(cmd()) // the message of SetClipboard is a string
}

func TestDragCopies(t *testing.T) {
	m, f := shown(t)
	a := m.views()[0].area
	m.lines("S", "\x1b[31mprimeira linha\x1b[0m   ", "ação 世界 fim      ", "última")
	f.take()
	// Backwards, from the second half of a wide character to the middle of a line.
	if got := drag(m, cell{a.x + 6, a.y + 1}, cell{a.x + 9, a.y}); got != "linha\nação 世" {
		t.Errorf("copied %q", got)
	}
	if m.notice != msgCopied || len(f.sent) != 0 {
		t.Errorf("notice %q, sent %+v", m.notice, f.sent)
	}
	// Past the edges it stays in the pane, without spaces or newlines at the end.
	if got := drag(m, cell{a.x, a.y}, cell{0, m.height - 1}); got != "primeira linha\nação 世界 fim\núltima" {
		t.Errorf("copied %q", got)
	}
	m.notice = ""
	if got := drag(m, cell{a.x, a.y + 5}, cell{a.x + 3, a.y + 6}); got != "" || m.notice != "" {
		t.Errorf("blanks copied %q", got)
	}
}

func TestSelectionIsDrawn(t *testing.T) {
	m, _ := shown(t)
	a := m.views()[0].area
	m.lines("S", "abcdef")
	m.Update(tea.MouseClickMsg{X: a.x + 1, Y: a.y, Button: tea.MouseLeft})
	if strings.Contains(m.View().Content, "\x1b[7m") {
		t.Error("drawn before the drag")
	}
	m.Update(tea.MouseMotionMsg{X: a.x + 3, Y: a.y, Button: tea.MouseLeft})
	if got := m.View().Content; !strings.Contains(got, "a\x1b[7mbcd\x1b[m") {
		t.Errorf("not drawn: %q", got)
	}
	m.Update(tea.MouseReleaseMsg{X: a.x + 3, Y: a.y, Button: tea.MouseLeft})
	if strings.Contains(m.View().Content, "\x1b[7m") {
		t.Error("still drawn")
	}
}

// A pause, another screen or a lost release end the selection: nothing is copied
// nor clicked.
func TestSelectionIsDropped(t *testing.T) {
	for name, do := range map[string]func(m *model){
		"pause":  func(m *model) { m.pauseClicks(quiet) },
		"quiet":  func(m *model) { m.quietUntil = now().Add(quiet) },
		"help":   func(m *model) { shortcut(m, '?') },
		"lost":   func(m *model) { m.Update(tea.MouseMotionMsg{X: 50, Y: 6}) },
		"resize": func(m *model) { m.Update(tea.WindowSizeMsg{Width: 90, Height: 20}) },
	} {
		for _, to := range []int{41, 45} {
			clock(t) // a pause must not run out by itself
			m, f := shown(t)
			m.lines("S", "a", "b", "abcdefghijklmnop")
			m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: tea.MouseLeft})
			do(m)
			f.take()
			m.Update(tea.MouseMotionMsg{X: to, Y: 6, Button: tea.MouseLeft})
			_, cmd := m.Update(tea.MouseReleaseMsg{X: to, Y: 6, Button: tea.MouseLeft})
			for _, msg := range f.take() {
				if msg.Mouse != nil {
					t.Errorf("%s: sent %+v", name, *msg.Mouse)
				}
			}
			if got := copied(cmd); got != "" {
				t.Errorf("%s: copied %q", name, got)
			}
		}
	}
}

func TestSelectionStaysInItsPane(t *testing.T) {
	m, f := pair(t, 160, 30, right)
	at := func(id string) rect {
		for _, v := range m.views() {
			if v.id == id {
				return v.area
			}
		}
		t.Fatalf("%s not in view", id)
		return rect{}
	}
	m.lines("S", "left")
	m.lines("T", "right")
	m.clickUntil = now().Add(-1)
	f.take()
	// Started on the pane out of focus: it takes the focus and the drag copies.
	s := at("S")
	if got := drag(m, cell{s.x, s.y}, cell{m.width - 1, s.y}); got != "left" || m.sel != "S" {
		t.Errorf("copied %q, focus %s", got, m.sel)
	}
	for _, msg := range f.take() {
		if msg.Mouse != nil {
			t.Errorf("sent %+v", *msg.Mouse)
		}
	}
}

// A click without a drag reaches the program whole, on the release.
func TestClickGoesOnRelease(t *testing.T) {
	m, f := shown(t)
	f.take()
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: tea.MouseLeft, Mod: tea.ModAlt})
	if len(f.sent) != 0 {
		t.Fatalf("sent on press: %+v", f.sent)
	}
	_, cmd := m.Update(tea.MouseReleaseMsg{X: 41, Y: 6, Button: tea.MouseLeft})
	got := f.take()
	want := terminal.Mouse{Kind: terminal.MousePress, Button: int(tea.MouseLeft), X: 6, Y: 2, Mod: int(tea.ModAlt)}
	if len(got) != 2 || *got[0].Mouse != want || got[1].Mouse.Kind != terminal.MouseRelease || cmd != nil {
		t.Errorf("sent %+v", got)
	}
}
