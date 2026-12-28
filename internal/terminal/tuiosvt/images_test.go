package tuiosvt

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/terminal"
)

// Palco shows no images: the CLI must see a terminal without them.
func TestNoImageSupport(t *testing.T) {
	h := newHarness(t, 10, 3)
	for _, seq := range []string{
		"\x1b_Gi=1,a=q,s=1,v=1,f=24;AAAA\x1b\\",
		"\x1b_Gi=1,a=T,s=1,v=1,f=24;AAAA\x1b\\",
		"\x1b_Gi=1,a=T,f=24;!!!\x1b\\",
		"\x1bPq#0;2;0;0;0#0~~~~-~~~~\x1b\\",
	} {
		h.write(seq)
	}
	// The next replies come alone: nothing was answered before them.
	h.write("\x1b[5n\x1b[c")
	h.expect("\x1b[0n\x1b[?62;22c")
	h.wantText(10, "", "", "")
	if f := h.Frame(); f.CursorX != 0 || f.CursorY != 0 {
		t.Errorf("cursor %d,%d", f.CursorX, f.CursorY)
	}
}

// A file the output names is not opened, and no late reply is left behind.
func TestNamedFileIsNotOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tty-graphics-protocol")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	watch, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(watch) }()
	if _, err := syscall.InotifyAddWatch(watch, path, syscall.IN_OPEN|syscall.IN_DELETE_SELF); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, 10, 3)
	name := base64.StdEncoding.EncodeToString([]byte(path))
	for _, medium := range []string{"f", "t"} {
		for _, action := range []string{"q", "T"} {
			h.write("\x1b_Gi=1,a=" + action + ",s=1,v=1,f=24,t=" + medium + ";" + name + "\x1b\\")
		}
	}
	time.Sleep(200 * time.Millisecond) // a check would run on its own goroutine
	if n, err := syscall.Read(watch, make([]byte, 4096)); err != syscall.EAGAIN {
		t.Errorf("the file was touched: %d bytes of events, %v", n, err)
	}
	h.write("\x1b[5n")
	h.expect("\x1b[0n")
}

func TestCloseDuringSendKey(t *testing.T) {
	for range 50 {
		e := New(terminal.Size{Cols: 10, Rows: 2})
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
		sending, sent := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(sent)
			for i := range 200 {
				e.SendKey(terminal.Key{Code: 'a', Text: "a"})
				if i == 5 {
					close(sending)
				}
			}
		}()
		<-sending
		_ = e.Close()
		<-sent
		<-done
	}
}

func TestResizeEndsTheHeldFrame(t *testing.T) {
	h := newHarness(t, 10, 2)
	h.write("a\x1b[?2026hb")
	h.wantText(10, "a", "")
	h.Resize(terminal.Size{Cols: 10, Rows: 2})
	h.wantText(10, "ab", "")
}

// Only an update left open at the end of a write needs a screen to be held.
func TestHeldFrameAfterUpdatesInOneWrite(t *testing.T) {
	h := newHarness(t, 10, 2)
	h.write("a\x1b[?2026hb\x1b[?2026lc\x1b[?2026hd")
	h.wantText(10, "abc", "")
	h.write("\x1b[?2026le\x1b[?2026h\x1b[?2026l\x1b[?2026hf")
	h.wantText(10, "abcde", "")
}
