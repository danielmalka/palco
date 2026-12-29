package session

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
)

const (
	helloWait = 2 * time.Second
	// connectWait outlasts a process that is leaving and closing its sessions.
	connectWait = 8 * time.Second
	spawnEvery  = 250 * time.Millisecond
	dialEvery   = 10 * time.Millisecond
	// endWait covers closing every session, killed after killAfter.
	endWait = killAfter + 25*time.Second
)

// peerUID is the only user either end of the socket talks to.
var peerUID = os.Getuid()

// stateDir prepares ~/.palco.
func stateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".palco")
	return dir, platform.PrepareDir(dir)
}

func socketPath(dir string) string { return filepath.Join(dir, "palco.sock") }

// ErrNotRunning reports that there is no background process.
var ErrNotRunning = errors.New("no background process")

// Connect returns a connection to the background process, already past hello,
// and its reply, starting "palco daemon" when none is running. A process
// of another protocol is left as it is, with a *protocol.VersionError.
func Connect() (*protocol.Conn, protocol.Msg, error) {
	dir, err := stateDir()
	if err != nil {
		return nil, protocol.Msg{}, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, protocol.Msg{}, err
	}
	var spawned time.Time
	for end := time.Now().Add(connectWait); ; time.Sleep(dialEvery) {
		conn, reply, final, err := dial(dir)
		if err == nil {
			if reply.Protocol != protocol.Version {
				_ = conn.Close()
				return nil, protocol.Msg{}, &protocol.VersionError{Running: reply.Protocol}
			}
			return conn, reply, nil
		}
		if final || time.Now().After(end) {
			return nil, protocol.Msg{}, fmt.Errorf("connect to the background process: %w", err)
		}
		if time.Since(spawned) < spawnEvery {
			continue
		}
		spawned = time.Now()
		report, err := platform.StartDetached(self, "daemon")
		if err != nil {
			return nil, protocol.Msg{}, fmt.Errorf("start the background process: %w", err)
		}
		if report != "" {
			return nil, protocol.Msg{}, fmt.Errorf("start the background process: %s", report)
		}
	}
}

// dial connects and says hello, and returns the reply. final reports a failure
// that trying again does not fix.
func dial(dir string) (conn *protocol.Conn, reply protocol.Msg, final bool, err error) {
	nc, err := net.Dial("unix", socketPath(dir))
	if err != nil {
		return nil, reply, false, err
	}
	// Before anything is sent: hello is followed by the environment and by what
	// is typed.
	if err := platform.CheckPeer(nc, peerUID); err != nil {
		_ = nc.Close()
		return nil, reply, true, err
	}
	conn = protocol.NewConn(nc)
	reply, err = hello(conn)
	if err == nil {
		return conn, reply, false, nil
	}
	_ = conn.Close()
	// A silent process is alive: starting another would not help. A closed
	// connection is a process that was leaving.
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return nil, reply, true, fmt.Errorf("it does not respond: %w", err)
	}
	return nil, reply, false, err
}

// EndAll closes every session of the running background process, of any
// protocol, as hello, close and exited keep their shape. It returns once all
// have ended, with how many there were, and never starts a process.
func EndAll() (int, error) {
	dir, err := stateDir()
	if err != nil {
		return 0, err
	}
	for end := time.Now().Add(connectWait); ; time.Sleep(dialEvery) {
		conn, reply, final, err := dial(dir)
		if err == nil {
			defer func() { _ = conn.Close() }()
			return closeAll(conn, reply.Sessions)
		}
		if final || time.Now().After(end) {
			return 0, fmt.Errorf("connect to the background process: %w", err)
		}
		// Nobody holds the lock: no process, rather than one starting or leaving.
		lock, err := platform.Lock(filepath.Join(dir, "palco.lock"))
		if err == nil {
			_ = lock.Close()
			return 0, ErrNotRunning
		}
		if !errors.Is(err, platform.ErrLocked) {
			return 0, err
		}
	}
}

// closeAll closes the sessions, and those listed later, such as one that was
// being opened, and waits for every one to end.
func closeAll(conn *protocol.Conn, sessions []protocol.SessionInfo) (int, error) {
	if err := conn.SetDeadline(time.Now().Add(endWait)); err != nil {
		return 0, err
	}
	// What is still opening would come after, with no window. The confirmation
	// lists what got there first.
	if err := conn.Send(protocol.Msg{Type: protocol.TypeCancel, Code: protocol.Leaving}); err != nil {
		return 0, err
	}
	asked, ended, confirmed := map[string]bool{}, 0, false
	for {
		for _, s := range sessions {
			if !asked[s.ID] {
				asked[s.ID] = true
				if err := conn.Send(protocol.Msg{Type: protocol.TypeClose, ID: s.ID}); err != nil {
					return ended, err
				}
			}
		}
		if confirmed && ended == len(asked) {
			return ended, nil
		}
		m, err := conn.Recv()
		if err != nil {
			return ended, fmt.Errorf("wait for the sessions to end: %w", err)
		}
		sessions = m.Sessions
		switch {
		// A process of a version before this one answers with an error.
		case m.Type == protocol.TypeCancel, m.Type == protocol.TypeError && m.ID == "":
			confirmed = true
		case m.Type == protocol.TypeExited && asked[m.ID]:
			ended++
		case m.Type == protocol.TypeReplaced:
			return ended, errors.New("another window took over before every session ended")
		}
	}
}

func hello(conn *protocol.Conn) (protocol.Msg, error) {
	var none protocol.Msg
	if err := conn.SetDeadline(time.Now().Add(helloWait)); err != nil {
		return none, err
	}
	if err := conn.Send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version}); err != nil {
		return none, err
	}
	m, err := conn.Recv()
	if err != nil {
		return none, err
	}
	if m.Type != protocol.TypeSessions {
		return none, fmt.Errorf("unexpected reply %q to hello", m.Type)
	}
	return m, conn.SetDeadline(time.Time{})
}
