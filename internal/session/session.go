package session

import (
	"crypto/rand"
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const (
	killAfter = 5 * time.Second
	// drainWait bounds the last output of an ended program, whose terminal a
	// process outside its group may keep open.
	drainWait = 500 * time.Millisecond
	// syncTimeout is how long an emulator may hold the screen back for
	// synchronized output; a frame is owed after it.
	syncTimeout = time.Second + 50*time.Millisecond
	// Bounds, in bytes, on what a screen is told back from what it sent.
	maxProgram = 256
	maxText    = 4096
)

// clip cuts s to at most n bytes of valid text, without keeping the rest.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.Clone(strings.ToValidUTF8(s[:n], ""))
}

// session is a program and the emulator that holds its screen.
type session struct {
	id      string
	program string // argv[0] and dir, as listed
	dir     string
	srv     *server
	proc    *platform.Process
	in      *queue // from the emulator to the program

	mu     sync.Mutex // serializes the emulator, except Read
	emu    terminal.Emulator
	size   terminal.Size
	fg, bg color.Color
	// dead is set before Close, or on a panic: no call reaches the emulator
	// after it. It is atomic so it can be set while a stuck call holds mu.
	dead          atomic.Bool
	emulatorClose sync.Once
	closing       sync.Once
}

func newSession(srv *server, m protocol.Msg, emu terminal.Emulator, proc *platform.Process) *session {
	return &session{
		id: rand.Text(), program: clip(m.Argv[0], maxProgram), dir: clip(m.Dir, maxText), srv: srv, proc: proc, emu: emu,
		size: terminal.Size{Cols: m.Cols, Rows: m.Rows}, in: newQueue(),
	}
}

// with runs f on the emulator, unless it is dead. A panic ends this session
// only.
func (s *session) with(f func(terminal.Emulator)) (ok bool) {
	panicked := false
	func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.dead.Load() {
			return
		}
		defer func() {
			// The value is not recorded: it may carry output or typed text.
			if recover() != nil {
				s.dead.Store(true)
				panicked = true
			}
		}()
		f(s.emu)
		ok = true
	}()
	if panicked {
		s.abort()
	}
	return ok
}

func (s *session) abort() {
	s.srv.report(s.id, "the session failed and was ended")
	s.proc.Kill()
}

func (s *session) frame() (f terminal.Frame, ok bool) {
	ok = s.with(func(e terminal.Emulator) { f = e.Frame() })
	return f, ok
}

// setColors keeps the color not informed. It runs inside with.
func (s *session) setColors(e terminal.Emulator, fg, bg color.Color) {
	if fg == nil && bg == nil {
		return
	}
	if fg != nil {
		s.fg = fg
	}
	if bg != nil {
		s.bg = bg
	}
	e.SetColors(s.fg, s.bg)
}

// close asks the program to end, and forces it after killAfter.
func (s *session) close() {
	s.closing.Do(func() {
		s.proc.Hangup()
		time.AfterFunc(killAfter, s.proc.Kill)
	})
}

// run moves bytes between the program and the emulator until the program ends,
// closes the emulator and returns the exit code and the last frame, nil if the
// emulator failed.
func (s *session) run() (code int, last *terminal.Frame) {
	go s.drain()
	go s.feed()
	read := make(chan struct{})
	go func() {
		defer close(read)
		s.read()
	}()

	code = s.proc.Wait()
	select {
	case <-read:
	case <-time.After(drainWait):
	}
	_ = s.proc.Close()
	<-read
	s.in.close()
	// The last frame is taken from here on: show the end of the output, even if
	// synchronized output was left on or the view scrolled back. CAN ends a
	// sequence the program left unfinished.
	s.with(func(e terminal.Emulator) {
		_, _ = e.Write([]byte("\x18\x1b[?2026l"))
		e.Scroll(-maxScroll)
		f := e.Frame()
		last = &f
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead.Store(true)
	s.closeEmulator()
	return code, last
}

func (s *session) read() {
	var held *time.Timer
	defer func() {
		if held != nil {
			held.Stop()
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := s.proc.Read(buf)
		if n > 0 {
			s.with(func(e terminal.Emulator) { _, _ = e.Write(buf[:n]) })
			s.srv.changed(s)
			if held == nil {
				held = time.AfterFunc(syncTimeout, func() { s.srv.changed(s) })
			} else {
				held.Reset(syncTimeout)
			}
		}
		if err != nil {
			return
		}
	}
}

// drain keeps Emulator.Read served, as input and query replies block on it.
func (s *session) drain() {
	defer func() {
		if recover() != nil {
			s.readFailed()
			s.abort()
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := s.emu.Read(buf)
		if s.in.push(buf[:n]) {
			s.srv.report(s.id, "input dropped: the program is not reading it")
		}
		if err != nil {
			return
		}
	}
}

// readFailed closes an emulator whose Read panicked. A call that is sending
// input or a reply holds mu until someone reads, and nobody will: it is released
// by closing beside it, the only call ever made without mu. Waiting for mu
// first would hang.
func (s *session) readFailed() {
	s.dead.Store(true)
	if s.mu.TryLock() {
		defer s.mu.Unlock()
	}
	s.closeEmulator()
}

func (s *session) closeEmulator() {
	s.emulatorClose.Do(func() {
		defer func() { _ = recover() }() // the session is ending either way
		_ = s.emu.Close()
	})
}

func (s *session) feed() {
	for {
		data, ok := s.in.pop()
		if !ok {
			return
		}
		_, _ = s.proc.Write(data) // fails only once the program is gone
	}
}

// maxQueued bounds the input the program has not taken; a block that would pass
// it is dropped whole and the screen is told.
const maxQueued = 64 << 20

// pasteMargin is what a paste adds to its text, plus a block read before it and
// not yet queued.
const pasteMargin = 64 << 10

// queue holds input for the program, so that a program that reads slowly, or
// asks something in the middle of a paste, blocks nothing.
type queue struct {
	mu     sync.Mutex
	ready  *sync.Cond
	data   []byte
	max    int // bytes waiting
	closed bool
	full   bool // an overflow was reported and nothing was taken since
}

func newQueue() *queue {
	q := &queue{max: maxQueued}
	q.ready = sync.NewCond(&q.mu)
	return q
}

// push queues p, and reports whether it is the first block dropped since the
// program last took input.
func (q *queue) push(p []byte) (overflowed bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	switch {
	case len(p) == 0:
	case len(q.data)+len(p) > q.max:
		overflowed, q.full = !q.full, true
	default:
		q.data = append(q.data, p...)
		q.ready.Signal()
	}
	return overflowed
}

// fits reports whether a paste of n bytes will be queued whole. push drops
// block by block, which would leave only its start or its end.
func (q *queue) fits(n int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.data)+n+pasteMargin <= q.max
}

func (q *queue) pop() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.data) == 0 && !q.closed {
		q.ready.Wait()
	}
	if q.closed {
		return nil, false
	}
	data := q.data
	q.data, q.full = nil, false
	return data, true
}

func (q *queue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
	q.ready.Signal()
}
