package session

import (
	"net"
	"os"
	"path/filepath"
	"slices"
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
// fields are read, cleaned and cut. Of them only the topic of Claude Code goes
// to disk, as the title in the history.
func (srv *server) takeReport(m protocol.Msg) {
	clean := func(s string, n int) string { return clip(strings.TrimSpace(plain(clip(s, maxText))), n) }
	t := told{model: clean(m.Model, maxModel), topic: clean(m.Topic, maxTopic)}
	if m.Window > 0 && m.Window <= maxWindow && m.Used >= 0 && m.Used <= m.Window && m.Percent >= 0 && m.Percent <= 100 {
		t.used, t.window, t.percent = m.Used, m.Window, m.Percent
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	s := srv.sessions[m.ID]
	// A change of tasks carries nothing else.
	if m.Change != nil {
		if s != nil && s.options.claudeTasks && s.takeTask(m.Thread, *m.Change) && srv.screen != nil {
			srv.screen.relist()
		}
		return
	}
	if s == nil {
		// Its program may report before the session is listed.
		if _, opening := srv.early[m.ID]; opening {
			srv.early[m.ID] = t
		}
		return
	}
	srv.claudeThread(s, m.Thread, t.used > 0)
	if s.told == t {
		return
	}
	s.told = t
	srv.retitle(s)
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
	if m.Type == "" {
		m.Type = protocol.TypeReport
	}
	return conn.Send(m)
}

// options is what Palco added to a session, and so what it reads from it.
type options struct {
	titled      bool // the title of Codex is the one Palco asked for
	tasks       bool // the task tool was turned on
	claudeTasks bool
	codexHome   string // of a session of Codex that Palco added options to
	tracked     bool   // a change of conversation reaches Palco
	asks        bool   // the approval hooks of Claude Code were added
}

// launch is what the program of a session is started with, and what to tell the
// owner about it.
func launch(id string, m protocol.Msg) (argv, env []string, o options, warnings []string) {
	kind := provider.Of(m.Argv[0])
	if kind != provider.Claude && kind != provider.Codex {
		return m.Argv, m.Env, o, nil
	}
	dir, err := stateDir()
	if err != nil {
		return m.Argv, m.Env, o, nil
	}
	cfg, warnings := config.Load(filepath.Join(dir, "config.toml"))
	self, err := os.Executable()
	if err != nil {
		return m.Argv, m.Env, o, warnings
	}
	argv, env = provider.Launch(kind, m.Argv, m.Env, provider.LaunchOptions{
		Self: self, SessionID: id, Dir: m.Dir, Extras: cfg.Extras, Tasks: cfg.Tasks, Owned: platform.Owned,
	})
	if !cfg.Extras {
		return argv, env, o, warnings
	}
	o.tasks = cfg.Tasks
	if kind == provider.Codex {
		o.titled = provider.Titled(m.Argv, argv)
		o.tracked = o.titled
		o.codexHome = provider.CodexHome(provider.Getenv(m.Env))
	} else {
		o.tracked = !slices.Equal(argv, m.Argv)
		o.claudeTasks = cfg.Tasks && o.tracked
		o.asks = provider.Asks(m.Argv, argv)
	}
	return argv, env, o, warnings
}
