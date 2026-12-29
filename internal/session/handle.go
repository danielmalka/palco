package session

import (
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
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
	if m.Type == protocol.TypeReport {
		srv.takeReport(m)
		return
	}
	if m.Type == protocol.TypeAsked {
		srv.takeAsked(m)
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
	// Close of an entry of the list from before a restart dismisses it.
	if m.Type == protocol.TypeClose && s == nil && srv.dismiss(m.ID) {
		return
	}

	var err error
	switch m.Type {
	case protocol.TypeOpen:
		if needsAlias(m) {
			srv.openAlias(c, m)
		} else {
			err = srv.open(c, m, srv.pending(), nil)
		}
	case protocol.TypeResume:
		err = srv.resume(c, m)
	case protocol.TypeCancel:
		srv.cancelOpens(c)
		if m.Code == protocol.Leaving {
			srv.mu.Lock()
			defer srv.mu.Unlock()
			srv.quitting = true
			srv.leaveIfIdle()
		}
	case protocol.TypeHistory:
		srv.search(c, m.Text)
	case protocol.TypeWatch:
		srv.mu.Lock()
		defer srv.mu.Unlock()
		c.watching = m.Text
	case protocol.TypeShow, protocol.TypeKey, protocol.TypePaste, protocol.TypeMouse,
		protocol.TypeFocus, protocol.TypeScroll, protocol.TypeClose,
		protocol.TypeBackground, protocol.TypePeek, protocol.TypeRequest:
		switch {
		case s != nil:
			err = srv.act(c, s, m)
		case m.Type == protocol.TypeRequest:
			// Ended meanwhile: nothing of it waits.
			c.push(protocol.Msg{Type: protocol.TypeRequest, ID: clip(m.ID, maxProgram)})
		case !ended || m.Type == protocol.TypeShow || m.Type == protocol.TypePeek:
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
	srv.quitting = false // a window that comes after wants the process
	c.push(srv.list())
	// Connect hands on the sessions only: the rest comes in a list after it.
	if len(srv.activity) > 0 || len(srv.past) > 0 {
		c.relist()
	}
	srv.tellUnsent()
}

// list is the sessions message. The caller holds mu.
func (srv *server) list() protocol.Msg {
	m := protocol.Msg{Type: protocol.TypeSessions, Protocol: protocol.Version, Activity: slices.Clone(srv.activity)}
	for _, s := range srv.sessions {
		info := protocol.SessionInfo{
			ID: s.id, Program: s.program, Dir: s.dir, Path: s.path, Started: s.started, Background: s.background,
			State: s.report.State, Busy: s.report.Busy, Topic: cmp.Or(s.told.topic, s.report.topic),
			Model: s.told.model, Used: s.told.used, Window: s.told.window, Percent: s.told.percent,
			Note: s.report.Note,
		}
		info.Done, info.Total, info.Tasks = s.progress()
		if n := s.asks.count(s.report.State); n > 0 {
			info.Requests, info.Asked = n, s.asks.changed
		}
		m.Sessions = append(m.Sessions, info)
	}
	for _, e := range srv.past {
		p := shown(e)
		p.Resumable, p.Dir = resumable(e), plain(clip(e.Dir, maxText))
		m.Past = append(m.Past, p)
	}
	return m
}

// notify sends the list to the screen, after a change. The caller holds mu.
func (srv *server) notify() {
	if srv.screen != nil {
		srv.screen.push(srv.list())
	}
}

// reported keeps what s says about itself. The list that carries it is built
// when it can be sent, so a program that changes it without pause fills no queue.
func (srv *server) reported(s *session, r report) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.sessions[s.id] == s {
		what := happened(s.report.State, r.State)
		srv.record(s, what)
		srv.alert(s, what)
		// Of a shell only the exit counts: anything in it may say it is done.
		if what == finished && provider.Of(s.program) != provider.Shell {
			srv.alertFinished(s)
		}
	}
	before := s.report
	if r.topic != "" {
		s.named = r.topic
		if srv.sessions[s.id] == s {
			srv.retitle(s)
		}
	}
	s.report = r
	s.asks.state(before.State, r.State)
	if r.thread != "" {
		srv.follow(s, r.thread)
	}
	// The file has something new when Codex comes to rest or waits, when the
	// count of tasks changes, and when the conversation is another.
	rests := r.State == "done" || r.State == "idle" || r.State == "blocked"
	if rests && r.State != before.State || r.thread != before.thread || r.done != before.done || r.total != before.total {
		srv.refresh(s)
	}
	if srv.screen != nil && srv.sessions[s.id] == s {
		srv.screen.relist()
	}
}

// peek answers apart from the reader, so that a session whose emulator is stuck
// holds back no message to the others. One is on its way per session, so
// repeating it piles nothing up.
func (srv *server) peek(c *client, s *session) {
	if !s.peeking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		text, ok := s.peek()
		srv.mu.Lock()
		defer srv.mu.Unlock()
		// Before the reply, so that a peek asked on seeing it is not dropped.
		s.peeking.Store(false)
		switch {
		case srv.screen != c: // another window took over: it did not ask
		case ok:
			c.push(protocol.Msg{Type: protocol.TypePeek, ID: s.id, Text: text})
		default:
			c.fail(s.id, "unknown session")
		}
	}()
}

// reserve counts an open in flight, which shutdown waits for and which takes
// one of the maxSessions places. None starts once the process is leaving. The
// caller ends it with release.
func (srv *server) reserve() error {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	switch {
	case srv.closing:
		return errors.New("the background process is leaving")
	case len(srv.sessions)+srv.starting >= maxSessions:
		// Shown to the user as it is.
		return fmt.Errorf("limite de %d sessões abertas; encerre uma para abrir outra", maxSessions)
	}
	srv.starting++
	srv.opening.Add(1)
	return nil
}

func (srv *server) release() {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	srv.starting--
	srv.opening.Done()
}

// act applies a message to a live session.
func (srv *server) act(c *client, s *session, m protocol.Msg) error {
	var apply func(terminal.Emulator)
	switch m.Type {
	case protocol.TypeClose:
		s.asked.Store(true) // before the end it causes
		s.close()
		return nil
	case protocol.TypeShow:
		return srv.show(c, s, m)
	case protocol.TypeBackground:
		srv.mu.Lock()
		defer srv.mu.Unlock()
		if srv.sessions[s.id] == s { // not ended meanwhile
			s.background = m.Background
			srv.notify()
		}
		return nil
	case protocol.TypePeek:
		srv.peek(c, s)
		return nil
	case protocol.TypeRequest:
		srv.requests(c, s)
		return nil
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
