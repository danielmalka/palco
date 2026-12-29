package session

import (
	"errors"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
)

const (
	frameEvery = 16 * time.Millisecond
	// flushWait bounds the last messages to a connection being closed.
	flushWait = time.Second
	outbox    = 256
)

// client is one connection. Its writer is the only sender, so a slow screen
// holds back nothing but itself.
type client struct {
	conn  *protocol.Conn
	out   chan protocol.Msg
	dirty chan struct{} // the shown session changed
	stale chan struct{} // what a session says of itself changed
	shown *session      // guarded by server.mu
	// watching is the session the window says is looked at, empty until it says;
	// guarded by server.mu.
	watching string
	greeted  bool // used by the reader only
	// The search of the history, guarded by server.mu.
	searching bool
	query     *string // asked while one ran
	// replaced is guarded by server.mu: a screen that was taken over is not
	// heard again.
	replaced bool
}

func newClient(conn *protocol.Conn) *client {
	return &client{conn: conn, out: make(chan protocol.Msg, outbox), dirty: make(chan struct{}, 1), stale: make(chan struct{}, 1)}
}

// push queues a message without blocking; a connection that lets the queue fill
// is dropped.
func (c *client) push(m protocol.Msg) {
	select {
	case c.out <- m:
	default:
		_ = c.conn.Close()
	}
}

func (c *client) fail(id, text string) {
	// The text and id may echo what was sent; a reply too large would cut the
	// connection.
	c.push(protocol.Msg{Type: protocol.TypeError, ID: clip(id, maxProgram), Text: clip(text, maxText)})
}

// finish closes the connection after what is queued.
func (c *client) finish() {
	_ = c.conn.SetWriteDeadline(time.Now().Add(flushWait))
	c.push(protocol.Msg{}) // the empty message ends the writer
}

func (c *client) redraw() {
	select {
	case c.dirty <- struct{}{}:
	default:
	}
}

func (c *client) relist() {
	select {
	case c.stale <- struct{}{}:
	default:
	}
}

// write sends queued messages and, each frameEvery, at most one frame and one
// list of what changed by itself. Both are taken when it can be sent, so it is always the newest one.
func (c *client) write(srv *server) {
	defer func() { _ = c.conn.Close() }()
	var due <-chan time.Time
	var last time.Time
	stale := false
	arm := func() {
		if due == nil {
			due = time.After(time.Until(last.Add(frameEvery)))
		}
	}
	for {
		select {
		case <-c.dirty:
			arm()
		case <-c.stale:
			stale = true
			arm()
		case <-due:
			due, last = nil, time.Now()
			if stale {
				stale = false
				if !c.sendList(srv) {
					return
				}
			}
			if c.sendFrame(srv) != nil {
				return
			}
		case m := <-c.out:
			if m.Type == "" {
				return
			}
			if c.send(m) != nil {
				return
			}
		}
	}
}

// send sends m, leaving out a last frame too large to send.
func (c *client) send(m protocol.Msg) error {
	err := c.conn.Send(m)
	if errors.Is(err, protocol.ErrTooLarge) && m.Frame != nil {
		m.Frame = nil
		return c.conn.Send(m)
	}
	return err
}

// sendList sends the sessions as they are now, after what was queued before,
// such as the exit of a session the list no longer has. It reports whether the
// connection goes on.
func (c *client) sendList(srv *server) bool {
	srv.mu.Lock()
	list, current, queued := srv.list(), srv.screen == c, len(c.out)
	srv.mu.Unlock()
	for range queued {
		if m := <-c.out; m.Type == "" || c.send(m) != nil {
			return false
		}
	}
	return !current || c.send(list) == nil
}

// sendFrame sends the frame of the shown session, if any.
func (c *client) sendFrame(srv *server) error {
	srv.mu.Lock()
	s := c.shown
	srv.mu.Unlock()
	if s == nil {
		return nil
	}
	frame, ok := s.frame()
	if !ok {
		return nil
	}
	err := c.conn.Send(protocol.Msg{Type: protocol.TypeFrame, ID: s.id, Frame: &frame})
	if errors.Is(err, protocol.ErrTooLarge) {
		return c.conn.Send(protocol.Msg{Type: protocol.TypeError, ID: s.id, Text: "frame too large to send"})
	}
	return err
}
