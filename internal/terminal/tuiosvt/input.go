package tuiosvt

import (
	"io"
	"sync"
)

// input is what Read serves: keys, pastes, mouse, focus and query replies, in
// order. The library's own pipe is not used for that: past 4 MiB it drops what
// it is given.
type input struct {
	mu      sync.Mutex
	changed sync.Cond
	data    []byte
	closed  bool
}

func newInput() *input {
	in := &input{}
	in.changed.L = &in.mu
	return in
}

// reply queues p without waiting: Write must not block on a query.
// shortcut: unbounded while nobody reads; the caller of Read always drains.
func (in *input) reply(p []byte) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.add(p)
}

// send queues p and waits until it has been read, or until Close.
func (in *input) send(p []byte) {
	if len(p) == 0 {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	in.add(p)
	for len(in.data) > 0 && !in.closed {
		in.changed.Wait()
	}
}

func (in *input) add(p []byte) {
	if len(p) > 0 && !in.closed {
		in.data = append(in.data, p...)
		in.changed.Broadcast()
	}
}

func (in *input) Read(p []byte) (int, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for len(in.data) == 0 && !in.closed {
		in.changed.Wait()
	}
	if in.closed {
		return 0, io.EOF
	}
	n := copy(p, in.data)
	if in.data = in.data[n:]; len(in.data) == 0 {
		in.data = nil
		in.changed.Broadcast()
	}
	return n, nil
}

func (in *input) close() {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.closed, in.data = true, nil
	in.changed.Broadcast()
}

// sink collects what the key encoder sends for one key. The lock is for Close,
// which may run while a key is being encoded.
type sink struct {
	mu sync.Mutex
	b  []byte
}

func (s *sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b = append(s.b, p...)
	return len(p), nil
}

// take returns what was collected and starts over.
func (s *sink) take() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.b
	s.b = nil
	return b
}
