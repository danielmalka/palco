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

// Connect returns a connection to the background process, already past hello,
// and the live sessions, starting "palco daemon" when none is running.
func Connect() (*protocol.Conn, []protocol.SessionInfo, error) {
	dir, err := stateDir()
	if err != nil {
		return nil, nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	var spawned time.Time
	for end := time.Now().Add(connectWait); ; time.Sleep(dialEvery) {
		nc, err := net.Dial("unix", socketPath(dir))
		if err == nil {
			// Before anything is sent: hello is followed by the environment and
			// by what is typed.
			if err := platform.CheckPeer(nc, peerUID); err != nil {
				_ = nc.Close()
				return nil, nil, fmt.Errorf("connect to the background process: %w", err)
			}
			conn := protocol.NewConn(nc)
			var sessions []protocol.SessionInfo
			sessions, err = hello(conn)
			if err == nil {
				return conn, sessions, nil
			}
			_ = conn.Close()
			// A silent process is alive: starting another would not help. A
			// closed connection is a process that was leaving.
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return nil, nil, fmt.Errorf("the background process does not respond: %w", err)
			}
		}
		if time.Now().After(end) {
			return nil, nil, fmt.Errorf("connect to the background process: %w", err)
		}
		if time.Since(spawned) < spawnEvery {
			continue
		}
		spawned = time.Now()
		report, err := platform.StartDetached(self, "daemon")
		if err != nil {
			return nil, nil, fmt.Errorf("start the background process: %w", err)
		}
		if report != "" {
			return nil, nil, fmt.Errorf("start the background process: %s", report)
		}
	}
}

func hello(conn *protocol.Conn) ([]protocol.SessionInfo, error) {
	if err := conn.SetDeadline(time.Now().Add(helloWait)); err != nil {
		return nil, err
	}
	if err := conn.Send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version}); err != nil {
		return nil, err
	}
	m, err := conn.Recv()
	if err != nil {
		return nil, err
	}
	if m.Type != protocol.TypeSessions {
		return nil, fmt.Errorf("unexpected reply %q to hello", m.Type)
	}
	return m.Sessions, conn.SetDeadline(time.Time{})
}
