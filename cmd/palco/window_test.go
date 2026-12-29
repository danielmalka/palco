package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
)

// command runs palco without a terminal and returns what it said.
func command(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput()
	return string(out), cmd.ProcessState.ExitCode()
}

// oldProcess answers on the socket as a process of protocol 1 with two
// sessions, and records what it is told.
type oldProcess struct {
	mu   sync.Mutex
	said []string
}

func startOldProcess(t *testing.T, home string) *oldProcess {
	t.Helper()
	dir := filepath.Join(home, ".palco")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, "palco.sock"))
	if err != nil {
		t.Fatal(err)
	}
	p := &oldProcess{}
	done := make(chan struct{})
	t.Cleanup(func() { _ = l.Close(); <-done }) // before newHome looks for the socket
	go func() {
		defer close(done)
		for {
			nc, err := l.Accept()
			if err != nil {
				return
			}
			conn := protocol.NewConn(nc)
			for {
				m, err := conn.Recv()
				if err != nil {
					break
				}
				p.mu.Lock()
				p.said = append(p.said, strings.TrimSpace(m.Type+" "+m.ID))
				p.mu.Unlock()
				switch m.Type {
				case protocol.TypeCancel: // unknown to it, as to the real one
					_ = conn.Send(protocol.Msg{Type: protocol.TypeError, Text: "unknown message type"})
				case protocol.TypeHello:
					_ = conn.Send(protocol.Msg{Type: protocol.TypeSessions, Protocol: 1, Sessions: []protocol.SessionInfo{
						{ID: "A", Program: "sh", Dir: "/"}, {ID: "B", Program: "sh", Dir: "/"},
					}})
				case protocol.TypeClose:
					time.Sleep(200 * time.Millisecond) // the program takes a while
					p.mu.Lock()
					p.said = append(p.said, "exited "+m.ID)
					p.mu.Unlock()
					_ = conn.Send(protocol.Msg{Type: protocol.TypeExited, ID: m.ID})
				}
			}
			_ = conn.Close()
		}
	}()
	return p
}

func (p *oldProcess) heard() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.said)
}

// A process of another protocol is reported, and nothing of it is ended.
func TestOtherProtocolEndsNothing(t *testing.T) {
	home := newHome(t)
	p := startOldProcess(t, home)
	for _, args := range [][]string{nil, {"--", "sh"}} {
		out, code := command(t, home, args...)
		if code != 1 || !strings.Contains(out, "protocolo 1") || !strings.Contains(out, "palco --encerrar-tudo") ||
			!strings.Contains(out, "Nada foi encerrado") {
			t.Errorf("%q: exit %d, %q", args, code, out)
		}
	}
	if got := p.heard(); !slices.Equal(got, []string{"hello", "hello"}) {
		t.Errorf("the process was told %q", got)
	}
}

// --encerrar-tudo closes every session of a process of protocol 1, and waits
// for all to end.
func TestEndAllOfProtocolOne(t *testing.T) {
	home := newHome(t)
	p := startOldProcess(t, home)
	out, code := command(t, home, "--encerrar-tudo")
	got := p.heard()
	slices.Sort(got)
	if code != 0 || !strings.Contains(out, "2 sessões encerradas") ||
		!slices.Equal(got, []string{"cancel", "close A", "close B", "exited A", "exited B", "hello"}) {
		t.Errorf("exit %d, %q, the process was told %q", code, out, got)
	}
}

func TestEndAll(t *testing.T) {
	home := newHome(t)
	// Twice: with nothing left of a process, and none is started.
	for range 2 {
		out, code := command(t, home, "--encerrar-tudo")
		if code != 0 || !strings.Contains(out, "nenhum processo em segundo plano") {
			t.Errorf("exit %d, %q", code, out)
		}
		if _, err := os.Stat(filepath.Join(home, ".palco", "palco.sock")); err == nil {
			t.Fatal("a process was started")
		}
	}

	for name, script := range map[string]string{
		"a": `echo $$ > a; printf UP; exec sleep 100`,
		"b": `trap '' HUP; echo $$ > b; printf UP; while :; do sleep 0.05; done`,
	} {
		w := run(t, home, false, "--", "/bin/sh", "-c", script)
		w.see("UP")
		w.typed("\x1dq")
		w.exit(0)
		if _, err := os.Stat(filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	out, code := command(t, home, "--encerrar-tudo")
	if code != 0 || !strings.Contains(out, "2 sessões encerradas") {
		t.Errorf("exit %d, %q", code, out)
	}
	for _, name := range []string{"a", "b"} {
		pid, _ := os.ReadFile(filepath.Join(home, name))
		if _, err := os.Stat("/proc/" + strings.TrimSpace(string(pid))); err == nil {
			t.Errorf("program %s is still there", name)
		}
	}
}

// The most sessions there can be are all ended.
func TestEndAllOfAFullProcess(t *testing.T) {
	home := newHome(t)
	conn, _, err := session.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(deadline))
	for range 100 {
		if err := conn.Send(protocol.Msg{
			Type: protocol.TypeOpen, Argv: []string{"/bin/sh", "-c", "exec sleep 100"}, Dir: home, Cols: 80, Rows: 24,
		}); err != nil {
			t.Fatal(err)
		}
		for m := (protocol.Msg{}); m.Type != protocol.TypeSessions; {
			if m, err = conn.Recv(); err != nil || m.Type == protocol.TypeError {
				t.Fatalf("%+v %v", m, err)
			}
		}
	}
	// The command takes the screen over, so this connection only goes away.
	out, code := command(t, home, "--encerrar-tudo")
	if code != 0 || !strings.Contains(out, "100 sessões encerradas") {
		t.Errorf("exit %d, %q", code, out)
	}
}

func TestEndAllTakesNothingElse(t *testing.T) {
	home := newHome(t)
	for _, args := range [][]string{{"--encerrar-tudo", "--", "sh"}, {"--encerrar-tudo", "sh"}} {
		if out, code := command(t, home, args...); code != 1 || !strings.Contains(out, "--encerrar-tudo") {
			t.Errorf("%q: exit %d, %q", args, code, out)
		}
	}
}

// The binary carries one emulator.
func TestBinaryLeavesTuiosOut(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "tuios.dev/vt") || strings.HasSuffix(dep, "/tuiosvt") {
			t.Errorf("depends on %s", dep)
		}
	}
}
