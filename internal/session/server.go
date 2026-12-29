// Package session is the background process: it holds the programs and their
// emulators, and serves the screen over a socket. Of the sessions it records their history only.
package session

import (
	"errors"
	"net"
	"path/filepath"
	"sync"
	"time"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// The settings are read through the descriptor checks of platform.
func init() { config.Open = platform.OpenOwned }

// NewEmulator builds the emulator of each session. The program sets it before
// Run.
var NewEmulator func(terminal.Size) terminal.Emulator

// maxSessions is how many can be live at once, in the bar and in the background.
const maxSessions = 100

// startGrace is how long a new process waits for its first connection.
const startGrace = 5 * time.Second

type server struct {
	listener *net.UnixListener
	history  historian // nil in some tests

	mu        sync.Mutex
	cancelled chan struct{} // of the opens that wait, nil when none took it
	sessions  map[string]*session
	early     map[string]told // reports of the sessions being opened
	ended     map[string]bool // input still on its way to these is ignored
	clients   map[*client]bool
	screen    *client // the connection that said hello last
	used      bool    // a connection arrived, or startGrace passed
	closing   bool
	quitting  bool             // --encerrar-tudo asked it to leave
	lingering bool             // a moment is being given to a warning on its way
	starting  int              // opens in flight
	started   int64            // of the last session opened
	activity  []protocol.Event // the last ones, in memory only

	gen      int64                    // when this process started, in milliseconds
	past     []history.Entry          // open before the last stop, not opened again
	resuming map[string]bool          // of past, being opened
	held     map[string]history.Entry // ends not written yet, see hold
	alerts   alerts                   // see notify.go

	opening, running, writers sync.WaitGroup
}

// Run is the background process. It returns when it has neither a live session
// nor a connection, on SIGTERM, or at once if another process is running.
func Run() error {
	dir, err := stateDir()
	if err != nil {
		return err
	}
	lock, err := platform.Lock(filepath.Join(dir, "palco.lock"))
	if errors.Is(err, platform.ErrLocked) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()

	log, err := history.Open(dir)
	if err != nil {
		return err
	}
	stop := platform.Shutdown()
	listener, err := platform.Listen(socketPath(dir))
	if err != nil {
		return err
	}
	if err := platform.ReleaseStderr(); err != nil {
		_ = listener.Close()
		return err
	}

	srv := &server{listener: listener, history: log, sessions: map[string]*session{}, ended: map[string]bool{}, clients: map[*client]bool{},
		gen: time.Now().UnixMilli()}
	// Without it there is nothing to open again; the history screen says why.
	if past, err := log.Pending(srv.gen, maxPast, usable); err == nil {
		srv.past = past
	}
	go func() {
		<-stop
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.leave()
	}()
	time.AfterFunc(startGrace, func() {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.used = true
		srv.leaveIfIdle()
	})
	srv.accept()
	srv.shutdown()
	return nil
}

func (srv *server) accept() {
	for {
		nc, err := srv.listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(100 * time.Millisecond) // such as too many open files
			continue
		}
		if platform.CheckPeer(nc, peerUID) != nil {
			_ = nc.Close()
			continue
		}
		c := newClient(protocol.NewConn(nc))
		srv.mu.Lock()
		if srv.closing {
			_ = nc.Close()
		} else {
			srv.used = true
			srv.clients[c] = true
			srv.writers.Go(func() { c.write(srv) })
			go srv.serve(c)
		}
		srv.mu.Unlock()
	}
}

// leave stops accepting, which makes Run shut down. The caller holds mu.
func (srv *server) leave() {
	if !srv.closing {
		srv.closing = true
		_ = srv.listener.Close() // also removes the socket, still under the lock
	}
}

func (srv *server) leaveIfIdle() {
	if srv.quitting {
		if len(srv.sessions) == 0 && srv.starting == 0 {
			srv.leave()
		}
		return
	}
	if !srv.idle() {
		return
	}
	// No window and nothing else to do: what was waiting to be grouped goes now,
	// what waits to be tried again is dropped.
	srv.flushFinished()
	switch {
	case !srv.alerts.sending:
		srv.leave()
	case !srv.lingering:
		srv.lingering = true
		time.AfterFunc(lingerFor, func() {
			srv.mu.Lock()
			defer srv.mu.Unlock()
			srv.lingering = false
			if srv.idle() {
				srv.leave()
			}
		})
	}
}

// idle reports that no window, session or end to write holds the process.
func (srv *server) idle() bool {
	return srv.used && len(srv.clients) == 0 && len(srv.sessions) == 0 && srv.starting == 0 && len(srv.held) == 0
}

func (srv *server) shutdown() {
	srv.opening.Wait() // closing is set, so no other open starts
	srv.mu.Lock()
	for _, s := range srv.sessions {
		s.close()
	}
	srv.mu.Unlock()
	srv.running.Wait()
	platform.StopWarnings() // one that hangs would outlive the process
	srv.writeHeld()

	srv.mu.Lock()
	for c := range srv.clients {
		c.finish()
	}
	srv.mu.Unlock()
	srv.writers.Wait()
}

// serve reads one connection until it ends.
func (srv *server) serve(c *client) {
	defer func() {
		c.finish()
		srv.mu.Lock()
		defer srv.mu.Unlock()
		delete(srv.clients, c)
		if srv.screen == c {
			srv.screen = nil
		}
		srv.leaveIfIdle()
	}()
	for {
		m, err := c.conn.Recv()
		switch {
		case errors.Is(err, protocol.ErrMalformed):
			c.fail("", err.Error())
		case errors.Is(err, protocol.ErrTooLarge):
			c.fail("", err.Error())
			return
		case err != nil:
			return
		default:
			srv.handle(c, m)
		}
	}
}

// changed asks for a frame if s is the one shown.
func (srv *server) changed(s *session) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.screen != nil && srv.screen.shown == s {
		srv.screen.redraw()
	}
}

// report sends an error about a session to the screen.
func (srv *server) report(id, text string) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.screen != nil {
		srv.screen.fail(id, text)
	}
}

// supervise runs a session to its end and tells the screen.
func (srv *server) supervise(s *session) {
	defer srv.running.Done()
	code, last := s.run()
	// Before the session leaves the map, which keeps the process.
	kept := srv.keepEnd(s, code)
	// The last frame goes with the end, shown or not: a program that fails at
	// once says why only there.
	exited := protocol.Msg{Type: protocol.TypeExited, ID: s.id, Code: code, Frame: last}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if !s.asked.Load() && !srv.closing {
		srv.alertFinished(s)
	}
	delete(srv.sessions, s.id)
	srv.ended[s.id] = true
	srv.record(s, "saiu")
	if srv.screen != nil {
		if srv.screen.shown == s {
			srv.screen.shown = nil
		}
		srv.screen.push(exited)
	}
	if !kept {
		srv.warn(msgNotKept) // after exited, which may change what is shown
	}
	srv.notify() // after exited, which has the last frame
	srv.leaveIfIdle()
}
