package session

import (
	"bufio"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

func waitSocket(t *testing.T, home string) {
	t.Helper()
	waitFor(t, "the socket", exists(filepath.Join(home, ".palco", "palco.sock")))
}

func perm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// Criteria 5 and 6: Connect starts the process, which leaves when idle.
func TestConnectStartsTheProcess(t *testing.T) {
	home := newHome(t)
	dir := filepath.Join(home, ".palco")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	c := connect(t)
	if perm(t, dir) != 0o700 || perm(t, filepath.Join(dir, "palco.sock")) != 0o600 {
		t.Errorf("modes %o and %o", perm(t, dir), perm(t, filepath.Join(dir, "palco.sock")))
	}
	_ = c.Close()
	waitFor(t, "the idle process to leave", func() bool {
		_, err := os.Stat(filepath.Join(dir, "palco.sock"))
		return errors.Is(err, os.ErrNotExist)
	})
}

func TestConnectReportsWhyTheProcessFailed(t *testing.T) {
	home := newHome(t)
	long := filepath.Join(home, strings.Repeat("x", 120))
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", long)
	_, _, err := Connect()
	if err == nil || !strings.Contains(err.Error(), "palco.sock") {
		t.Fatalf("got %v", err)
	}
}

// Criterion 6.
func TestOnlyOneProcessStays(t *testing.T) {
	home := newHome(t)
	a, b := spawn(t), spawn(t)
	var winner *daemon
	select {
	case err := <-a.done:
		if err != nil {
			t.Fatal(err)
		}
		winner = b
	case err := <-b.done:
		if err != nil {
			t.Fatal(err)
		}
		winner = a
	}
	waitSocket(t, home)
	c := connect(t)
	select {
	case err := <-winner.done:
		t.Fatalf("both left: %v", err)
	default:
	}
	// With a live session it stays after the screen leaves.
	id := c.open(request(home, "cat"))
	_ = c.Close()
	c = connect(t)
	if len(c.listed) != 1 || c.listed[0].ID != id {
		t.Fatalf("sessions: %+v", c.listed)
	}
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	c.until(protocol.TypeExited)
	_ = c.Close()
	if err := winner.wait(t); err != nil {
		t.Fatal(err)
	}
}

// Criterion 6.
func TestSIGTERMLeavesNoOrphan(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.open(request(home, `echo $$ > pid; sleep 30 & wait`))
	readFile(t, filepath.Join(home, "pid"))
	if err := d.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	c.until(protocol.TypeExited)
	if err := d.wait(t); err != nil {
		t.Fatal(err)
	}
	gone(t, filepath.Join(home, "pid"))
}

// Criterion 8.
func TestBadMessagesLeaveSessionsAlive(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, "printf alive; cat"))

	bad := map[string]protocol.Msg{}
	for name, size := range map[string][2]int{"zero": {0, 24}, "negative": {80, -1}, "absurd": {1001, 24}} {
		m := request(home, "cat")
		m.Cols, m.Rows = size[0], size[1]
		bad["open "+name] = m
		bad["show "+name] = protocol.Msg{Type: protocol.TypeShow, ID: id, Cols: size[0], Rows: size[1]}
	}
	change := func(name string, f func(*protocol.Msg)) {
		m := request(home, "cat")
		f(&m)
		bad[name] = m
	}
	change("empty argv", func(m *protocol.Msg) { m.Argv = nil })
	change("no program", func(m *protocol.Msg) { m.Argv = []string{"no-such-program"} })
	change("relative dir", func(m *protocol.Msg) { m.Dir = "." })
	change("missing dir", func(m *protocol.Msg) { m.Dir = filepath.Join(home, "none") })
	change("unknown emulator", func(m *protocol.Msg) { m.Emulator = "none" })
	change("bad color", func(m *protocol.Msg) { m.Fg = "red" })
	bad["unknown type"] = protocol.Msg{Type: "none"}
	for _, kind := range []string{protocol.TypeShow, protocol.TypeClose, protocol.TypeKey} {
		bad["unknown id "+kind] = protocol.Msg{Type: kind, ID: "none", Cols: 80, Rows: 24}
	}
	bad["key without key"] = protocol.Msg{Type: protocol.TypeKey, ID: id}
	bad["mouse outside"] = protocol.Msg{Type: protocol.TypeMouse, ID: id, Mouse: &terminalMouseOutside}
	for name, m := range bad {
		c.send(m)
		if got := c.recv(); got.Type != protocol.TypeError || got.Text == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}

	// These connections never say hello, so they do not take over the screen.
	for name, line := range map[string]string{
		"malformed":    "nonsense\n",
		"oversized":    strings.Repeat("a", protocol.MaxMessage+1) + "\n",
		"before hello": `{"type":"close","id":"` + id + `"}` + "\n",
		"protocol":     `{"type":"hello","protocol":` + strconv.Itoa(protocol.Version+1) + "}\n",
	} {
		nc := rawDial(t, home)
		go func() { _, _ = nc.Write([]byte(line)) }()
		reply, err := bufio.NewReader(nc).ReadString('\n')
		want := `"type":"error"`
		if name == "protocol" { // the screen decides what to do
			want = `"protocol":1`
			c.until(protocol.TypeReplaced)
		}
		if !strings.Contains(reply, want) {
			t.Errorf("%s: %q, %v", name, reply, err)
		}
		_ = nc.Close()
	}

	c = connect(t)
	c.show(id)
	c.frame(contains("alive"))
}

// Criterion 13.
func TestSystemCallsAndLogging(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		system := strings.Contains(filepath.ToSlash(path), "internal/platform/")
		for _, i := range f.Imports {
			name, _ := strconv.Unquote(i.Path.Value)
			if name == "log" || strings.HasPrefix(name, "log/") {
				t.Errorf("%s imports %s", path, name)
			}
			if !system && (name == "syscall" || name == "os/signal" || strings.HasPrefix(name, "golang.org/x/sys") || strings.HasPrefix(name, "github.com/creack")) {
				t.Errorf("%s imports %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

var terminalMouseOutside = terminal.Mouse{Kind: terminal.MousePress, Button: 1, X: -1}
