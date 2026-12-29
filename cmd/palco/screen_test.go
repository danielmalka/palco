package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/ui"
)

// panicLink makes the model panic on the first key.
type panicLink struct{ ui.Link }

func (l panicLink) Send(m protocol.Msg) error {
	if m.Type == protocol.TypeKey {
		panic("model panic")
	}
	return l.Link.Send(m)
}

// panicking is the screen of the only live session, with a fault in its model.
func panicking() {
	conn, reply, err := session.Connect()
	sessions := reply.Sessions
	if err != nil || len(sessions) != 1 {
		os.Exit(3)
	}
	_, err = ui.Run(ui.Config{Conn: panicLink{conn}, Sessions: sessions})
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// Item 14: whatever ends the screen, the terminal is restored and the session
// stays.
func TestTerminalRestored(t *testing.T) {
	home := newHome(t)
	first := run(t, home, false, "--", "/bin/sh", "-c", "printf HERE; exec sleep 100")
	first.see("HERE")
	if err := first.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	first.exit(0)

	t.Setenv("PALCO_TEST_PANIC", "1")
	w := run(t, home, false)
	t.Setenv("PALCO_TEST_PANIC", "")
	w.toSession()
	w.see("HERE")
	w.typed("a")
	w.exit(1)
	if !strings.Contains(w.output(), "model panic") {
		t.Errorf("no panic: %q", w.output())
	}
	if n := len(liveSessions(t)); n != 1 {
		t.Errorf("%d sessions", n)
	}
}

// Item 4 through the real screen.
func TestCursorShapeEndToEnd(t *testing.T) {
	home := newHome(t)
	w := run(t, home, false, "--", "/bin/sh", "-c", `stty raw -echo; printf 'ONE\033[6 q'; head -c 1 >/dev/null; printf 'TWO\033[3 q'; head -c 1 >/dev/null`)
	w.see("ONE")
	steadyBar := func(seq string) {
		t.Helper()
		waitFor(t, seq, func() bool { return strings.Contains(w.output(), seq) })
	}
	steadyBar("\x1b[6 q")
	w.typed("a")
	w.see("TWO")
	steadyBar("\x1b[3 q")
	if f := w.frame(); f.CursorShape != terminal.CursorUnderline || f.CursorSteady {
		t.Errorf("outer cursor %d %v", f.CursorShape, f.CursorSteady)
	}
	w.typed("a")
	w.see("terminou")
	w.typed("\x1dq")
	w.exit(0)
}

// A terminal that does not report mode 2027 still gets the whole row.
func TestJoinedEmojiKeepsTheRow(t *testing.T) {
	home := newHome(t)
	w := run(t, home, true, "--", "/bin/sh", "-c", `printf '\360\237\221\251\342\200\215\360\237\222\273\033[76G#\r\nDONE'; exec sleep 100`)
	w.see("DONE")
	if out := w.output(); !strings.Contains(out, "#") {
		t.Errorf("the last column was cut: %q", out)
	}
	w.typed("\x1dx")
	w.see("Fechar sessão?")
	w.typed("\x1b[C\r")
	w.see("nenhuma sessão")
	w.typed("\x1dq")
	w.exit(0)
}

// proxy stands between the screen and the background process on the socket
// path, records what the screen says and can drop its connections.
type proxy struct {
	mu    sync.Mutex
	conns []net.Conn
	said  []protocol.Msg
}

func (p *proxy) drop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
	p.conns = nil
}

func startProxy(t *testing.T, socket string) *proxy {
	t.Helper()
	real := socket + ".real"
	if err := os.Rename(socket, real); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{}
	t.Cleanup(func() {
		_ = l.Close()
		p.drop()
		if err := os.Rename(real, socket); err != nil {
			t.Error(err)
		}
	})
	go func() {
		for {
			front, err := l.Accept()
			if err != nil {
				return
			}
			back, err := net.Dial("unix", real)
			if err != nil {
				_ = front.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, front, back)
			p.mu.Unlock()
			go func() {
				_, _ = io.Copy(front, back)
				_ = front.Close()
			}()
			go func() {
				lines := bufio.NewScanner(front)
				lines.Buffer(nil, protocol.MaxMessage)
				for lines.Scan() {
					var m protocol.Msg
					_ = json.Unmarshal(lines.Bytes(), &m)
					p.mu.Lock()
					p.said = append(p.said, m)
					p.mu.Unlock()
					_, _ = back.Write(append(lines.Bytes(), '\n'))
				}
				_ = back.Close()
			}()
		}
	}()
	return p
}

// Item 12: only the connection drops, and the same session comes back.
func TestConnectionDropped(t *testing.T) {
	home := newHome(t)
	// Keeps the background process until the screen is connected.
	holder, _, err := session.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })
	p := startProxy(t, filepath.Join(home, ".palco", "palco.sock"))
	w := run(t, home, false, "--", "/bin/sh", "-c", `echo run >> runs; printf HERE; read x; echo "got $x"; exec sleep 100`)
	w.see("HERE")
	p.drop()
	w.see("sem conexão")
	waitFor(t, "the warning to go", func() bool { return !strings.Contains(w.text(), "sem conexão") })
	w.see("HERE")
	w.typed("after\r")
	w.see("got after")

	p.mu.Lock()
	var opens int
	var shown []string
	for _, m := range p.said {
		switch m.Type {
		case protocol.TypeOpen:
			opens++
		case protocol.TypeShow:
			shown = append(shown, m.ID)
		}
	}
	p.mu.Unlock()
	if opens != 1 || len(shown) < 2 || shown[0] == "" || shown[0] != shown[len(shown)-1] {
		t.Errorf("%d opens, shown %v", opens, shown)
	}
	file(t, filepath.Join(home, "runs"), "run\n")
	w.typed("\x1dq")
	w.exit(0)
}

// Item 14: SIGHUP and SIGQUIT also restore the terminal, and neither the
// background process nor the program comes to ignore them; closing a session
// depends on SIGHUP.
func TestTerminalRestoredAfterSignal(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGQUIT} {
		t.Run(sig.String(), func(t *testing.T) { restoredAfter(t, sig) })
	}
}

func restoredAfter(t *testing.T, sig syscall.Signal) {
	home := newHome(t)
	w := run(t, home, false, "--", "/bin/sh", "-c", "echo $$ > pid; printf HERE; exec sleep 100")
	w.see("HERE")
	data, err := os.ReadFile(filepath.Join(home, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	for name, pid := range map[string]string{"program": strings.TrimSpace(string(data)), "background process": strconv.Itoa(daemonPid(t, home))} {
		status, err := os.ReadFile("/proc/" + pid + "/status")
		if err != nil {
			t.Fatal(err)
		}
		_, rest, _ := strings.Cut(string(status), "SigIgn:")
		mask, err := strconv.ParseUint(strings.Fields(rest)[0], 16, 64)
		if err != nil || mask&(1<<(syscall.SIGHUP-1)|1<<(syscall.SIGQUIT-1)) != 0 {
			t.Errorf("%s ignores SIGHUP or SIGQUIT: %x %v", name, mask, err)
		}
	}
	if err := w.cmd.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	w.exit(0)
	if n := len(liveSessions(t)); n != 1 {
		t.Errorf("%d sessions", n)
	}
}

// The outer terminal is gone: the screen ends soon, with the hangup signal (as
// the window's terminal) or with failing reads and writes only.
func TestOuterTerminalGone(t *testing.T) {
	for name, controlling := range map[string]bool{"hangup": true, "errors only": false} {
		t.Run(name, func(t *testing.T) {
			home := newHome(t)
			master, tty, err := platform.OpenPTY()
			if err != nil {
				t.Fatal(err)
			}
			if err := platform.SetSize(master, 100, 30); err != nil {
				t.Fatal(err)
			}
			// The descriptor is blocking, and Close would wait for
			// the pending Read: only a non-blocking one hangs up at once.
			fd, err := syscall.Dup(int(master.Fd()))
			if err != nil {
				t.Fatal(err)
			}
			syscall.CloseOnExec(fd)
			if err := syscall.SetNonblock(fd, true); err != nil {
				t.Fatal(err)
			}
			_ = master.Close()
			master = os.NewFile(uintptr(fd), "ptmx")

			cmd := exec.Command(os.Args[0], "--", "/bin/sh", "-c", "printf HERE; exec sleep 100")
			cmd.Dir, cmd.Env = home, append(os.Environ(), "TERM=xterm-256color")
			cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: controlling}
			err = cmd.Start()
			_ = tty.Close()
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { _ = cmd.Wait(); close(done) }()
			defer func() { _ = cmd.Process.Kill(); <-done }()

			var seen strings.Builder
			buf := make([]byte, 4096)
			_ = master.SetReadDeadline(time.Now().Add(deadline))
			for !strings.Contains(seen.String(), "HERE") {
				n, err := master.Read(buf)
				if err != nil {
					t.Fatalf("%v: %q", err, seen.String())
				}
				seen.Write(buf[:n])
			}
			if err := master.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the screen is still running")
			}
			// -1 would be death by the signal.
			if code := cmd.ProcessState.ExitCode(); code < 0 {
				t.Errorf("exit %v", cmd.ProcessState)
			}
			if n := len(liveSessions(t)); n != 1 {
				t.Errorf("%d sessions", n)
			}
		})
	}
}

// An open too large to send ends the screen with an error, the terminal
// restored.
func TestOpenTooLarge(t *testing.T) {
	home := newHome(t)
	// Each control byte takes six bytes in the message.
	for i := range 14 {
		t.Setenv("BIG"+strconv.Itoa(i), strings.Repeat("\x01", 120_000))
	}
	w := run(t, home, false, "--", "/bin/sh", "-c", "exit 0")
	w.exit(1)
	if out := w.output(); !strings.Contains(out, "grandes demais") {
		t.Errorf("no error said: %q", out)
	}
	if n := len(liveSessions(t)); n != 0 {
		t.Errorf("%d sessions", n)
	}
}
