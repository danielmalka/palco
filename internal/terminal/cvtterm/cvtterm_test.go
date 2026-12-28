package cvtterm

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/terminal"
)

const readDeadline = 2 * time.Second

type harness struct {
	terminal.Emulator
	t    *testing.T
	out  chan byte
	done chan struct{}
}

// newHarness drains Read in the background, as Write and input block on it.
func newHarness(t *testing.T, cols, rows int) *harness {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	h := &harness{
		Emulator: New(terminal.Size{Cols: cols, Rows: rows}),
		t:        t,
		out:      make(chan byte, 4096),
		done:     make(chan struct{}),
	}
	go func() {
		defer close(h.done)
		buf := make([]byte, 256)
		for {
			n, err := h.Read(buf)
			for _, b := range buf[:n] {
				h.out <- b
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
		select {
		case <-h.done:
		case <-time.After(readDeadline):
			t.Error("Read did not return after Close")
		}
	})
	return h
}

func (h *harness) write(s string) {
	h.t.Helper()
	if _, err := h.Write([]byte(s)); err != nil {
		h.t.Fatalf("write: %v", err)
	}
}

// expect reads exactly len(want) bytes. Extra bytes show up in the next call.
func (h *harness) expect(want string) {
	h.t.Helper()
	var got []byte
	timeout := time.After(readDeadline)
	for len(got) < len(want) {
		select {
		case b := <-h.out:
			got = append(got, b)
		case <-timeout:
			h.t.Fatalf("read %q before the deadline, want %q", got, want)
		}
	}
	if string(got) != want {
		h.t.Fatalf("read %q, want %q", got, want)
	}
}

// text returns the frame without styles and trailing blanks, checking that no
// line is wider than cols.
func (h *harness) text(cols int) []string {
	h.t.Helper()
	var out []string
	for _, l := range h.Frame().Lines {
		if w := ansi.StringWidth(l); w > cols {
			h.t.Errorf("line %q is %d cells wide, want at most %d", l, w, cols)
		}
		out = append(out, strings.TrimRight(ansi.Strip(l), " "))
	}
	return out
}

func (h *harness) wantText(cols int, want ...string) {
	h.t.Helper()
	if got := h.text(cols); !slices.Equal(got, want) {
		h.t.Fatalf("lines = %q, want %q", got, want)
	}
}

func numbered(from, to int) string {
	var b strings.Builder
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "\r\nline %02d", i)
	}
	return b.String()
}

func TestFrameShowsTextStyleAndCursor(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write("\x1b[1;31mred\x1b[m plain\r\nação é\r\n日本x\r\n")
	h.write("\x1b]8;;https://example.com\x07link\x1b]8;;\x07 \x1b[4:3mcurl\x1b[m")

	h.wantText(20, "red plain", "ação é", "日本x", "link curl", "")
	f := h.Frame()
	if want := "\x1b[31;1mred\x1b[m"; !strings.HasPrefix(f.Lines[0], want) {
		t.Errorf("style lost: %q", f.Lines[0])
	}
	if !strings.Contains(f.Lines[3], "https://example.com") || !strings.Contains(f.Lines[3], "4:3") {
		t.Errorf("link or underline style lost: %q", f.Lines[3])
	}
	if f.CursorX != 9 || f.CursorY != 3 || !f.CursorVisible {
		t.Errorf("cursor = %d,%d visible=%v, want 9,3 true", f.CursorX, f.CursorY, f.CursorVisible)
	}
	h.write("\x1b[?25l")
	if h.Frame().CursorVisible {
		t.Error("cursor visible after the CLI hid it")
	}
}

func TestFrameWideRuneAtEdge(t *testing.T) {
	h := newHarness(t, 10, 3)
	h.write("aaaaaaaaa界")
	h.wantText(10, "aaaaaaaaa", "界", "")
	h.write("\r\n" + strings.Repeat("b", 8) + "界")
	h.wantText(10, "aaaaaaaaa", "界", "bbbbbbbb界")

	// The alternate screen is cut, not rewrapped, on resize.
	h.write("\x1b[?1049h\x1b[Hbbbbbbbb界")
	h.Resize(terminal.Size{Cols: 9, Rows: 3})
	h.text(9)
}

func TestScrollShowsHistoryAndHoldsIt(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 30))

	h.Scroll(1000)
	oldest := []string{"line 00", "line 01", "line 02", "line 03"}
	h.wantText(20, oldest...)
	f := h.Frame()
	if f.ScrollOffset != 26 || f.ScrollLen != 26 || f.CursorVisible {
		t.Errorf("offset=%d len=%d visible=%v, want 26 26 false", f.ScrollOffset, f.ScrollLen, f.CursorVisible)
	}

	h.write(numbered(30, 40))
	h.wantText(20, oldest...)
	if f := h.Frame(); f.ScrollOffset != 36 || f.ScrollLen != 36 {
		t.Errorf("offset=%d len=%d after new output, want 36 36", f.ScrollOffset, f.ScrollLen)
	}

	h.Scroll(-1)
	h.wantText(20, "line 01", "line 02", "line 03", "line 04")

	h.SendKey(terminal.Key{Code: 'a', Text: "a"})
	h.expect("a")
	h.wantText(20, "line 36", "line 37", "line 38", "line 39")
	if f := h.Frame(); f.ScrollOffset != 0 || !f.CursorVisible {
		t.Errorf("offset=%d visible=%v after a key, want 0 true", f.ScrollOffset, f.CursorVisible)
	}

	h.Scroll(5)
	h.Paste("p")
	h.expect("p")
	if o := h.Frame().ScrollOffset; o != 0 {
		t.Errorf("offset=%d after a paste, want 0", o)
	}
}

func TestResizeChangesTheFrame(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write("hello")
	for _, size := range []terminal.Size{{Cols: 40, Rows: 8}, {Cols: 10, Rows: 2}} {
		h.Resize(size)
		f := h.Frame()
		if len(f.Lines) != size.Rows {
			t.Fatalf("%d lines, want %d", len(f.Lines), size.Rows)
		}
		for _, l := range f.Lines {
			if w := ansi.StringWidth(l); w != size.Cols {
				t.Errorf("width %d, want %d", w, size.Cols)
			}
		}
	}
}

func TestReadDeliversInputForTheCurrentMode(t *testing.T) {
	h := newHarness(t, 20, 5)

	h.SendKey(terminal.Key{Code: 'c', Mod: 4}) // ctrl
	h.expect("\x03")
	up := terminal.Key{Code: uv.KeyUp}
	h.SendKey(up)
	h.expect("\x1b[A")
	h.write("\x1b[?1h") // application cursor keys
	h.SendKey(up)
	h.expect("\x1bOA")
	up.IsRepeat = true
	h.SendKey(up)
	h.expect("\x1bOA")

	h.Paste("one\ntwo")
	h.expect("one\ntwo")
	h.write("\x1b[?2004h")
	h.Paste("one\ntwo")
	h.expect("\x1b[200~one\ntwo\x1b[201~")

	// Nothing is sent while the CLI has not asked for the mouse.
	press := terminal.Mouse{Kind: terminal.MousePress, Button: 1, X: 2, Y: 3}
	h.SendMouse(press)
	h.Focus(true)
	h.write("\x1b[?1002h\x1b[?1006h\x1b[?1004h")
	h.SendMouse(press)
	h.expect("\x1b[<0;3;4M")
	h.SendMouse(terminal.Mouse{Kind: terminal.MouseMotion, Button: 1, X: 3, Y: 3})
	h.expect("\x1b[<32;4;4M")
	h.SendMouse(terminal.Mouse{Kind: terminal.MouseRelease, Button: 1, X: 3, Y: 3})
	h.expect("\x1b[<0;4;4m")
	h.SendMouse(terminal.Mouse{Kind: terminal.MouseWheel, Button: 4, X: 2, Y: 3})
	h.expect("\x1b[<64;3;4M")
	h.Focus(true)
	h.expect("\x1b[I")
	h.Focus(false)
	h.expect("\x1b[O")
}

func TestReadDeliversQueryReplies(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.SetColors(color.RGBA{0xaa, 0xbb, 0xcc, 0xff}, color.RGBA{0x12, 0x34, 0x56, 0xff})

	h.write("ab\x1b[6n")
	h.expect("\x1b[1;3R")
	h.write("\x1b]11;?\x07")
	h.expect("\x1b]11;rgb:1212/3434/5656\x07")
	h.write("\x1b]10;?\x07")
	h.expect("\x1b]10;rgb:aaaa/bbbb/cccc\x07")

	// Outer terminal colors answer queries without being painted in the frame.
	if l := h.Frame().Lines[0]; strings.Contains(l, "\x1b") {
		t.Errorf("default colors painted: %q", l)
	}
}

func TestCLIState(t *testing.T) {
	h := newHarness(t, 20, 5)
	if h.WantsMouse() || h.AltScreen() || h.Title() != "" {
		t.Fatal("new emulator has CLI state")
	}
	h.write("\x1b]2;my title\x07\x1b[?1000h\x1b[?1003h\x1b[?1049h")
	if !h.WantsMouse() || !h.AltScreen() || h.Title() != "my title" {
		t.Fatalf("mouse=%v alt=%v title=%q", h.WantsMouse(), h.AltScreen(), h.Title())
	}
	h.write("\x1b[?1000l")
	if !h.WantsMouse() {
		t.Error("one tracking mode is still set")
	}
	h.write("\x1bc") // full reset
	if h.WantsMouse() {
		t.Error("mouse still wanted after reset")
	}
}

func TestPasteCannotEscapeTheBrackets(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write("\x1b[?2004h")
	for _, c := range []struct{ in, want string }{
		{"a\x1b[201~\rrm x", "a[201~\rrm x"},
		{"a\u009b201~\rrm x", "a201~\rrm x"},
		{"a\x9b201~\rrm x", "a201~\rrm x"}, // a lone byte, not a rune
		{"one\n\tação é\r\n", "one\n\tação é\r\n"},
	} {
		h.Paste(c.in)
		h.expect("\x1b[200~" + c.want + "\x1b[201~")
	}
	h.write("\x1b[?2004l")
	h.Paste("a\x1bb\u009bc")
	h.expect("abc")
}

// PTY reads cut the stream anywhere, including inside a rune, a grapheme
// cluster or a sequence. No cut may change what is shown.
func TestWriteSplitAnywhere(t *testing.T) {
	for name, in := range map[string]string{
		"sequences": "a\x1b[1;38;2;1;2;3mçã日\x1b[m\x1b]2;tí\x1b\\\x1b]8;;https://x.y\x07L\x1b]8;;\x07\r\nz",
		"clusters":  "e\u0301x ❤\ufe0fy 👍\U0001F3FDz\r\n👨\u200d👩\u200d👧|🇧🇷🇺🇸|",
		"styled":    "\x1b[31me\u0301\x1b[m|\x1b[4m❤\ufe0f\x1b[m|",
		// cluster ending on the last column, where the wrap is pending
		"last column, narrow":  "abcdefghie\u0301\u0302z",
		"last column, wide":    "abcdefgh👍\U0001F3FDz",
		"last column, growing": "abcdefghi❤\ufe0fz",
		"synchronized output":  "\x1b[?2026he\u0301 ❤\ufe0f|\x1b[?2026l",
		// what follows is not the printed text the output ends with
		"after the alternate screen": "abcdefghi\x1b[?1049h\x1b[?1049le\u0301",
		"inside an OSC":              "e\x1b]2;e\u0301\a",
		"inside an OSC, with text":   "a\x1b]2;a\u0301o\x07",
		"inside a DCS":               "e\x1bPe\u0301\x1b\\x",
		"after a CSI":                "\x1b[31mH\x1b[m\x1b[1;2H\u0301z",
	} {
		t.Run(name, func(t *testing.T) {
			whole := newHarness(t, 10, 3)
			whole.write(in)
			want := whole.Frame()
			check := func(how string, chunks ...string) {
				h := newHarness(t, 10, 3)
				for _, c := range chunks {
					if n, err := h.Write([]byte(c)); n != len(c) || err != nil {
						t.Fatalf("write %q = %d, %v", c, n, err)
					}
				}
				got := h.Frame()
				if !slices.Equal(got.Lines, want.Lines) || got.CursorX != want.CursorX ||
					got.CursorY != want.CursorY || h.Title() != whole.Title() {
					t.Fatalf("%s: %q cursor %d,%d, want %q cursor %d,%d",
						how, got.Lines, got.CursorX, got.CursorY, want.Lines, want.CursorX, want.CursorY)
				}
			}
			var bytewise []string
			for i := range len(in) {
				check(fmt.Sprintf("split at %d", i), in[:i], in[i:])
				bytewise = append(bytewise, in[i:i+1])
			}
			check("byte by byte", bytewise...)
		})
	}
}

// A reply must not wait for output that follows the query.
func TestWriteHoldsOnlyAnUnfinishedRune(t *testing.T) {
	h := newHarness(t, 20, 2)
	h.write("é\x1b[6n\xc3")
	h.expect("\x1b[1;2R")
	h.write("\xa9")
	h.wantText(20, "éé", "")
}

func TestAltScreenKeepsScreenAndHistory(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 10))
	before := h.Frame()
	h.write("\x1b[?1049h\x1b[2J\x1b[HALT" + numbered(0, 20))
	h.write("\x1b[?1049l")
	after := h.Frame()
	if !slices.Equal(before.Lines, after.Lines) || before.ScrollLen != after.ScrollLen {
		t.Fatalf("after the alternate screen: %+v, want %+v", after, before)
	}
	h.Scroll(100)
	h.wantText(20, "line 00", "line 01", "line 02", "line 03")
}

func TestStyleStaysInItsFrameLine(t *testing.T) {
	h := newHarness(t, 10, 3)
	h.write("\x1b[41mab\r\ncd\x1b[m\r\nef")
	lines := h.Frame().Lines
	for _, l := range lines[:2] {
		if !strings.Contains(l, "\x1b[m") {
			t.Errorf("style left open: %q", l)
		}
	}
	if strings.Contains(lines[2], "\x1b") {
		t.Errorf("style leaked: %q", lines[2])
	}
}

func TestScrollHoldsTheViewWithFullHistory(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 10100))
	h.Scroll(50)
	before := h.text(20)
	h.write(numbered(10100, 10130))
	h.wantText(20, before...)
}

// When in doubt the cluster stays split: cvt's own behaviour.
func TestWriteDoesNotRejoinInDoubt(t *testing.T) {
	// The line drawing charset prints another character than the one written.
	h := newHarness(t, 10, 2)
	h.write("\x1b(0q")
	h.write("\u0301z")
	h.wantText(10, "─⩾", "")

	// During synchronized output, leaving the alternate screen loses the cursor.
	h = newHarness(t, 10, 2)
	h.write("\x1b[?2026he\x1b[1;10H\x1b[?1049h\x1b[1;2H\x1b[?1049le")
	h.write("\u0301")
	h.write("\x1b[?2026l")
	if got := h.text(10)[0]; !strings.HasPrefix(got, "e ") {
		t.Errorf("accent moved to another cell: %q", got)
	}
}

// pure returns what cvt alone shows for the same writes.
func pure(cols, rows int, chunks []string) ([]string, int) {
	vt := cvt.NewEmulator(cols, rows)
	defer func() { _ = vt.Close() }()
	for _, c := range chunks {
		_, _ = vt.WriteString(c)
	}
	buf := uv.NewScreenBuffer(cols, rows)
	vt.Draw(buf, buf.Bounds())
	lines := make([]string, rows)
	for y := range lines {
		lines[y] = buf.Lines[y].Render()
	}
	return lines, vt.CursorPosition().X
}

func TestWriteLeavesCvtBehaviour(t *testing.T) {
	for name, chunks := range map[string][]string{
		"wrap may be pending":     {"abcde", "\x1b[1;4H", "e", "\u0301"},
		"insert mode":             {"\x1b[4hxyz\rabe", "\u0301"},
		"origin and side margins": {"\x1b[?69h\x1b[3;8s\x1b[?6habe", "\u0301"},
		"origin mode":             {"\x1b[?6habe", "\u0301z"},
		"side margins":            {"\x1b[?69habe", "\u0301z"},
		"after a control":         {"ee\b", "\u0301z"},
		"after an escape":         {"e\x1bH", "\u0301z"},
		"after an OSC":            {"e\x1b]2;t\a", "\u0301z"},
		// 0x9C ends a string without any escape sequence.
		"after a DCS":  {"e\x1bPx\x9c", "\u0301z"},
		"after an APC": {"e\x1b_x\x9c", "\u0301z"},
		"after a PM":   {"e\x1b^x\x9c", "\u0301z"},
		"after a SOS":  {"e\x1bXx\x9c", "\u0301z"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, 5, 2)
			for _, c := range chunks {
				h.write(c)
			}
			want, x := pure(5, 2, chunks)
			if f := h.Frame(); !slices.Equal(f.Lines, want) || f.CursorX != x {
				t.Errorf("%q cursor %d, want %q cursor %d", f.Lines, f.CursorX, want, x)
			}
		})
	}
}

// A reset turns off the modes that stop the rejoin.
func TestWriteRejoinsAfterReset(t *testing.T) {
	for _, reset := range []string{"\x1bc", "\x1b[!p"} {
		h := newHarness(t, 10, 2)
		h.write("\x1b[4h\x1b[?69h\x1b[?6h" + reset + "abe")
		h.write("\u0301")
		h.wantText(10, "abe\u0301", "")
	}
}

func TestScrollbackIsBounded(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write(strings.Repeat("x\r\n", terminal.ScrollbackLines+100))
	if got := h.Frame().ScrollLen; got != terminal.ScrollbackLines {
		t.Errorf("history of %d lines", got)
	}
}

func TestCursorShape(t *testing.T) {
	e := New(terminal.Size{Cols: 10, Rows: 2})
	defer func() { _ = e.Close() }()
	check := func(seq string, shape terminal.CursorShape, steady bool) {
		t.Helper()
		if _, err := e.Write([]byte(seq)); err != nil {
			t.Fatal(err)
		}
		if f := e.Frame(); f.CursorShape != shape || f.CursorSteady != steady {
			t.Errorf("%q: shape %d steady %v, want %d %v", seq, f.CursorShape, f.CursorSteady, shape, steady)
		}
	}
	check("", terminal.CursorBlock, false)
	check("\x1b[2 q", terminal.CursorBlock, true)
	check("\x1b[1 q", terminal.CursorBlock, false)
	check("\x1b[3 q", terminal.CursorUnderline, false)
	check("\x1b[4 q", terminal.CursorUnderline, true)
	check("\x1b[5 q", terminal.CursorBar, false)
	check("\x1b[6 q", terminal.CursorBar, true)
	check("\x1b[0 q", terminal.CursorBlock, false)
	check("\x1b[6 q", terminal.CursorBar, true)
	check("\x1bc", terminal.CursorBlock, false)
}
