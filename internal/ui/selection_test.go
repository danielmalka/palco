package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

func TestHighlightKeepsTheOtherPane(t *testing.T) {
	m, _ := pair(t, 160, 30, right)
	m.lines("S", "left")
	m.lines("T", "right")
	clock(t)
	// Spaces at the end of a line are not seen.
	screen := func() string {
		rows := strings.Split(ansi.Strip(m.View().Content), "\n")
		for i := range rows {
			rows[i] = strings.TrimRight(rows[i], " ")
		}
		return strings.Join(rows, "\n")
	}
	for _, id := range []string{"S", "T"} {
		m.visit(id)
		m.clickUntil = now().Add(-1)
		a, before := m.views()[0].area, screen()
		m.mouse(terminal.MousePress, tea.Mouse{X: a.x, Y: a.y, Button: tea.MouseLeft})
		m.mouse(terminal.MouseMotion, tea.Mouse{X: a.x + 2, Y: a.y, Button: tea.MouseLeft})
		if got := screen(); got != before {
			t.Errorf("%s moved the screen:\n%s\nwas:\n%s", id, got, before)
		}
		m.marked = nil
	}
}

func TestHiddenTextIsNotCopied(t *testing.T) {
	for name, c := range map[string]struct{ line, want string }{
		"conceal":       {"a\x1b[8mrm\x1b[28mb", "a  b"},
		"same colors":   {"a\x1b[31;41mrm\x1b[0mb", "a  b"},
		"default bg":    {"a\x1b[38;2;12;12;12mrm\x1b[0mb", "a  b"},
		"default fg":    {"a\x1b[48;2;240;240;240mrm\x1b[0mb", "a  b"},
		"selectors":     {"a\U000E0100\U000E01EFb", "ab"},
		"stray tags":    {"a\U000E0072\U000E006Db", "ab"},
		"made up flag":  {"\U0001F3F4\U000E0072\U000E006D\U000E007Fb", "\U0001F3F4b"},
		"palette black": {"a\x1b[30mrm\x1b[0mb", "a  b"},
		"hint gray":     {"\x1b[90mdica\x1b[0m \x1b[38;2;78;78;78mhint\x1b[0m", "dica hint"},
		"stacked":       {"a\uFE00\uFE0F\uFE0Fb\u034Fc\u3164d", "abcd"},
		"blank space":   {"a\u00a0b\u2800c", "a b c"},
		"emoji":         {"\u2764\uFE0F \U0001F468\u200D\U0001F469 1\uFE0F\u20E3", "\u2764\uFE0F \U0001F468\u200D\U0001F469 1\uFE0F\u20E3"},
		"palette blue":  {"\x1b[34mdir\x1b[0m \x1b[38;5;4msub\x1b[0m \x1b[30;44mtab\x1b[0m", "dir sub tab"},
		"same palette":  {"a\x1b[34;44mrm\x1b[0mb", "a  b"},
		"selector run":  {"\u2502\uFE0F\uFE0E\uFE0Fa \u2764\uFE0F\u200D\U0001F525", "\u2502\uFE0Fa \u2764\uFE0F\u200D\U0001F525"},
		"flag of wales": {"\U0001F3F4\U000E0067\U000E0062\U000E0077\U000E006C\U000E0073\U000E007Fb", "\U0001F3F4\U000E0067\U000E0062\U000E0077\U000E006C\U000E0073\U000E007Fb"},
	} {
		m, _ := shown(t)
		m.fg, m.bg = "#f0f0f0", "#0c0c0c"
		a := m.views()[0].area
		m.lines("S", c.line)
		if got := drag(m, cell{a.x, a.y}, cell{a.x + 10, a.y}); got != c.want {
			t.Errorf("%s: copied %q, want %q", name, got, c.want)
		}
	}
}

func TestClickWhenTheSessionComesToNeedTheOwner(t *testing.T) {
	m, f := shown(t)
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: tea.MouseLeft})
	m.list([]protocol.SessionInfo{{ID: "S", Program: "claude", State: "blocked"}})
	if !m.needsOwner("S") {
		t.Fatal("does not need the owner")
	}
	f.take()
	m.Update(tea.MouseReleaseMsg{X: 41, Y: 6, Button: tea.MouseLeft})
	for _, msg := range f.take() {
		if msg.Mouse != nil {
			t.Errorf("sent %+v", *msg.Mouse)
		}
	}
}

func TestReleaseWithoutButtonCopiesWithOthersHeld(t *testing.T) {
	m, _ := shown(t)
	a := m.views()[0].area
	m.lines("S", "abc")
	m.Update(tea.MouseClickMsg{X: a.x, Y: a.y, Button: tea.MouseRight})
	m.Update(tea.MouseClickMsg{X: a.x, Y: a.y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: a.x + 1, Y: a.y, Button: tea.MouseLeft})
	_, cmd := m.Update(tea.MouseReleaseMsg{X: a.x + 1, Y: a.y})
	if got := copied(cmd); got != "ab" || m.held != 0 {
		t.Errorf("copied %q, held %d", got, m.held)
	}
}

func TestClickKeepsItsModifier(t *testing.T) {
	m, f := shown(t)
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: tea.MouseLeft, Mod: tea.ModAlt})
	m.Update(tea.MouseWheelMsg{X: 41, Y: 6, Button: tea.MouseWheelUp})
	f.take()
	m.Update(tea.MouseReleaseMsg{X: 41, Y: 6, Button: tea.MouseLeft})
	got := f.take()
	if len(got) != 2 || got[0].Mouse.Mod != int(tea.ModAlt) {
		t.Errorf("sent %+v", got)
	}
}

func TestUnseenEdges(t *testing.T) {
	for in, want := range map[string]string{"\U0001F600\u200D": "\U0001F600", "\u2800\uFE0F": " "} {
		if got := unseen(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
