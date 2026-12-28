package tuiosvt

import (
	"bytes"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/terminal"
)

func TestResizeReturnsToTheBottom(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 30))
	for _, size := range []terminal.Size{{Cols: 30, Rows: 4}, {Cols: 30, Rows: 4}} {
		h.Scroll(10)
		h.Resize(size)
		if f := h.Frame(); f.ScrollOffset != 0 || !f.CursorVisible {
			t.Errorf("%v: offset=%d visible=%v", size, f.ScrollOffset, f.CursorVisible)
		}
		h.wantText(30, "line 26", "line 27", "line 28", "line 29")
	}
}

func TestResetReturnsToTheBottom(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 30))
	h.Scroll(10)
	h.write("\x1bc")
	if f := h.Frame(); f.ScrollOffset != 0 || !f.CursorVisible {
		t.Errorf("offset=%d visible=%v", f.ScrollOffset, f.CursorVisible)
	}
}

func TestScrollIgnoredOnTheAlternateScreen(t *testing.T) {
	h := newHarness(t, 20, 4)
	h.write("line 00" + numbered(1, 30) + "\x1b[?1049h")
	h.Scroll(10)
	h.write("\x1b[?1049l")
	if o := h.Frame().ScrollOffset; o != 0 {
		t.Errorf("offset=%d after the alternate screen", o)
	}
}

func TestEnterFollowsLineFeedMode(t *testing.T) {
	h := newHarness(t, 20, 2)
	enter := terminal.Key{Code: uv.KeyEnter}
	h.write("\x1b[20h")
	h.SendKey(enter)
	h.expect("\r\n")
	h.write("\x1b[20l")
	h.SendKey(enter)
	h.expect("\r")
}

// The frame held during synchronized output is the screen as the update opened.
func TestHeldFrameIsTheScreenAtTheOpening(t *testing.T) {
	h := newHarness(t, 10, 3)
	h.write("old")
	h.Frame()
	h.write("\r\nnew1\r\nnew2\x1b[?2026h\x1b[2J\x1b[Hpartial")
	h.wantText(10, "old", "new1", "new2")
	h.write("\x1b[?2026h more")
	h.wantText(10, "old", "new1", "new2")
	h.write("\x1b[?2026l")
	h.wantText(10, "partial mo", "re", "")
}

// Input is never dropped: the caller waits for the reader, however much there
// is, and a reply never makes Write wait.
func TestLargeInputIsNotLost(t *testing.T) {
	e := New(terminal.Size{Cols: 20, Rows: 5})
	big := func(c string) string { return strings.Repeat(c, 6<<20) }
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		if _, err := e.Write([]byte("\x1b[?1000h\x1b[?1006h\x1b[5n")); err != nil {
			t.Error(err)
		}
		e.Paste(big("a"))
		e.Paste(big("b"))
		e.SendKey(terminal.Key{Code: uv.KeyUp})
		e.SendMouse(terminal.Mouse{Button: 1})
		e.Paste(big("c"))
		if _, err := e.Write([]byte("\x1b[5n")); err != nil {
			t.Error(err)
		}
	}()
	want := "\x1b[0n" + big("a") + big("b") + "\x1b[A\x1b[<0;1;1M" + big("c") + "\x1b[0n"
	var got bytes.Buffer
	buf := make([]byte, 32<<10)
	timeout := time.AfterFunc(30*time.Second, func() { _ = e.Close() })
	defer timeout.Stop()
	for reads := 0; got.Len() < len(want); reads++ {
		if reads%100 == 0 {
			time.Sleep(time.Millisecond) // a slow program
		}
		n, err := e.Read(buf)
		if err != nil {
			t.Fatalf("read %d of %d bytes: %v", got.Len(), len(want), err)
		}
		got.Write(buf[:n])
	}
	if got.String() != want {
		t.Errorf("read %d bytes, not the %d sent in order", got.Len(), len(want))
	}
	<-sent
	_ = e.Close()
}

// As with cvt, input waits for a reader; Close releases it. Replies do not wait.
func TestCloseReleasesBlockedInput(t *testing.T) {
	for name, send := range map[string]func(terminal.Emulator){
		"paste": func(e terminal.Emulator) { e.Paste("p") },
		"key":   func(e terminal.Emulator) { e.SendKey(terminal.Key{Code: uv.KeyUp}) },
	} {
		t.Run(name, func(t *testing.T) {
			e := New(terminal.Size{Cols: 10, Rows: 2})
			for range 100 {
				if _, err := e.Write([]byte("\x1b[c")); err != nil {
					t.Fatal(err)
				}
			}
			sent := make(chan struct{})
			go func() { defer close(sent); send(e) }()
			select {
			case <-sent:
				t.Fatal("input did not wait for a reader")
			case <-time.After(50 * time.Millisecond):
			}
			if err := e.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-sent:
			case <-time.After(readDeadline):
				t.Fatal("Close did not release the input")
			}
			send(e) // after Close nothing waits
		})
	}
}
