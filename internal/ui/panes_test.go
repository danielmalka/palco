package ui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// frame is one line of text from the process.
func (m *model) frameOf(id, text string) {
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: id, Frame: &terminal.Frame{Lines: []string{text}}})
}

// The process does not send again the frame of a pane that stayed as it was, so
// one that comes for a session not in front is kept for it.
func TestFrameOfAnotherCardIsKept(t *testing.T) {
	m, _ := shown(t)
	m.list([]protocol.SessionInfo{{ID: "S", Program: "sh"}, {ID: "T", Program: "sh", Started: 1}})
	m.frameOf("T", "LATER")
	if strings.Contains(m.View().Content, "LATER") {
		t.Fatal("drawn over the one in front")
	}
	m.visit("T")
	if !strings.Contains(m.View().Content, "LATER") {
		t.Errorf("no frame: %q", m.View().Content)
	}
}

var two = []protocol.SessionInfo{{ID: "S", Program: "sh", Dir: "/tmp", Started: 2}, {ID: "T", Program: "sh", Dir: "/", Started: 1}}

// windowOf is a screen in a window of that size, showing S, with what it sent.
func windowOf(t *testing.T, width, height, panes int, layout string) (*model, *fake) {
	t.Helper()
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: two, Panes: panes, Layout: layout})
	m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m.Update(colorsTimedOut{})
	return m, f
}

func shortcut(m *model, key rune) {
	press(m, ']', tea.ModCtrl)
	press(m, key, 0)
}

// sizes are the sessions a show asked for, as id:colsxrows, the focused first.
func sizes(msg protocol.Msg) (out []string) {
	for _, p := range append([]protocol.Pane{{ID: msg.ID, Cols: msg.Cols, Rows: msg.Rows}}, msg.Beside...) {
		out = append(out, p.ID+":"+strconv.Itoa(p.Cols)+"x"+strconv.Itoa(p.Rows))
	}
	return out
}

// onlyShow is the one message sent, a show.
func onlyShow(t *testing.T, f *fake, want ...string) protocol.Msg {
	t.Helper()
	sent := f.take()
	if len(sent) != 1 || sent[0].Type != protocol.TypeShow {
		t.Fatalf("sent %+v", sent)
	}
	if got := sizes(sent[0]); !slices.Equal(got, want) {
		t.Errorf("show of %v, want %v", got, want)
	}
	return sent[0]
}

// pair is a screen divided with S and T, the focus on T, the new one.
func pair(t *testing.T, width, height int, direction tea.KeyPressMsg) (*model, *fake) {
	t.Helper()
	m, f := windowOf(t, width, height, 4, "")
	m.visit("S")
	shortcut(m, 'd')
	m.Update(direction)
	press(m, tea.KeyEnter, 0)
	if m.screen != screenNew || m.form.split == nil || m.folder() != "/tmp" {
		t.Fatalf("screen %d, folder %q", m.screen, m.folder())
	}
	f.take()
	m.keyUntil = now()
	shortcut(m, '2')
	return m, f
}

var right, left, above, below = tea.KeyPressMsg{Code: tea.KeyRight}, tea.KeyPressMsg{Code: tea.KeyLeft},
	tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: tea.KeyDown}

func TestDivideSizes(t *testing.T) {
	for _, c := range []struct {
		width, height int
		direction     tea.KeyPressMsg
		rail          bool
		want          []string
	}{
		{160, 40, right, false, []string{"T:62x35", "S:62x35"}},
		{156, 40, left, false, []string{"T:60x35", "S:60x35"}},
		{155, 40, right, true, []string{"T:74x35", "S:73x35"}},
		{128, 40, right, true, []string{"T:60x35", "S:60x35"}},
		{111, 40, below, true, []string{"T:104x17", "S:104x17"}},
		{80, 24, above, true, []string{"T:73x9", "S:73x9"}},
		{80, 16, below, true, []string{"T:73x5", "S:73x5"}},
		{80, 15, below, true, []string{"T:73x10"}},  // no room for two
		{160, 9, right, false, []string{"T:125x4"}}, // nor side by side
	} {
		t.Run(strconv.Itoa(c.width)+"x"+strconv.Itoa(c.height), func(t *testing.T) {
			m, f := pair(t, c.width, c.height, c.direction)
			msg := onlyShow(t, f, c.want...)
			if m.narrow() != c.rail || m.sel != "T" || msg.Layout == "" || len(msg.Layout) > protocol.MaxLayout {
				t.Errorf("rail %v, focus %s, layout %q", m.narrow(), m.sel, msg.Layout)
			}
		})
	}
}

// Every line of the programs keeps its pane, also a short or a wide one.
func TestDividedScreen(t *testing.T) {
	for _, c := range []struct {
		width     int
		direction tea.KeyPressMsg
	}{{160, right}, {160, left}, {80, below}, {80, above}, {128, right}} {
		m, _ := pair(t, c.width, 24, c.direction)
		m.frameOf("S", "\x1b[41mfirst 👩‍💻\x1b[m")
		m.frameOf("T", strings.Repeat("y", 200))
		m.cards[m.index("T")].frame.CursorVisible = true
		rows := rowsOf(m)
		for _, v := range m.views() {
			got := ansi.Cut(rows[v.area.y], v.area.x, v.area.x+v.area.w)
			want := map[string]string{"S": "first 👩‍💻", "T": strings.Repeat("y", v.area.w)}[v.id]
			if strings.TrimRight(got, " ") != want {
				t.Errorf("%d: pane %s has %q", c.width, v.id, got)
			}
		}
		if cursor := m.View().Cursor; cursor == nil || cursor.X != m.views()[0].area.x || cursor.Y != m.views()[0].area.y {
			t.Errorf("%d: cursor %+v", c.width, cursor)
		}
		if !strings.Contains(rows[2], "Desfazer") {
			t.Errorf("%d: header %q", c.width, rows[2])
		}
	}
}

func TestDivideButtonAndShortcut(t *testing.T) {
	m, f := windowOf(t, 80, 24, 4, "")
	m.visit("S")
	f.take()
	at := strings.Index(rowsOf(m)[2], "Dividir")
	if at < 0 {
		t.Fatalf("header %q", rowsOf(m)[2])
	}
	click := func(text string, y int) {
		row := rowsOf(m)[y]
		m.Update(tea.MouseClickMsg{X: ansi.StringWidth(row[:strings.Index(row, text)]), Y: y, Button: tea.MouseLeft})
	}
	click("Dividir", 2)
	clicked := *m.splitting
	press(m, tea.KeyEscape, 0)
	m.keyUntil = now()
	shortcut(m, 'd')
	if m.splitting == nil || *m.splitting != clicked || m.onCLI() {
		t.Fatalf("shortcut %+v, button %+v", m.splitting, clicked)
	}
	// A narrow window offers above and below only.
	if view := m.View().Content; strings.Contains(view, "direita") || !strings.Contains(view, "embaixo") {
		t.Error("choices of a narrow window")
	}
	press(m, tea.KeyEscape, 0)
	if m.splitting != nil || m.split.on() || len(f.take()) != 0 {
		t.Fatal("Esc changed something")
	}

	// The size of the new pane goes with the open, and nothing is divided until
	// the session comes.
	m.keyUntil = now()
	shortcut(m, 'd')
	click("embaixo", func() int {
		for y, row := range rowsOf(m) {
			if strings.Contains(row, "embaixo") {
				return y
			}
		}
		return 0
	}())
	m.form.kind = slices.Index(kinds, "shell")
	m.create()
	sent := f.take()
	if len(sent) != 1 || sent[0].Type != protocol.TypeOpen || sent[0].Cols != 73 || sent[0].Rows != 9 || m.split.on() {
		t.Fatalf("sent %+v", sent)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "N"})
	onlyShow(t, f, "N:73x9", "S:73x9")
	shortcut(m, 'd')
	if m.notice != msgTwo || m.splitting != nil {
		t.Errorf("a third: %q", m.notice)
	}

	// A failure to open divides nothing.
	m, _ = windowOf(t, 80, 24, 4, "")
	m.visit("S")
	shortcut(m, 'd')
	press(m, tea.KeyEnter, 0)
	m.keyUntil = now()
	m.form.kind = slices.Index(kinds, "shell")
	m.create()
	m.from(protocol.Msg{Type: protocol.TypeError, Text: "no"})
	if m.split.on() || m.screen != screenNew {
		t.Errorf("divided after a failure")
	}
}

func TestUndivideAndClose(t *testing.T) {
	m, f := pair(t, 160, 40, right)
	f.take()
	shortcut(m, 'u')
	if msg := onlyShow(t, f, "T:125x35"); msg.Layout != "" || m.split.on() || len(m.cards) != 2 {
		t.Errorf("undone: %+v", msg)
	}

	// An ended one keeps its pane, and the live one is still asked for.
	m, f = pair(t, 160, 40, right)
	f.take()
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "T", Frame: &terminal.Frame{Lines: []string{"BYE"}}})
	if msg := onlyShow(t, f, "S:62x35"); msg.Layout == "" || !strings.Contains(m.View().Content, "BYE") {
		t.Errorf("ended: %+v", msg)
	}
	shortcut(m, 'x')
	if msg := onlyShow(t, f, "S:125x35"); msg.Layout != "" || m.sel != "S" || m.split.on() {
		t.Errorf("closed: %+v, focus %s", msg, m.sel)
	}

	// Gone to the background, from the focused pane or the other: the one left
	// stays, and no neighbor comes in.
	for _, gone := range []string{"S", "T"} {
		m, f = pair(t, 160, 40, right)
		f.take()
		list := append(slices.Clone(two), protocol.SessionInfo{ID: "U", Program: "sh", Started: 3})
		m.list(list)
		f.take()
		for i := range list {
			list[i].Background = list[i].ID == gone
		}
		m.list(list)
		if m.split.on() || m.sel == gone || m.sel == "U" {
			t.Errorf("%s gone: split %v, focus %s", gone, m.split.ids, m.sel)
		}
	}
}

// Choosing with the screen divided: in view, the focus goes to it; else it takes
// the focused pane. Next and previous skip the other pane.
func TestChooseDivided(t *testing.T) {
	m, f := pair(t, 160, 40, right)
	m.list(append(slices.Clone(two), protocol.SessionInfo{ID: "U", Program: "sh", Started: 0}))
	f.take()
	m.visit("S")
	onlyShow(t, f, "S:62x35", "T:62x35")
	m.visit("U")
	onlyShow(t, f, "U:62x35", "T:62x35")
	if m.split.ids != [2]string{"U", "T"} {
		t.Errorf("panes %v", m.split.ids)
	}
	shortcut(m, 'j') // after U comes S, the list wraps
	if m.sel != "S" || m.split.ids != [2]string{"S", "T"} {
		t.Errorf("next: %s of %v", m.sel, m.split.ids)
	}
	shortcut(m, 'k') // before S comes U
	shortcut(m, 'k') // before U, T is in the other pane: S
	if m.sel != "S" || m.split.ids != [2]string{"S", "T"} {
		t.Errorf("previous: %s of %v", m.sel, m.split.ids)
	}
}

func TestReopenDivided(t *testing.T) {
	_, f := pair(t, 160, 40, left)
	layout := onlyShow(t, f, "T:62x35", "S:62x35").Layout

	m, f := windowOf(t, 160, 40, 4, layout)
	// The first show carries the division, and each session has its final size.
	if msg := onlyShow(t, f, "T:62x35", "S:62x35"); msg.Layout != layout || m.split.ids != [2]string{"T", "S"} {
		t.Errorf("reopened %v with %q", m.split.ids, msg.Layout)
	}

	for name, text := range map[string]string{
		"not ours":  "x",
		"version":   `{"v":2,"ids":["S","T"],"share":50}`,
		"three":     `{"v":1,"ids":["S","T","U"],"share":50}`,
		"one":       `{"v":1,"ids":["S"],"share":50}`,
		"twice":     `{"v":1,"ids":["S","S"],"share":50}`,
		"empty":     `{"v":1,"ids":["S",""],"share":50}`,
		"share":     `{"v":1,"ids":["S","T"],"share":90}`,
		"focus":     `{"v":1,"ids":["S","T"],"share":50,"focus":2}`,
		"one gone":  `{"v":1,"ids":["S","gone"],"share":50,"focus":1}`,
		"both gone": `{"v":1,"ids":["no","gone"],"share":50}`,
	} {
		m, f = windowOf(t, 160, 40, 4, text)
		if msg := onlyShow(t, f, "S:125x35"); msg.Layout != "" || m.split.on() {
			t.Errorf("%s: %v", name, m.split)
		}
	}
}

// The command of the window takes the focused pane of the division kept, and
// nothing is in front before it opens.
func TestCommandOverDivision(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: two, Panes: 4, Open: &protocol.Msg{Type: protocol.TypeOpen, Argv: []string{"sh"}},
		Layout: `{"v":1,"ids":["S","T"],"share":50,"focus":1}`})
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m.Update(colorsTimedOut{})
	press(m, 'y', 0)
	if sent := f.take(); len(sent) != 1 || sent[0].Type != protocol.TypeOpen || sent[0].Cols != 62 {
		t.Fatalf("sent %+v", sent)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "N"})
	onlyShow(t, f, "N:62x35", "S:62x35")
}

// A process of before shows one session: dividing only warns, and nothing ends.
func TestOlderProcess(t *testing.T) {
	m, f := windowOf(t, 160, 40, 0, `{"v":1,"ids":["S","T"],"share":50}`)
	onlyShow(t, f, "S:125x35")
	m.visit("S")
	shortcut(m, 'd')
	if m.notice != msgOneSize || m.splitting != nil || m.split.on() || len(f.take()) != 0 {
		t.Errorf("notice %q", m.notice)
	}

	// Found on reconnecting, the division goes.
	m, _ = pair(t, 160, 40, right)
	next := &fake{}
	m.lost()
	m.Update(reconnected{conn: next, reply: protocol.Msg{Sessions: two}})
	if m.split.on() {
		t.Error("still divided")
	}
}
