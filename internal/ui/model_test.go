package ui

import (
	"errors"
	"image/color"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

type fake struct {
	watched []string
	sent    []protocol.Msg
	sendErr error
	closed  bool
}

func (f *fake) Send(m protocol.Msg) error {
	// What is looked at goes with every change of screen: kept apart.
	if m.Type == protocol.TypeWatch {
		f.watched = append(f.watched, m.Text)
		return nil
	}
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, m)
	return nil
}
func (f *fake) Recv() (protocol.Msg, error)      { return protocol.Msg{}, net.ErrClosed }
func (f *fake) SetWriteDeadline(time.Time) error { return nil }
func (f *fake) Close() error                     { f.closed = true; return nil }

func (f *fake) take() []protocol.Msg {
	sent := f.sent
	f.sent = nil
	return sent
}

// shown is a screen already showing session S in an 80x24 window.
func shown(t *testing.T) (*model, *fake) {
	t.Helper()
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: []protocol.SessionInfo{{ID: "S", Program: "sh"}}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(colorsTimedOut{})
	m.visit(m.sel) // from the overview, where the window opens, to the session
	f.take()
	return m, f
}

func (m *model) from(msg protocol.Msg) tea.Cmd {
	_, cmd := m.Update(incoming{conn: m.conn, msg: msg})
	return cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func press(m *model, code rune, mod tea.KeyMod) tea.Cmd {
	_, cmd := m.Update(tea.KeyPressMsg{Code: code, Mod: mod})
	return cmd
}

func types(msgs []protocol.Msg) (s []string) {
	for _, m := range msgs {
		s = append(s, m.Type)
	}
	return s
}

func TestPrefix(t *testing.T) {
	m, f := shown(t)
	if press(m, ']', tea.ModCtrl) != nil || len(f.sent) != 0 {
		t.Fatalf("one prefix sent %+v", f.sent)
	}
	press(m, ']', tea.ModCtrl|tea.ModNumLock)
	if got := f.take(); len(got) != 1 || got[0].Key.Code != ']' {
		t.Fatalf("twice sent %+v", got)
	}
	press(m, ']', tea.ModCtrl)
	if press(m, 'z', 0) != nil || len(f.sent) != 0 {
		t.Fatalf("unknown key after the prefix sent %+v", f.sent)
	}
	press(m, 'z', 0)
	if got := types(f.take()); !slices.Equal(got, []string{protocol.TypeKey}) {
		t.Fatalf("the prefix stayed armed: %v", got)
	}
	press(m, ']', tea.ModCtrl)
	if !quits(press(m, 'q', tea.ModCapsLock)) || len(f.sent) != 0 {
		t.Fatalf("q: sent %+v", f.sent)
	}
	press(m, ']', tea.ModCtrl)
	if quits(press(m, 'x', 0)) {
		t.Error("x left the screen")
	}
	if len(f.sent) != 0 || m.confirm == nil {
		t.Fatalf("x did not ask: sent %+v", f.sent)
	}
}

func TestKeysKeepModifiers(t *testing.T) {
	m, f := shown(t)
	for _, k := range []tea.Key{
		{Code: tea.KeyEnter, Mod: tea.ModShift},
		{Code: 'c', Mod: tea.ModCtrl},
		{Code: 'c', Mod: tea.ModAlt},
		{Code: 'a', ShiftedCode: 'A', BaseCode: 'q', Mod: tea.ModShift, Text: "A", IsRepeat: true},
	} {
		if _, cmd := m.Update(tea.KeyPressMsg(k)); cmd != nil {
			t.Errorf("%v: the screen acted on it", k)
		}
		want := &terminal.Key{Code: k.Code, ShiftedCode: k.ShiftedCode, BaseCode: k.BaseCode, Mod: int(k.Mod), Text: k.Text, IsRepeat: k.IsRepeat}
		if got := f.take(); len(got) != 1 || got[0].ID != "S" || !reflect.DeepEqual(got[0].Key, want) {
			t.Errorf("%v sent %+v", k, got)
		}
	}
}

func TestPasteGoesWhole(t *testing.T) {
	m, f := shown(t)
	press(m, ']', tea.ModCtrl)
	text := "one\rtwo\n\x1dq"
	m.Update(tea.PasteMsg{Content: text})
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypePaste || got[0].Text != text {
		t.Fatalf("sent %+v", got)
	}
}

func TestMouseAndFocus(t *testing.T) {
	m, f := shown(t)
	for _, c := range []struct {
		msg  tea.Msg
		kind terminal.MouseKind
	}{
		{tea.MouseClickMsg{X: 35, Y: 7, Button: tea.MouseRight}, terminal.MousePress},
		{tea.MouseMotionMsg{X: 35, Y: 7, Button: tea.MouseRight}, terminal.MouseMotion},
		{tea.MouseReleaseMsg{X: 35, Y: 7, Button: tea.MouseRight}, terminal.MouseRelease},
		{tea.MouseWheelMsg{X: 35, Y: 7, Button: tea.MouseWheelUp}, terminal.MouseWheel},
	} {
		m.Update(c.msg)
		got := f.take()
		if len(got) != 1 || got[0].Mouse == nil || got[0].Mouse.Kind != c.kind || got[0].Mouse.X != 0 || got[0].Mouse.Y != 3 {
			t.Errorf("%T sent %+v", c.msg, got)
		}
	}
	m.Update(tea.MouseClickMsg{X: 34, Y: 7, Button: tea.MouseLeft})
	m.Update(tea.MouseClickMsg{X: 41, Y: 23, Button: tea.MouseLeft})
	if len(f.sent) != 0 {
		t.Errorf("outside the area sent %+v", f.sent)
	}
	m.Update(tea.FocusMsg{})
	m.Update(tea.BlurMsg{})
	if got := f.take(); len(got) != 2 || !got[0].Focused || got[1].Focused || got[1].Type != protocol.TypeFocus {
		t.Errorf("focus sent %+v", got)
	}
}

func TestDragOverTheBar(t *testing.T) {
	m, f := shown(t)
	right := tea.MouseRight
	at := func(want ...terminal.Mouse) {
		t.Helper()
		var got []terminal.Mouse
		for _, msg := range f.take() {
			if msg.Mouse != nil {
				got = append(got, *msg.Mouse)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("sent %+v, want %+v", got, want)
		}
	}
	ev := func(kind terminal.MouseKind, x, y int) terminal.Mouse {
		return terminal.Mouse{Kind: kind, Button: int(right), X: x, Y: y}
	}
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: right})
	m.Update(tea.MouseMotionMsg{X: 5, Y: 7, Button: right})
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 7, Button: right})
	at(ev(terminal.MousePress, 6, 2), ev(terminal.MouseMotion, 0, 3), ev(terminal.MouseRelease, 0, 3))

	// Nothing is held any more, and what starts on the bar stays there.
	m.Update(tea.MouseMotionMsg{X: 5, Y: 7, Button: right})
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 7, Button: right})
	m.Update(tea.MouseClickMsg{X: 5, Y: 7, Button: right})
	m.Update(tea.MouseMotionMsg{X: 41, Y: 7, Button: right})
	m.Update(tea.MouseReleaseMsg{X: 41, Y: 7, Button: right})
	at()

	// An old terminal does not tell which button was released.
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: right})
	m.Update(tea.MouseReleaseMsg{X: 2, Y: 6})
	at(ev(terminal.MousePress, 6, 2), terminal.Mouse{Kind: terminal.MouseRelease, X: 0, Y: 2})
	m.Update(tea.MouseReleaseMsg{X: 41, Y: 6, Button: right})
	at()

	// Released while the connection was down.
	m.Update(tea.MouseClickMsg{X: 41, Y: 6, Button: right})
	f.take()
	m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	m.Update(tea.MouseReleaseMsg{X: 41, Y: 6, Button: right})
	next := &fake{}
	m.Update(reconnected{conn: next, reply: protocol.Msg{Sessions: []protocol.SessionInfo{{ID: "S"}}}})
	f = next
	at(ev(terminal.MouseRelease, 6, 2))
	m.Update(tea.MouseMotionMsg{X: 42, Y: 6, Button: right})
	at()
}

func TestSize(t *testing.T) {
	m, f := shown(t)
	for _, c := range []struct{ w, h, cols, rows int }{
		{120, 30, 85, 25}, {112, 10, 77, 5}, {111, 10, 104, 5}, {10, 0, 3, 1}, {0, 0, 1, 1}, {5000, 2000, 1000, 1000},
	} {
		m.Update(tea.WindowSizeMsg{Width: c.w, Height: c.h})
		got := f.take()
		if len(got) != 1 || got[0].Type != protocol.TypeShow || got[0].Cols != c.cols || got[0].Rows != c.rows {
			t.Errorf("%dx%d sent %+v", c.w, c.h, got)
		}
		m.View() // must not panic
	}
}

func TestColorsGoInOpenAndShow(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Open: &protocol.Msg{Type: protocol.TypeOpen}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	if len(f.sent) != 0 {
		t.Fatalf("opened before the colors: %+v", f.sent)
	}
	m.Update(tea.BackgroundColorMsg{Color: color.RGBA{R: 1, G: 2, B: 3, A: 255}})
	m.Update(tea.ForegroundColorMsg{Color: color.RGBA{R: 4, G: 5, B: 6, A: 255}})
	got := f.take()
	if len(got) != 1 || got[0].Bg != "#010203" || got[0].Fg != "#040506" || got[0].Cols != 85 || got[0].Rows != 19 {
		t.Fatalf("open %+v", got)
	}
	if v := m.View(); v.AltScreen || v.Content != "" {
		t.Errorf("the terminal changed before the session opened: %+v", v)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "S"})
	got = f.take()
	if len(got) != 1 || got[0].Type != protocol.TypeShow || got[0].Bg != "#010203" || got[0].Fg != "#040506" {
		t.Fatalf("show %+v", got)
	}

	// No answer: it opens anyway, and a late one is passed on.
	f = &fake{}
	m = newModel(Config{Conn: f, Sessions: []protocol.SessionInfo{{ID: "S"}}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(colorsTimedOut{})
	m.Update(tea.BackgroundColorMsg{Color: color.White})
	got = f.take()
	if len(got) != 2 || got[0].Bg != "" || got[1].Bg != "#ffffff" {
		t.Fatalf("shows %+v", got)
	}
	if colorWait > time.Second {
		t.Errorf("waits %v", colorWait)
	}
}

// A send that fails before there is a session to show ends the screen; with one
// shown, the owner is told and it stays.
func TestSendTooLarge(t *testing.T) {
	f := &fake{sendErr: protocol.ErrTooLarge}
	m := newModel(Config{Conn: f, Open: &protocol.Msg{Type: protocol.TypeOpen}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	if _, cmd := m.Update(colorsTimedOut{}); !quits(cmd) || m.err == nil {
		t.Fatalf("open: err %v", m.err)
	}

	m, f = shown(t)
	f.sendErr = protocol.ErrTooLarge
	if _, cmd := m.Update(tea.PasteMsg{Content: "x"}); cmd != nil || m.err != nil {
		t.Fatalf("paste: the screen left: %v", m.err)
	}
	if !strings.Contains(m.View().Content, "grande demais") {
		t.Error("paste: nothing told")
	}
}

func TestOpenFailureLeavesWithTheError(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Open: &protocol.Msg{Type: protocol.TypeOpen}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(colorsTimedOut{})
	if !quits(m.from(protocol.Msg{Type: protocol.TypeError, Text: "no\x1bsuch"})) || m.err == nil || m.err.Error() != "no?such" {
		t.Fatalf("err %v", m.err)
	}
}

// cells draws styled text as the renderer does.
func cells(s string, width int) []uv.Cell {
	buf := uv.NewScreenBuffer(width, 1)
	uv.NewStyledString(s).Draw(buf, buf.Bounds())
	var out []uv.Cell
	for x := range width {
		out = append(out, *buf.CellAt(x, 0))
	}
	return out
}

func TestViewChromeAndFrame(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: []protocol.SessionInfo{
		{ID: "S", Program: "/bin/a\x1b]0;x\x07\u202eb", Dir: "/w/d\x1b[2Jir"},
	}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(colorsTimedOut{})
	m.visit(m.sel)
	line := "\x1b[1;38;2;10;20;30;48;5;17mred\x1b[m \x1b[4:3;58:2::1:2:3mcurl\x1b[m \x1b]8;;https://x.test\x07link\x1b]8;;\x07 宽é"
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "other", Frame: &terminal.Frame{Lines: []string{"WRONG"}}})
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "S", Frame: &terminal.Frame{Lines: []string{line}}})

	v := m.View()
	if !v.AltScreen || !v.ReportFocus || v.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("modes %+v", v)
	}
	lines := strings.Split(v.Content, "\n")
	if len(lines) != 24 {
		t.Fatalf("%d lines", len(lines))
	}
	if got, want := cells(lines[areaTop], 120)[areaLeft:], cells(line, 85); !reflect.DeepEqual(got, want) {
		t.Errorf("frame changed:\n%q", lines[areaTop])
	}
	if !strings.HasSuffix(lines[areaTop], line) {
		t.Errorf("the frame was rewritten: %q", lines[areaTop])
	}
	text := ansi.Strip(v.Content)
	if !strings.Contains(text, "d?[2Jir") || strings.ContainsAny(text, "\x1b\x07\u202e") || strings.Contains(v.Content, "WRONG") {
		t.Errorf("screen %q", text)
	}
}

func TestCursor(t *testing.T) {
	m, _ := shown(t)
	frame := terminal.Frame{Lines: []string{""}, CursorX: 3, CursorY: 5, CursorVisible: true}
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "S", Frame: &frame})
	if c := m.View().Cursor; c == nil || c.X != 38 || c.Y != 9 {
		t.Fatalf("cursor %+v", c)
	}
	if c := m.View().Cursor; c.Shape != tea.CursorBlock || !c.Blink {
		t.Errorf("default cursor %+v", c)
	}
	for shape, want := range map[terminal.CursorShape]tea.CursorShape{terminal.CursorUnderline: tea.CursorUnderline, terminal.CursorBar: tea.CursorBar} {
		frame.CursorShape, frame.CursorSteady = shape, true
		m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "S", Frame: &frame})
		if c := m.View().Cursor; c.Shape != want || c.Blink {
			t.Errorf("shape %d: %+v", shape, c)
		}
	}
	frame.CursorVisible = false
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "S", Frame: &frame})
	if c := m.View().Cursor; c != nil {
		t.Errorf("hidden cursor %+v", c)
	}
}

func TestReplacedLeavesWithoutReconnecting(t *testing.T) {
	m, f := shown(t)
	f.sendErr = errors.New("broken pipe") // the other end is already closed
	press(m, 'a', 0)
	if f.closed || m.down {
		t.Fatal("a failed write dropped the connection before the replaced message was read")
	}
	if !quits(m.from(protocol.Msg{Type: protocol.TypeReplaced})) || m.farewell != "aberto em outra janela" {
		t.Fatalf("farewell %q", m.farewell)
	}
	if !strings.Contains(m.View().Content, "aberto em outra") {
		t.Error("not on screen")
	}
	if len(f.sent) != 0 {
		t.Errorf("sent %+v", f.sent)
	}
}

func TestReconnect(t *testing.T) {
	m, f := shown(t)
	old := m.conn
	_, cmd := m.Update(incoming{conn: old, err: net.ErrClosed})
	if cmd == nil || !m.down || !f.closed || !strings.Contains(m.View().Content, "sem conexão") {
		t.Fatalf("not waiting to reconnect: %+v", m)
	}
	if retryEvery < 500*time.Millisecond {
		t.Errorf("tight loop: %v", retryEvery)
	}
	press(m, 'a', 0) // nowhere to send
	if _, cmd = m.Update(reconnected{err: errors.New("no")}); cmd == nil || !m.down {
		t.Fatal("gave up")
	}

	next := &fake{}
	m.connect = func() (Link, protocol.Msg, error) {
		return next, protocol.Msg{Sessions: []protocol.SessionInfo{{ID: "S"}}}, nil
	}
	_, cmd = m.Update(retry{})
	m.Update(cmd())
	if got := next.take(); m.down || len(got) != 1 || got[0].Type != protocol.TypeShow || got[0].ID != "S" {
		t.Fatalf("after reconnecting sent %+v", got)
	}
	// What is left of the old connection is ignored.
	if _, cmd = m.Update(incoming{conn: old, msg: protocol.Msg{Type: protocol.TypeReplaced}}); cmd != nil {
		t.Error("heard the old connection")
	}

	other := &fake{}
	m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	_, cmd = m.Update(reconnected{conn: other, reply: protocol.Msg{Sessions: []protocol.SessionInfo{{ID: "T"}}}})
	if got := other.take(); quits(cmd) || m.sel != "T" || len(got) != 1 || got[0].ID != "T" ||
		!strings.Contains(m.View().Content, msgGone) {
		t.Fatalf("with another session: %q, sent %+v", m.sel, got)
	}

	gone := &fake{}
	m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	_, cmd = m.Update(reconnected{conn: gone})
	if !quits(cmd) || m.err == nil || !gone.closed || len(gone.sent) != 0 {
		t.Fatalf("err %v, sent %+v", m.err, gone.sent)
	}
}

func TestReconnectNeverOpensAgain(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Open: &protocol.Msg{Type: protocol.TypeOpen}})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	m.Update(colorsTimedOut{})
	_, cmd := m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	if !quits(cmd) || m.err == nil || len(f.take()) != 1 {
		t.Fatalf("err %v", m.err)
	}

	m, _ = shown(t)
	m.open = nil
	m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	next := &fake{}
	m.Update(reconnected{conn: next, reply: protocol.Msg{Sessions: []protocol.SessionInfo{{ID: "S"}}}})
	if got := types(next.sent); slices.Contains(got, protocol.TypeOpen) {
		t.Errorf("sent %v", got)
	}
}

func TestExited(t *testing.T) {
	m, f := shown(t)
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "S", Code: 7, Frame: &terminal.Frame{Lines: []string{"last words"}, CursorVisible: true}})
	v := m.View()
	for _, want := range []string{"last words", "código 7", "q sai", "✗ erro"} {
		if !strings.Contains(v.Content, want) {
			t.Errorf("no %q in %q", want, v.Content)
		}
	}
	if v.Cursor != nil {
		t.Error("cursor after the end")
	}
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 20})
	if quits(press(m, 'a', 0)) || len(f.sent) != 0 {
		t.Errorf("sent %+v", f.sent)
	}
	if quits(press(m, 'q', 0)) {
		t.Error("q without the prefix left")
	}
	press(m, ']', tea.ModCtrl)
	if !quits(press(m, 'q', 0)) {
		t.Error("cannot leave with the prefix")
	}
	// The card of the ended session comes back with the connection, never shown.
	m.Update(incoming{conn: m.conn, err: net.ErrClosed})
	next := &fake{}
	m.Update(reconnected{conn: next})
	if len(next.sent) != 0 || !strings.Contains(m.View().Content, "erro") {
		t.Errorf("after reconnecting sent %+v", next.sent)
	}
}

func TestSessionErrorIsShown(t *testing.T) {
	m, _ := shown(t)
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "S", Text: "input dropped"})
	if !strings.Contains(m.View().Content, "input dropped") {
		t.Error("swallowed")
	}
}
