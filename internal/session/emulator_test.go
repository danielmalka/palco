package session

import (
	"image/color"
	"io"
	"net"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// strict records every call that breaks the contract of terminal.Emulator: two
// at once (Read aside), or any after Close.
type strict struct {
	input   chan string   // unbuffered, so input blocks until read
	pasting chan struct{} // a paste is about to block
	boom    chan struct{} // closed to make Read panic; nothing is read then
	done    chan struct{} // closed by Close

	busy   atomic.Bool
	closed atomic.Bool

	mu     sync.Mutex
	faults []string
}

func newStrict(boom chan struct{}) *strict {
	return &strict{input: make(chan string), pasting: make(chan struct{}, 1), boom: boom, done: make(chan struct{})}
}

func (e *strict) fault(s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !slices.Contains(e.faults, s) {
		e.faults = append(e.faults, s)
	}
}

func (e *strict) enter(call string) (leave func()) {
	if e.closed.Load() {
		e.fault(call + " after Close")
	}
	if !e.busy.CompareAndSwap(false, true) {
		e.fault(call + " during another call")
		return func() {}
	}
	runtime.Gosched() // widen the window for another call
	return func() { e.busy.Store(false) }
}

func (e *strict) send(call, s string) {
	defer e.enter(call)()
	select {
	case e.pasting <- struct{}{}:
	default:
	}
	select {
	case e.input <- s:
	case <-e.done:
	}
}

func (e *strict) Read(p []byte) (int, error) {
	input := e.input
	if e.boom != nil {
		input = nil
	}
	select {
	case s := <-input:
		return copy(p, s), nil
	case <-e.boom:
		panic("read")
	case <-e.done:
		return 0, io.EOF
	}
}

func (e *strict) Close() error {
	// While Read is dead, closing beside a stuck call is what releases it.
	if e.boom == nil {
		defer e.enter("Close")()
	}
	if !e.closed.CompareAndSwap(false, true) {
		e.fault("Close twice")
		return nil
	}
	close(e.done)
	return nil
}

func (e *strict) Write(p []byte) (int, error) { defer e.enter("Write")(); return len(p), nil }
func (e *strict) Paste(s string)              { e.send("Paste", s) }
func (e *strict) SendKey(k terminal.Key)      { e.send("SendKey", k.Text) }
func (e *strict) SendMouse(terminal.Mouse)    { defer e.enter("SendMouse")() }
func (e *strict) Focus(bool)                  { defer e.enter("Focus")() }
func (e *strict) Resize(terminal.Size)        { defer e.enter("Resize")() }
func (e *strict) SetColors(_, _ color.Color)  { defer e.enter("SetColors")() }
func (e *strict) Scroll(int)                  { defer e.enter("Scroll")() }
func (e *strict) Frame() terminal.Frame       { defer e.enter("Frame")(); return terminal.Frame{} }
func (e *strict) Title() string               { defer e.enter("Title")(); return "" }
func (e *strict) Status() terminal.Status     { defer e.enter("Status")(); return terminal.Status{} }
func (e *strict) WantsMouse() bool            { defer e.enter("WantsMouse")(); return false }
func (e *strict) AltScreen() bool             { defer e.enter("AltScreen")(); return false }

// supervised runs a real program over e, without the socket.
func supervised(t *testing.T, e *strict, script string) (*server, *session, <-chan struct{}) {
	t.Helper()
	proc, err := platform.Start([]string{"/bin/sh", "-c", script}, t.TempDir(), []string{"PATH=/usr/bin:/bin"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proc.Kill)
	a, b := net.Pipe()
	t.Cleanup(func() { _, _ = a.Close(), b.Close() })
	srv := &server{sessions: map[string]*session{}, ended: map[string]bool{}, screen: newClient(protocol.NewConn(a))}
	s := newSession(srv, protocol.Msg{Argv: []string{"sh"}, Cols: 80, Rows: 24}, e, proc)
	srv.sessions[s.id] = s
	srv.running.Add(1)
	done := make(chan struct{})
	go func() { defer close(done); srv.supervise(s) }()
	return srv, s, done
}

func await(t *testing.T, what string, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(deadline):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// settled checks the end of a session: its last message but the list carries a
// frame if one was to be had, and nothing reaches the emulator afterwards.
func settled(t *testing.T, srv *server, s *session, e *strict, frame bool) {
	t.Helper()
	s.frame()
	if err := srv.act(srv.screen, s, protocol.Msg{Type: protocol.TypePaste, Text: "late"}); err != nil {
		t.Error(err)
	}
	var last protocol.Msg
	for len(srv.screen.out) > 0 {
		if m := <-srv.screen.out; m.Type != protocol.TypeSessions {
			last = m
		}
	}
	if last.Type != protocol.TypeExited || (last.Frame != nil) != frame {
		t.Errorf("last message %s, frame %v", last.Type, last.Frame != nil)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.faults) > 0 {
		t.Errorf("contract broken: %s", strings.Join(e.faults, ", "))
	}
}

func TestEndKeepsTheEmulatorContract(t *testing.T) {
	e := newStrict(nil)
	srv, s, done := supervised(t, e, "printf hi")
	await(t, "the end", done)
	settled(t, srv, s, e, true)
}

func TestEndWithInputInFlight(t *testing.T) {
	for range 20 {
		e := newStrict(nil)
		srv, s, done := supervised(t, e, "stty raw -echo; head -c 1 >/dev/null")
		var screen sync.WaitGroup
		for _, m := range []protocol.Msg{
			{Type: protocol.TypePaste, Text: "x\n"},
			{Type: protocol.TypeKey, Key: &terminal.Key{Text: "\n"}},
			{Type: protocol.TypeShow, Cols: 90, Rows: 30},
		} {
			screen.Go(func() {
				for {
					select {
					case <-done:
						return
					default:
						_ = srv.act(srv.screen, s, m)
						s.frame()
					}
				}
			})
		}
		await(t, "the end", done)
		screen.Wait()
		settled(t, srv, s, e, true)
	}
}

func TestReadPanicWithAStuckPaste(t *testing.T) {
	boom := make(chan struct{})
	e := newStrict(boom)
	srv, s, done := supervised(t, e, "exec sleep 30")
	pasted, framed := make(chan struct{}), make(chan struct{})
	go func() { defer close(pasted); s.with(func(em terminal.Emulator) { em.Paste("stuck") }) }()
	await(t, "the paste", e.pasting)
	go func() { defer close(framed); s.frame() }() // waits for the stuck paste
	close(boom)
	await(t, "the paste to be released", pasted)
	await(t, "the frame", framed)
	await(t, "the end", done)
	settled(t, srv, s, e, false)
}

// Input over the queue's limit is dropped, and the screen is told once each
// time it overflows.
func TestInputOverflowIsReportedOnce(t *testing.T) {
	if got := newQueue().max; got != 64<<20 {
		t.Fatalf("limit of %d bytes", got)
	}
	e := newStrict(nil)
	dir := t.TempDir()
	srv, s, done := supervised(t, e, "cd "+dir+"; stty raw -echo; : > ready; head -c 2 > got; exec sleep 30")
	s.in.mu.Lock()
	s.in.max = 10
	s.in.mu.Unlock()
	waitFor(t, "raw mode", exists(filepath.Join(dir, "ready")))
	// Keys, as a paste that does not fit is refused before the queue.
	typed := func(text string) {
		if err := srv.act(srv.screen, s, protocol.Msg{Type: protocol.TypeKey, Key: &terminal.Key{Text: text}}); err != nil {
			t.Fatal(err)
		}
	}
	reported := func() {
		t.Helper()
		select {
		case m := <-srv.screen.out:
			if m.Type != protocol.TypeError || m.ID != s.id || m.Text == "" {
				t.Fatalf("got %+v", m)
			}
		case <-time.After(deadline):
			t.Fatal("overflow not reported")
		}
	}
	big := strings.Repeat("x", 11)
	typed(big)
	reported()
	typed(big)  // still the same overflow
	typed("ok") // returns only after the block before it was handled
	if n := len(srv.screen.out); n != 0 {
		t.Fatalf("%d more reports of one overflow", n)
	}
	if got := readFile(t, filepath.Join(dir, "got")); got != "ok" {
		t.Errorf("program got %q", got)
	}
	typed(big)
	reported()
	if _, ok := s.frame(); !ok {
		t.Error("the session did not survive")
	}
	s.close()
	await(t, "the end", done)
}
