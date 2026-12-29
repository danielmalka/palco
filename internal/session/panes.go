package session

import (
	"errors"
	"fmt"
	"slices"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// pane is a session in view. due is that it changed since its last frame.
type pane struct {
	s   *session
	due bool
}

// show puts in view the sessions of m, and only them. An error is of the whole
// message and nothing was changed by it.
func (srv *server) show(c *client, m protocol.Msg) error {
	if len(m.Beside) >= protocol.MaxPanes {
		return fmt.Errorf("more than %d sessions in view", protocol.MaxPanes)
	}
	if len(m.Layout) > protocol.MaxLayout {
		return fmt.Errorf("layout over %d bytes", protocol.MaxLayout)
	}
	asked := append([]protocol.Pane{{ID: m.ID, Cols: m.Cols, Rows: m.Rows}}, m.Beside...)
	for i, p := range asked {
		if err := checkSize(p.Cols, p.Rows); err != nil {
			return err
		}
		if slices.ContainsFunc(asked[:i], func(q protocol.Pane) bool { return q.ID == p.ID }) {
			return errors.New("the same session twice in view")
		}
	}
	fg, bg, err := parseColors(m.Fg, m.Bg)
	if err != nil {
		return err
	}
	restyled := map[*session]bool{} // resized or recolored: owed a frame
	for _, p := range asked {
		srv.mu.Lock()
		s := srv.sessions[p.ID]
		srv.mu.Unlock()
		if s == nil {
			continue
		}
		size := terminal.Size{Cols: p.Cols, Rows: p.Rows}
		s.with(func(e terminal.Emulator) {
			// Resizing returns a scrolled view to the bottom.
			if size != s.size {
				s.size = size
				e.Resize(size)
				_ = s.proc.Resize(size.Cols, size.Rows) // fails only once the program is gone
				restyled[s] = true
			}
			if s.setColors(e, fg, bg) {
				restyled[s] = true
			}
		})
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.screen != c { // replaced meanwhile
		return nil
	}
	// The window has the frame of a pane that stayed as it was.
	before := c.shown
	c.shown = nil
	for i, p := range asked {
		if s := srv.sessions[p.ID]; s != nil {
			was := slices.IndexFunc(before, func(q pane) bool { return q.s == s })
			c.shown = append(c.shown, pane{s: s, due: was < 0 || before[was].due || restyled[s]})
		} else if i > 0 { // the one of ID was live just now: its exit is on its way
			c.fail(p.ID, "unknown session")
		}
	}
	srv.layout = m.Layout
	c.redraw()
	return nil
}

// shows reports that s is in view. The caller holds server.mu.
func (c *client) shows(s *session) bool {
	return slices.ContainsFunc(c.shown, func(p pane) bool { return p.s == s })
}

// hide takes s, which ended, out of view. The caller holds server.mu.
func (c *client) hide(s *session) {
	c.shown = slices.DeleteFunc(c.shown, func(p pane) bool { return p.s == s })
}

// changed asks for a frame of s if it is in view.
func (srv *server) changed(s *session) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.screen == nil {
		return
	}
	for i := range srv.screen.shown {
		if p := &srv.screen.shown[i]; p.s == s {
			p.due = true
			srv.screen.redraw()
		}
	}
}

// sendFrames sends a frame of each session in view that changed.
func (c *client) sendFrames(srv *server) error {
	var due []*session
	srv.mu.Lock()
	for i := range c.shown {
		if p := &c.shown[i]; p.due {
			// Before the frame is taken: a change after it asks for another.
			p.due = false
			due = append(due, p.s)
		}
	}
	srv.mu.Unlock()
	for _, s := range due {
		if err := c.sendFrame(s); err != nil {
			return err
		}
	}
	return nil
}

func (c *client) sendFrame(s *session) error {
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
