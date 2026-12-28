package session

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const (
	maxSide    = 1000 // cells on each axis
	wheelLines = 3
	maxScroll  = 1 << 20
	// Buttons of the wheel, as numbered by terminal.Mouse.
	wheelUp, wheelDown = 4, 5
)

// handle acts on one message. What it receives is not trusted.
func (srv *server) handle(c *client, m protocol.Msg) {
	if m.Type == protocol.TypeHello {
		srv.hello(c)
		return
	}
	if !c.greeted {
		c.fail(m.ID, "say hello first")
		return
	}
	srv.mu.Lock()
	current := srv.screen == c
	s, ended := srv.sessions[m.ID], srv.ended[m.ID]
	srv.mu.Unlock()
	if !current { // replaced, on its way out
		return
	}

	var err error
	switch m.Type {
	case protocol.TypeOpen:
		err = srv.open(c, m)
	case protocol.TypeShow, protocol.TypeKey, protocol.TypePaste, protocol.TypeMouse,
		protocol.TypeFocus, protocol.TypeScroll, protocol.TypeClose:
		switch {
		case s != nil:
			err = srv.act(c, s, m)
		case !ended || m.Type == protocol.TypeShow:
			err = errors.New("unknown session")
		}
	default:
		err = errors.New("unknown message type")
	}
	if err != nil {
		c.fail(m.ID, err.Error())
	}
}

// hello makes c the screen, replacing the one before, and lists the sessions.
func (srv *server) hello(c *client) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if c.replaced { // a hello it had sent before being told
		return
	}
	if old := srv.screen; old != nil && old != c {
		old.shown, old.replaced = nil, true
		old.push(protocol.Msg{Type: protocol.TypeReplaced})
		old.finish()
	}
	srv.screen, c.greeted = c, true
	c.push(srv.list())
}

// list is the sessions message. The caller holds mu.
func (srv *server) list() protocol.Msg {
	m := protocol.Msg{Type: protocol.TypeSessions, Protocol: protocol.Version}
	for _, s := range srv.sessions {
		m.Sessions = append(m.Sessions, protocol.SessionInfo{ID: s.id, Program: s.program, Dir: s.dir})
	}
	return m
}

// reserve counts an open in flight, which shutdown waits for. None starts once
// the process is leaving.
func (srv *server) reserve() bool {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.closing {
		return false
	}
	srv.opening.Add(1)
	return true
}

func (srv *server) open(c *client, m protocol.Msg) error {
	if err := checkSize(m.Cols, m.Rows); err != nil {
		return err
	}
	if len(m.Argv) == 0 || m.Argv[0] == "" {
		return errors.New("no program to run")
	}
	if info, err := os.Stat(m.Dir); err != nil || !info.IsDir() || !filepath.IsAbs(m.Dir) {
		return errors.New("the directory must be an existing absolute path")
	}
	fg, bg, err := parseColors(m.Fg, m.Bg)
	if err != nil {
		return err
	}
	newEmulator, ok := Emulators[m.Emulator]
	if !ok {
		return errors.New("unknown emulator")
	}
	if !srv.reserve() {
		return errors.New("the background process is leaving")
	}
	defer srv.opening.Done()
	proc, err := platform.Start(m.Argv, m.Dir, m.Env, m.Cols, m.Rows)
	if err != nil {
		return err
	}
	emu, err := build(newEmulator, terminal.Size{Cols: m.Cols, Rows: m.Rows})
	if err != nil {
		proc.Kill()
		proc.Wait()
		_ = proc.Close()
		return err
	}
	s := newSession(srv, m, emu, proc)
	// Nothing reads Emulator yet: setting colors sends nothing before the
	// program has asked for reports.
	s.with(func(e terminal.Emulator) { s.setColors(e, fg, bg) })

	srv.mu.Lock()
	defer srv.mu.Unlock()
	srv.sessions[s.id] = s
	srv.running.Add(1)
	c.push(protocol.Msg{Type: protocol.TypeOpened, ID: s.id})
	go srv.supervise(s)
	// A screen that took over meanwhile got a list without this session.
	if srv.screen != nil && srv.screen != c {
		srv.screen.push(srv.list())
	}
	return nil
}

func build(newEmulator func(terminal.Size) terminal.Emulator, size terminal.Size) (e terminal.Emulator, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the emulator failed to start")
		}
	}()
	return newEmulator(size), nil
}

// act applies a message to a live session.
func (srv *server) act(c *client, s *session, m protocol.Msg) error {
	var apply func(terminal.Emulator)
	switch m.Type {
	case protocol.TypeClose:
		s.close()
		return nil
	case protocol.TypeShow:
		return srv.show(c, s, m)
	case protocol.TypeKey:
		if m.Key == nil {
			return errors.New("no key")
		}
		apply = func(e terminal.Emulator) { e.SendKey(*m.Key) }
	case protocol.TypePaste:
		return srv.paste(s, m.Text)
	case protocol.TypeMouse:
		ev := m.Mouse
		if ev == nil || ev.Kind < terminal.MousePress || ev.Kind > terminal.MouseWheel ||
			ev.X < 0 || ev.X >= maxSide || ev.Y < 0 || ev.Y >= maxSide {
			return errors.New("invalid mouse event")
		}
		apply = func(e terminal.Emulator) { mouse(e, *ev) }
	case protocol.TypeFocus:
		apply = func(e terminal.Emulator) { e.Focus(m.Focused) }
	case protocol.TypeScroll:
		apply = func(e terminal.Emulator) { e.Scroll(max(-maxScroll, min(m.Delta, maxScroll))) }
	}
	s.with(apply)
	srv.changed(s)
	return nil
}

// paste gives the program the whole text or none of it. The room is checked
// with the emulator held, so that no reply takes it meanwhile.
func (srv *server) paste(s *session, text string) error {
	refused := false
	s.with(func(e terminal.Emulator) {
		if refused = !s.in.fits(len(text)); !refused {
			e.Paste(text)
		}
	})
	if refused {
		return errors.New("paste refused: the program is not reading its input")
	}
	srv.changed(s)
	return nil
}

// mouse gives the wheel to the program if it asked for the mouse or owns the
// whole screen, and scrolls the history otherwise.
func mouse(e terminal.Emulator, m terminal.Mouse) {
	if m.Kind != terminal.MouseWheel || e.WantsMouse() || e.AltScreen() {
		e.SendMouse(m)
		return
	}
	switch m.Button {
	case wheelUp:
		e.Scroll(wheelLines)
	case wheelDown:
		e.Scroll(-wheelLines)
	}
}

func (srv *server) show(c *client, s *session, m protocol.Msg) error {
	if err := checkSize(m.Cols, m.Rows); err != nil {
		return err
	}
	fg, bg, err := parseColors(m.Fg, m.Bg)
	if err != nil {
		return err
	}
	size := terminal.Size{Cols: m.Cols, Rows: m.Rows}
	s.with(func(e terminal.Emulator) {
		// Resizing returns a scrolled view to the bottom.
		if size != s.size {
			s.size = size
			e.Resize(size)
			_ = s.proc.Resize(size.Cols, size.Rows) // fails only once the program is gone
		}
		s.setColors(e, fg, bg)
	})
	srv.mu.Lock()
	defer srv.mu.Unlock()
	c.shown = s
	c.redraw()
	return nil
}

func checkSize(cols, rows int) error {
	if cols < 1 || cols > maxSide || rows < 1 || rows > maxSide {
		return fmt.Errorf("size %dx%d outside 1 to %d", cols, rows, maxSide)
	}
	return nil
}

// parseColors reads #rrggbb colors; an empty one is not informed and nil.
func parseColors(fg, bg string) (color.Color, color.Color, error) {
	f, err := parseColor(fg)
	if err != nil {
		return nil, nil, err
	}
	b, err := parseColor(bg)
	return f, b, err
}

func parseColor(s string) (color.Color, error) {
	if s == "" {
		return nil, nil
	}
	digits, ok := strings.CutPrefix(s, "#")
	rgb, err := hex.DecodeString(digits)
	if !ok || err != nil || len(rgb) != 3 {
		return nil, errors.New("a color must be #rrggbb")
	}
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 0xff}, nil
}
