package session

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

const deadline = 20 * time.Second

// boom panics when the program prints BOOM.
type boom struct{ terminal.Emulator }

func (b boom) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("BOOM")) {
		panic("boom")
	}
	return b.Emulator.Write(p)
}

// huge has a screen over the message limit, which the adapters no longer build.
type huge struct{ terminal.Emulator }

func (h huge) Frame() terminal.Frame {
	return terminal.Frame{Lines: []string{strings.Repeat("x", protocol.MaxMessage+1)}}
}

// stuck never returns a frame, once the program prints STUCK, until HOME/unstick
// exists.
type stuck struct {
	terminal.Emulator
	on bool
}

func (s *stuck) Write(p []byte) (int, error) {
	n, err := s.Emulator.Write(p)
	if bytes.Contains(p, []byte("STUCK")) {
		s.on = true
		mark("armed")
	}
	return n, err
}

func (s *stuck) Frame() terminal.Frame {
	if s.on {
		mark("sticking")
		awaitMark("unstick")
	}
	return s.Emulator.Frame()
}

func mark(name string) {
	_ = os.WriteFile(filepath.Join(os.Getenv("HOME"), name), nil, 0o600)
}

// marked reports a file a test put in HOME to choose a faulty emulator.
func marked(name string) bool {
	_, err := os.Stat(filepath.Join(os.Getenv("HOME"), name))
	return err == nil
}

func awaitMark(name string) {
	for end := time.Now().Add(deadline); !marked(name) && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond) // poll interval
	}
}

// faulty is the emulator of the test process: cvt, with the faults asked for.
// HOME/slow holds an open in flight until HOME/release exists.
func faulty(s terminal.Size) terminal.Emulator {
	if marked("slow") {
		awaitMark("release")
	}
	e := cvtterm.New(s)
	if marked("huge") {
		return huge{e}
	}
	return boom{&stuck{Emulator: e}}
}

// TestMain also is the background process: Connect starts this binary with
// the argument "daemon".
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "daemon" {
		NewEmulator = faulty
		if !marked("slowend") {
			endDelay = 50 * time.Millisecond
		}
		groupWait, needEvery = 400*time.Millisecond, time.Second
		groupEvery = 1500 * time.Millisecond
		if marked("widegroup") { // room for a busy machine to end two sessions
			groupWait = 3 * time.Second
		}
		retryWait, retryFor = 50*time.Millisecond, 2*time.Second
		lingerFor = 500 * time.Millisecond
		if marked("patient") { // a shell on a busy machine takes long to start
			aliasWithin = time.Minute
		}
		fakeNotifiers()
		if err := Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type daemon struct {
	cmd  *exec.Cmd
	done chan error
}

// newHome points HOME at a short folder, as socket paths are limited, and
// fails the test on a race reported by a background process.
func newHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("", "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GORACE", "log_path="+filepath.Join(home, "race"))
	t.Cleanup(func() {
		// An automatically started process leaves once nothing holds it.
		if _, err := os.Stat(filepath.Join(home, ".palco")); err == nil {
			waitFor(t, "background process to leave", func() bool {
				_, err := os.Stat(filepath.Join(home, ".palco", "palco.sock"))
				return errors.Is(err, os.ErrNotExist)
			})
		}
		reports, _ := filepath.Glob(filepath.Join(home, "race.*"))
		for _, r := range reports {
			data, _ := os.ReadFile(r)
			t.Errorf("race in the background process:\n%s", data)
		}
		_ = os.RemoveAll(home)
	})
	return home
}

func spawn(t *testing.T) *daemon {
	t.Helper()
	d := &daemon{cmd: exec.Command(os.Args[0], "daemon"), done: make(chan error, 1)}
	if err := d.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { d.done <- d.cmd.Wait(); close(d.done) }()
	t.Cleanup(func() { d.stop(t) })
	return d
}

func (d *daemon) wait(t *testing.T) error {
	t.Helper()
	select {
	case err := <-d.done:
		return err
	case <-time.After(deadline):
		_ = d.cmd.Process.Kill()
		t.Fatal("background process did not leave")
		return nil
	}
}

func (d *daemon) stop(t *testing.T) {
	t.Helper()
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	_ = d.wait(t)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	end := time.Now().Add(deadline)
	for !ok() {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond) // poll interval
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	var data []byte
	waitFor(t, path, func() bool {
		var err error
		data, err = os.ReadFile(path)
		return err == nil && len(data) > 0
	})
	return string(data)
}

func exists(path string) func() bool {
	return func() bool { _, err := os.Stat(path); return err == nil }
}

// gone waits until no process is left in the group led by the program that
// wrote its pid to path.
func gone(t *testing.T, path string) {
	t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(readFile(t, path)))
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "no child process", func() bool {
		return errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) && errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	})
}

type screen struct {
	t *testing.T
	*protocol.Conn
	listed []protocol.SessionInfo // as Connect returned them
}

func connect(t *testing.T) *screen {
	t.Helper()
	c, reply, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return &screen{t: t, Conn: c, listed: reply.Sessions}
}

func (c *screen) send(m protocol.Msg) {
	c.t.Helper()
	if err := c.Send(m); err != nil {
		c.t.Fatalf("send %s: %v", m.Type, err)
	}
}

func (c *screen) recv() protocol.Msg {
	c.t.Helper()
	if err := c.SetDeadline(time.Now().Add(deadline)); err != nil {
		c.t.Fatal(err)
	}
	m, err := c.Recv()
	if err != nil {
		c.t.Fatalf("recv: %v", err)
	}
	return m
}

// until returns the next message of the given type, skipping frames and the
// lists sent after each change.
func (c *screen) until(kind string) protocol.Msg {
	c.t.Helper()
	for {
		m := c.recv()
		if m.Type == kind {
			return m
		}
		if m.Type != protocol.TypeFrame && m.Type != protocol.TypeSessions {
			c.t.Fatalf("got %s %q while waiting for %s", m.Type, m.Text, kind)
		}
	}
}

// frame reads frames until one satisfies ok.
func (c *screen) frame(ok func(terminal.Frame) bool) terminal.Frame {
	c.t.Helper()
	for {
		m := c.until(protocol.TypeFrame)
		if ok(*m.Frame) {
			return *m.Frame
		}
	}
}

func contains(s string) func(terminal.Frame) bool {
	return func(f terminal.Frame) bool { return strings.Contains(strings.Join(f.Lines, "\n"), s) }
}

func request(dir, script string) protocol.Msg {
	return protocol.Msg{
		Type: protocol.TypeOpen, Argv: []string{"/bin/sh", "-c", script}, Dir: dir,
		Env: []string{"PATH=/usr/bin:/bin"}, Cols: 80, Rows: 24,
	}
}

func (c *screen) open(m protocol.Msg) string {
	c.t.Helper()
	c.send(m)
	id := c.until(protocol.TypeOpened).ID
	c.until(protocol.TypeSessions) // the list with it
	return id
}

func (c *screen) show(id string) {
	c.t.Helper()
	c.send(protocol.Msg{Type: protocol.TypeShow, ID: id, Cols: 80, Rows: 24})
}

func rawDial(t *testing.T, home string) net.Conn {
	t.Helper()
	// The socket file appears just before the process listens on it.
	var nc net.Conn
	waitFor(t, "a connection", func() bool {
		var err error
		nc, err = net.Dial("unix", filepath.Join(home, ".palco", "palco.sock"))
		return err == nil
	})
	t.Cleanup(func() { _ = nc.Close() })
	if err := nc.SetDeadline(time.Now().Add(deadline)); err != nil {
		t.Fatal(err)
	}
	return nc
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func writeScript(t *testing.T, path, script string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}
