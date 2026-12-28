package tuiosvt

import (
	"image/color"
	"runtime"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/terminal"
)

func TestOverline(t *testing.T) {
	t.Skip("library failure: tuios.dev/vt v0.3.3 drops SGR 53/55, uv.Style has no overline (csi_sgr.go:261)")
}

func TestReadDeliversAttributeReplies(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write("\x1b[c")
	h.expect("\x1b[?62;22c")
	h.write("\x1b[>c")
	h.expect("\x1b[>1;10;0c")
}

func TestKeysFollowTheKeyboardProtocols(t *testing.T) {
	h := newHarness(t, 20, 5)
	enter := terminal.Key{Code: uv.KeyEnter, Mod: int(uv.ModShift)}
	h.write("\x1b[>1u") // kitty
	h.SendKey(enter)
	h.expect("\x1b[13;2u")
	h.write("\x1b[<u\x1b[>4;2m") // modifyOtherKeys
	h.SendKey(enter)
	h.expect("\x1b[27;2;13~")
	h.write("\x1b[>4m\x1b=")
	h.SendKey(terminal.Key{Code: uv.KeyKpEnter})
	h.expect("\x1bOM")
	h.write("\x1b>")
	h.SendKey(terminal.Key{Code: uv.KeyKpEnter})
	h.expect("\r")
}

// Keys take another path into Read than pastes and replies.
func TestInputKeepsItsOrder(t *testing.T) {
	h := newHarness(t, 20, 5)
	var want strings.Builder
	for range 200 {
		h.SendKey(terminal.Key{Code: 'a', Text: "a"})
		h.Paste("p")
		h.write("\x1b[5n")
		want.WriteString("ap\x1b[0n")
	}
	h.expect(want.String())
}

func TestGuestColorsArePainted(t *testing.T) {
	h := newHarness(t, 4, 2)
	h.SetColors(color.RGBA{1, 2, 3, 0xff}, color.RGBA{4, 5, 6, 0xff})
	h.write("\x1b]11;#ff0000\x07a")
	for _, l := range h.Frame().Lines {
		if !strings.Contains(l, "48;2;255;0;0") {
			t.Errorf("no background in %q", l)
		}
	}
}

func TestSynchronizedOutputHoldsTheFrame(t *testing.T) {
	h := newHarness(t, 10, 2)
	h.write("a")
	h.wantText(10, "a", "")
	h.write("\x1b[?2026hbbb")
	h.wantText(10, "a", "")
	h.write("\x1b[?2026l")
	h.wantText(10, "abbb", "")
}

func TestOneCellWithHistory(t *testing.T) {
	h := newHarness(t, 20, 5)
	h.write(numbered(0, 40) + "\r\n日👍e\u0301")
	h.Scroll(1000)
	for _, size := range []terminal.Size{{Cols: 1, Rows: 1}, {Cols: 2, Rows: 1}, {Cols: 1, Rows: 4}, {Cols: 30, Rows: 6}} {
		h.Resize(size)
		h.Scroll(3)
		f := h.Frame()
		if len(f.Lines) != size.Rows || f.ScrollOffset > f.ScrollLen {
			t.Fatalf("%v: %d lines, offset %d of %d", size, len(f.Lines), f.ScrollOffset, f.ScrollLen)
		}
		h.text(size.Cols)
		h.write("\r\n日x")
		h.text(size.Cols)
	}
}

func TestClearedHistoryEndsTheScroll(t *testing.T) {
	h := newHarness(t, 10, 2)
	h.write(numbered(0, 10))
	h.Scroll(5)
	h.write("\x1b[3J")
	if f := h.Frame(); f.ScrollOffset != 0 || f.ScrollLen != 0 || !f.CursorVisible {
		t.Errorf("offset=%d len=%d visible=%v", f.ScrollOffset, f.ScrollLen, f.CursorVisible)
	}
}

func TestStylesAreKept(t *testing.T) {
	h := newHarness(t, 20, 2)
	in := "\x1b[1ma\x1b[2mb\x1b[m\x1b[3mc\x1b[5md\x1b[7me\x1b[8mf\x1b[9mg\x1b[m" +
		"\x1b[4:5;58;5;3mh\x1b[m\x1b[38;5;200;48;2;1;2;3mi"
	h.write(in)
	want, got := uv.NewScreenBuffer(20, 1), uv.NewScreenBuffer(20, 1)
	uv.NewStyledString(in).Draw(want, want.Bounds())
	uv.NewStyledString(h.Frame().Lines[0]).Draw(got, got.Bounds())
	for x := range 20 {
		if a, b := got.CellAt(x, 0), want.CellAt(x, 0); !a.Equal(b) {
			t.Errorf("column %d: %+v, want %+v", x, a, b)
		}
	}
}

// The background process makes every call but Read from one goroutine.
func TestSerialCallsBesideRead(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 20 {
		e := New(terminal.Size{Cols: 20, Rows: 5})
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := make([]byte, 64)
			for {
				if _, err := e.Read(buf); err != nil {
					return
				}
			}
		}()
		for i := range 20 {
			if _, err := e.Write([]byte("x\x1b[6n\x1b[?1h\r\n")); err != nil {
				t.Fatal(err)
			}
			e.SendKey(terminal.Key{Code: uv.KeyUp})
			e.Paste("p")
			e.Focus(i%2 == 0)
			e.SendMouse(terminal.Mouse{Button: 1})
			e.SetColors(color.White, color.Black)
			e.Resize(terminal.Size{Cols: 10 + i, Rows: 3})
			e.Scroll(1)
			_ = e.Frame()
		}
		if err := e.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(readDeadline):
			t.Fatal("Read did not return after Close")
		}
	}
	for end := time.Now().Add(readDeadline); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d goroutines, started with %d", runtime.NumGoroutine(), before)
		}
	}
}
