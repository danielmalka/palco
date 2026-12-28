package session

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

const (
	maxModel = 64
	// maxWindow is far above any context, and keeps the percentage from
	// overflowing.
	maxWindow = 100_000_000
	// reportWithin bounds what a report takes from the program that sends it.
	reportWithin = 200 * time.Millisecond
)

// told is what the program of a session reported about itself over the socket.
type told struct {
	model, topic string
	used, window int
	percent      int
}

// takeReport keeps a report. Any program of the user can send one: only these
// fields are read, cleaned and cut, and nothing is recorded.
func (srv *server) takeReport(m protocol.Msg) {
	clean := func(s string, n int) string { return clip(strings.TrimSpace(plain(clip(s, maxText))), n) }
	t := told{model: clean(m.Model, maxModel), topic: clean(m.Topic, maxTopic)}
	if m.Window > 0 && m.Window <= maxWindow && m.Used >= 0 && m.Used <= m.Window && m.Percent >= 0 && m.Percent <= 100 {
		t.used, t.window, t.percent = m.Used, m.Window, m.Percent
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	s := srv.sessions[m.ID]
	if s == nil {
		// Its program may report before the session is listed.
		if _, opening := srv.early[m.ID]; opening {
			srv.early[m.ID] = t
		}
		return
	}
	if s.told == t {
		return
	}
	s.told = t
	if srv.screen != nil {
		srv.screen.relist()
	}
}

// expect keeps the reports of a session being opened, until forget.
func (srv *server) expect(id string) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.early == nil {
		srv.early = map[string]told{}
	}
	srv.early[id] = told{}
}

func (srv *server) forget(id string) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	delete(srv.early, id)
}

// Report sends a report to the background process, if one is running; it never
// starts one, and gives up soon.
func Report(m protocol.Msg) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	nc, err := net.DialTimeout("unix", socketPath(filepath.Join(home, ".palco")), reportWithin)
	if err != nil {
		return err
	}
	conn := protocol.NewConn(nc)
	defer func() { _ = conn.Close() }()
	if err := platform.CheckPeer(nc, peerUID); err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Now().Add(reportWithin)); err != nil {
		return err
	}
	m.Type = protocol.TypeReport
	return conn.Send(m)
}

// launch is what the program of a session is started with, and what to tell the
// owner about it.
func launch(id string, m protocol.Msg) (argv, env, warnings []string) {
	kind := provider.Of(m.Argv[0])
	if kind != provider.Claude {
		return m.Argv, m.Env, nil
	}
	dir, err := stateDir()
	if err != nil {
		return m.Argv, m.Env, nil
	}
	cfg, warnings := config.Load(filepath.Join(dir, "config.toml"))
	self, err := os.Executable()
	if err != nil {
		return m.Argv, m.Env, warnings
	}
	argv, env = provider.Launch(kind, m.Argv, m.Env, provider.LaunchOptions{
		Self: self, SessionID: id, Dir: m.Dir, Extras: cfg.Extras, Owned: platform.Owned,
	})
	return argv, env, warnings
}
