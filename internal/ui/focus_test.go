package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// beside is a screen of 160x40 with S left of T, the focus on T, and a clock
// past every pause.
func beside(t *testing.T) (*model, *fake, func(time.Duration)) {
	t.Helper()
	pass := clock(t)
	m, f := pair(t, 160, 40, right)
	pass(time.Minute)
	f.take()
	return m, f, pass
}

func mouse(m *model, msg tea.Msg) { m.Update(msg) }

// in is the middle of the pane of id.
func in(m *model, id string) (int, int) {
	for _, v := range m.views() {
		if v.id == id {
			return v.area.x + v.area.w/2, v.area.y + 3
		}
	}
	return -1, -1
}

func clickIn(m *model, id string) {
	x, y := in(m, id)
	tap(m, x, y)
}

// toPrograms is what was sent to a program: kind and session.
func toPrograms(msgs []protocol.Msg) (out []string) {
	for _, m := range msgs {
		switch m.Type {
		case protocol.TypeKey, protocol.TypePaste, protocol.TypeMouse:
			out = append(out, m.Type+" "+m.ID)
		}
	}
	return out
}

func TestInputGoesToTheFocusedPaneOnly(t *testing.T) {
	m, f, pass := beside(t)
	for _, id := range []string{"T", "S"} {
		if m.sel != id {
			shortcut(m, 'o')
			pass(time.Minute)
		}
		f.take()
		press(m, 'a', 0)
		m.Update(tea.PasteMsg{Content: "x"})
		x, y := in(m, id)
		click(m, x, y)
		mouse(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
		mouse(m, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
		sent := f.take()
		want := []string{"key " + id, "paste " + id, "mouse " + id, "mouse " + id, "mouse " + id}
		if got := toPrograms(sent); !slices.Equal(got, want) {
			t.Errorf("%s: %v", id, got)
		}
		if ev := sent[2].Mouse; ev.X != m.views()[0].area.w/2 || ev.Y != 3 {
			t.Errorf("%s: at %d,%d", id, ev.X, ev.Y)
		}
		// Wheel and motion over the other pane are ignored, and a button
		// dragged into it stays with the focused one.
		ox, oy := in(m, m.split.other(id))
		mouse(m, tea.MouseWheelMsg{X: ox, Y: oy, Button: tea.MouseWheelDown})
		mouse(m, tea.MouseMotionMsg{X: ox, Y: oy})
		if got := f.take(); len(got) != 0 {
			t.Errorf("over the other: %+v", got)
		}
		mouse(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
		mouse(m, tea.MouseMotionMsg{X: ox, Y: oy, Button: tea.MouseRight})
		mouse(m, tea.MouseReleaseMsg{X: ox, Y: oy, Button: tea.MouseRight})
		if got := toPrograms(f.take()); !slices.Equal(got, []string{"mouse " + id, "mouse " + id, "mouse " + id}) {
			t.Errorf("held: %v", got)
		}
		if m.sel != id {
			t.Errorf("the focus moved to %s", m.sel)
		}
	}
}

// Table 3.4, focus changed by shortcut: the repeats are ignored, and the letter
// held goes to the session it was typed in, or is lost.
func TestFocusByShortcut(t *testing.T) {
	m, f, pass := beside(t)
	shortcut(m, 'o')
	for range 10 {
		pass(100 * ms)
		press(m, 'o', 0)
	}
	if got := toPrograms(f.take()); m.sel != "S" || len(got) != 0 {
		t.Errorf("repeats: %v, focus %s", got, m.sel)
	}
	pass(time.Minute)
	press(m, 'o', 0)
	if got := toPrograms(f.take()); !slices.Equal(got, []string{"key S"}) {
		t.Errorf("after the pause: %v", got)
	}

	// The "o" right after the shortcut is held, and typed in T.
	shortcut(m, 'o')
	pass(200 * ms)
	press(m, 'o', 0)
	shortcut(m, 'o') // back to S before the wait ends
	m.Update(heldDue{m.late.seq})
	if got := toPrograms(f.take()); slices.Contains(got, "key S") {
		t.Errorf("held letter: %v", got)
	}
}

// Table 3.4, focus changed by click: 600 ms without a click to the program.
func TestFocusByClick(t *testing.T) {
	m, f, pass := beside(t)
	clickIn(m, "S")
	x, y := in(m, "S")
	mouse(m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	if sent := f.take(); m.sel != "S" || len(toPrograms(sent)) != 0 {
		t.Fatalf("first click: focus %s, sent %+v", m.sel, sent)
	}
	pass(doubleClick - ms)
	clickIn(m, "S")
	clickIn(m, "T") // nor does another one move the focus meanwhile
	press(m, 'a', 0)
	if got := toPrograms(f.take()); m.sel != "S" || !slices.Equal(got, []string{"key S"}) {
		t.Errorf("during the pause: %v, focus %s", got, m.sel)
	}
	pass(ms)
	clickIn(m, "S")
	if got := toPrograms(f.take()); !slices.Equal(got, []string{"mouse S", "mouse S"}) {
		t.Errorf("after it: %v", got)
	}
}

// Table 3.4, focus changed by an event: the pause of 300 ms.
func TestFocusByEvent(t *testing.T) {
	m, f, pass := beside(t)
	background := slices.Clone(two)
	background[1].Background = true // T, the focused one
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: background})
	f.take()
	press(m, 'a', 0)
	clickIn(m, "S")
	if got := toPrograms(f.take()); m.sel != "S" || len(got) != 0 {
		t.Errorf("during the pause: %v, focus %s", got, m.sel)
	}
	pass(quiet)
	press(m, 'a', 0)
	if got := toPrograms(f.take()); !slices.Equal(got, []string{"key S"}) {
		t.Errorf("after it: %v", got)
	}
}

// Table 3.4, the area changed by an event and the focus did not: only clicks
// wait.
func TestAreaByEvent(t *testing.T) {
	m, f, pass := beside(t)
	background := slices.Clone(two)
	background[0].Background = true // S, the other one
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: background})
	f.take()
	press(m, 'a', 0)
	m.Update(tea.PasteMsg{Content: "x"})
	tap(m, 100, 10)
	if got := toPrograms(f.take()); m.sel != "T" || !slices.Equal(got, []string{"key T", "paste T"}) {
		t.Errorf("during the pause: %v, focus %s", got, m.sel)
	}
	pass(quiet)
	tap(m, 100, 10)
	if got := toPrograms(f.take()); !slices.Equal(got, []string{"mouse T", "mouse T"}) {
		t.Errorf("after it: %v", got)
	}
}

// The area changes while a screen of Palco is in front, or with the window:
// clicks on the program wait too, also when the closed pane was the focused one.
func TestAreaChangedOutOfSight(t *testing.T) {
	gone := func(i int) func(*model) {
		return func(m *model) {
			list := slices.Clone(two)
			list[i].Background = true
			m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: list})
		}
	}
	resize := func(m *model) { m.Update(tea.WindowSizeMsg{Width: 160, Height: 8}) }
	for name, screen := range map[string]rune{"session": 0, "settings": 'c', "help": '?', "dialog": 'x'} {
		for event, change := range map[string]func(*model){"other gone": gone(0), "focused gone": gone(1), "resize": resize} {
			// The dialog closes by itself with the session it asks about.
			if screen == 'x' && event == "focused gone" {
				continue
			}
			m, f, pass := beside(t)
			x, _ := in(m, "S")
			y := areaTop + 1
			if screen != 0 {
				shortcut(m, screen)
				if m.onCLI() {
					t.Fatalf("%s: still on the program", name)
				}
			}
			change(m)
			if screen != 0 {
				press(m, tea.KeyEscape, 0)
			}
			if !m.onCLI() {
				t.Fatalf("%s, %s: not back on the program", name, event)
			}
			f.take()
			pass(quiet - ms)
			tap(m, x, y)
			if got := toPrograms(f.take()); len(got) != 0 {
				t.Errorf("%s, %s: during the pause: %v", name, event, got)
			}
			pass(ms)
			tap(m, x, y)
			if got := toPrograms(f.take()); len(got) == 0 {
				t.Errorf("%s, %s: nothing after it", name, event)
			}
		}
	}
}

// Table 3.4, a session awaited from the background: moving the focus gives it up
// and what was typed for it.
func TestFocusGivesUpTheAwaited(t *testing.T) {
	for name, move := range map[string]func(*model){
		"shortcut": func(m *model) { shortcut(m, 'o') },
		"click":    func(m *model) { clickIn(m, "S") },
	} {
		m, f, _ := beside(t)
		list := append(slices.Clone(two), protocol.SessionInfo{ID: "U", Program: "sh", Background: true})
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: list})
		m.await("U")
		press(m, 'y', 0)
		m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
		move(m)
		f.take()
		list[2].Background = false
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: list})
		if got := toPrograms(f.take()); m.sel != "S" || m.want != "" || len(got) != 0 {
			t.Errorf("%s: focus %s, want %q, sent %v", name, m.sel, m.want, got)
		}
	}
}

// Table 3.4, the focus on a pane that waits for the owner: nothing of Palco
// answers it, and a held letter does not reach it.
func TestFocusOnAWaitingPane(t *testing.T) {
	m, f, pass := beside(t)
	list := slices.Clone(two)
	list[0].State = "blocked"
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: list})
	f.take()
	shortcut(m, 'o')
	pass(200 * ms)
	press(m, 'o', 0)
	m.Update(heldDue{m.late.seq})
	for _, msg := range f.take() {
		if msg.Type != protocol.TypeShow {
			t.Errorf("sent %+v", msg)
		}
	}
}

// divider is where the divider is: its column side by side, its line stacked.
func divider(m *model) (x, y int) {
	a, b := m.views()[0].area, m.views()[1].area
	if a.y == b.y {
		return max(a.x, b.x) - 1, a.y + 3
	}
	return a.x + 10, max(a.y, b.y) - 1
}

func TestDragDivider(t *testing.T) {
	for _, c := range []struct {
		width, height int
		direction     tea.KeyPressMsg
		dx, dy        int
		moved, far    []string // one step, and past the limit
	}{
		{160, 40, right, -2, 0, []string{"T:64x35", "S:60x35"}, []string{"T:64x35", "S:60x35"}},
		{80, 24, below, 0, 3, []string{"T:73x6", "S:73x12"}, []string{"T:73x5", "S:73x13"}},
	} {
		pass := clock(t)
		m, f := pair(t, c.width, c.height, c.direction)
		pass(time.Minute)
		f.take()
		x, y := divider(m)
		click(m, x, y)
		mouse(m, tea.MouseMotionMsg{X: x + c.dx, Y: y + c.dy, Button: tea.MouseLeft})
		if got := f.take(); len(got) != 0 {
			t.Errorf("%d: sent while held: %+v", c.width, got)
		}
		mouse(m, tea.MouseReleaseMsg{X: x + c.dx, Y: y + c.dy, Button: tea.MouseLeft})
		onlyShow(t, f, c.moved...)
		x, y = divider(m)
		click(m, x, y)
		mouse(m, tea.MouseMotionMsg{X: x + 20*c.dx, Y: y + 20*c.dy, Button: tea.MouseLeft})
		mouse(m, tea.MouseReleaseMsg{X: x + 20*c.dx, Y: y + 20*c.dy, Button: tea.MouseLeft})
		f.take()
		if got := m.views(); got[0].area.w < 1 || m.split.share < minShare || m.split.share > maxShare {
			t.Errorf("%d: share %d", c.width, m.split.share)
		}
		m.show()
		if got := sizes(f.take()[0]); !slices.Equal(got, c.far) {
			t.Errorf("%d: far %v", c.width, got)
		}
	}
}

// By key the focused pane grows and shrinks, between 20% and 80% and never under
// its least.
func TestGrowByKey(t *testing.T) {
	m, f, pass := beside(t)
	for _, c := range []struct {
		width int
		key   rune
		times int
		cols  int
		sent  int
	}{
		{256, '+', 1, 121, 1},  // 55% of 220
		{256, '+', 20, 160, 4}, // 80% leaves 44 to the other: it keeps 60
		{256, '-', 40, 60, 0},
	} {
		m.Update(tea.WindowSizeMsg{Width: c.width, Height: 40})
		f.take()
		for range c.times {
			pass(time.Minute)
			shortcut(m, c.key)
		}
		if got := m.views()[0].area.w; got != c.cols || m.sel != "T" || c.sent != 0 && len(f.take()) != c.sent {
			t.Errorf("%c x%d: %d columns, share %d", c.key, c.times, got, m.split.share)
		}
	}
}

// The focused pane has a sign besides the color, and only it has the cursor.
func TestFocusMark(t *testing.T) {
	for _, direction := range []tea.KeyPressMsg{right, below} {
		m, _ := pair(t, 160, 40, direction)
		for _, id := range []string{"T", "S"} {
			if m.sel != id {
				shortcut(m, 'o')
			}
			for _, v := range m.views() {
				m.cards[m.index(v.id)].frame = terminal.Frame{Lines: []string{"\x1b]8;;http://x\x07\x1b[41mlink 👩‍💻\x1b[m\x1b]8;;\x07"}, CursorVisible: true}
			}
			rows := rowsOf(m)
			for _, v := range m.views() {
				mark := ansi.Cut(rows[v.head.y], v.head.x, v.head.x+1)
				if (mark == "❯") != (v.id == id) {
					t.Errorf("focus %s, pane %s marked %q", id, v.id, mark)
				}
				if got := ansi.Cut(rows[v.area.y], v.area.x, v.area.x+v.area.w); strings.TrimRight(got, " ") != "link 👩‍💻" {
					t.Errorf("pane %s: %q", v.id, got)
				}
			}
			if c := m.View().Cursor; c == nil || c.X != m.views()[0].area.x || c.Y != m.views()[0].area.y {
				t.Errorf("cursor %+v", c)
			}
		}
	}
}

// The five keys are in the help and in the settings, at 80x24.
func TestPaneKeysAreTold(t *testing.T) {
	m, _, _ := settingsWindow(t, 80, 24, "")
	labels := []string{"dividir a tela", "desfazer a divisão", "ir ao outro painel", "aumentar o painel", "diminuir o painel"}
	shortcut(m, '?')
	wants(t, m, append([]string{"Atalhos", "buscar no histórico, sem prefixo", "sair sem encerrar"}, labels...)...)
	press(m, tea.KeyEscape, 0)
	m.keyUntil = time.Time{}
	shortcut(m, 'c')
	var seen string
	for range optionRows {
		seen += screenText(m)
		press(m, tea.KeyDown, 0)
	}
	for _, label := range labels {
		if !strings.Contains(seen, label) {
			t.Errorf("settings without %q", label)
		}
	}
}
