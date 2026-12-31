package session

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// open starts the program of m, unless cancel is closed first. from is the
// session of the history it opens again, nil for a new one.
func (srv *server) open(c *client, m protocol.Msg, cancel <-chan struct{}, from *prior) error {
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
	if from != nil && from.talk {
		if m.Argv, err = again(m.Argv, from.Entry); err != nil {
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
	// Reading the alias may take long: the folder is looked at again.
	if from != nil && !from.folder.same(from.Dir) {
		return errors.New("a pasta mudou enquanto abria: tente de novo")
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
	s.folder, s.opened = m.Dir, time.Now()
	if from != nil && from.listed {
		s.from = &from.Entry
	}
	if real, err := filepath.EvalSymlinks(m.Dir); err == nil && real != m.Dir {
		s.real = real
	}
	if oneProgram(typed) {
		s.typed = typed
	}
	// Known at once, unless a change of it could not be seen.
	if from != nil && from.talk && resumable(from.Entry) {
		if opts.tracked {
			s.thread = from.Thread
		} else {
			s.again = from.Thread
		}
	}
	// Nothing reads Emulator yet: setting colors sends nothing before the
	// program has asked for reports.
	s.with(func(e terminal.Emulator) { s.setColors(e, fg, bg) })

	// Held until the first line is written, which no other may come before.
	s.logging.Lock()
	reopened := ""
	if from != nil {
		reopened = from.ID
	}
	if err := srv.add(c, s, id, proc, warnings, cancel, reopened); err != nil {
		return err
	}
	// Written before supervise, so that the line of the end comes after it.
	kept := srv.keep(s.entry)
	if s.from != nil {
		kept = srv.resumed(*s.from) && kept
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
func (srv *server) add(c *client, s *session, id string, proc *platform.Process, warnings []string, cancel <-chan struct{}, reopened string) error {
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
	c.push(protocol.Msg{Type: protocol.TypeOpened, ID: s.id, Text: reopened})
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
