package session

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/platform"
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
		protocol.TypeBackground, protocol.TypePeek:
		switch {
		case s != nil:
			err = srv.act(c, s, m)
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

// open starts the program of m, unless cancel is closed first. from is the
// session of the history it opens again, nil for a new one.
func (srv *server) open(c *client, m protocol.Msg, cancel <-chan struct{}, from *history.Entry) error {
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
	if err := srv.reserve(); err != nil {
		return err
	}
	// Deferred first, so that it runs after mu is unlocked below. Until then the
	// new session also counts as starting, which only errs on the refusing side.
	defer srv.release()
	typed := m.Argv[0]
	if m.Argv, err = resolve(m, cancel); err != nil {
		return err
	}
	if from != nil {
		if m.Argv, err = again(m.Argv, *from); err != nil {
			return err
		}
	}
	id := rand.Text()
	// Before the program starts, which may report at once. It runs after mu is
	// unlocked below.
	srv.expect(id)
	defer srv.forget(id)
	argv, env, opts, warnings := launch(id, m)
	if dropped(cancel) { // the program does not even start
		return errCancelled
	}
	proc, err := platform.Start(argv, m.Dir, env, m.Cols, m.Rows)
	if err != nil {
		return err
	}
	emu, err := build(terminal.Size{Cols: m.Cols, Rows: m.Rows})
	if err != nil {
		proc.Kill()
		proc.Wait()
		_ = proc.Close()
		return err
	}
	s := newSession(srv, m, emu, proc)
	s.id = id // the one its program was given
	s.options = opts
	s.folder, s.from, s.opened = m.Dir, from, time.Now()
	if real, err := filepath.EvalSymlinks(m.Dir); err == nil && real != m.Dir {
		s.real = real
	}
	if oneProgram(typed) {
		s.typed = typed
	}
	// Known at once, unless a change of it could not be seen.
	if from != nil && opts.tracked && resumable(*from) {
		s.thread = from.Thread
	}
	// Nothing reads Emulator yet: setting colors sends nothing before the
	// program has asked for reports.
	s.with(func(e terminal.Emulator) { s.setColors(e, fg, bg) })

	// Held until the first line is written, which no other may come before.
	s.logging.Lock()
	if err := srv.add(c, s, id, proc, warnings, cancel, from); err != nil {
		return err
	}
	// Written before supervise, so that the line of the end comes after it.
	kept := srv.keep(s.entry)
	if from != nil {
		kept = srv.resumed(*from) && kept
	}
	srv.mu.Lock()
	if !kept {
		srv.warn(msgNotKept)
	}
	srv.retitle(s) // the program may have told its topic already
	srv.mu.Unlock()
	s.logging.Unlock()
	go srv.supervise(s)
	return nil
}

// add lists s, unless cancel was closed, and tells the screen.
func (srv *server) add(c *client, s *session, id string, proc *platform.Process, warnings []string, cancel <-chan struct{}, from *history.Entry) error {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	// Asked under mu: after a cancel, nothing more is listed.
	if dropped(cancel) {
		proc.Kill()
		go func() {
			proc.Wait()
			_ = proc.Close()
			s.closeEmulator()
		}()
		return errCancelled
	}
	// The screen orders by it, so no two are the same.
	srv.started = max(time.Now().UnixMilli(), srv.started+1)
	s.started = srv.started
	s.entry = entryOf(s)
	s.told = srv.early[id]
	srv.sessions[s.id] = s
	srv.running.Add(1)
	opened := protocol.Msg{Type: protocol.TypeOpened, ID: s.id}
	if from != nil {
		opened.Text = from.ID
	}
	c.push(opened)
	// After opened, so that it is about a session the screen shows.
	for _, w := range warnings {
		c.fail(s.id, w)
	}
	// After opened; also for a screen that took over meanwhile.
	srv.notify()
	return nil
}

func build(size terminal.Size) (e terminal.Emulator, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the emulator failed to start")
		}
	}()
	return NewEmulator(size), nil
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
