package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

const deadline = 20 * time.Second

// TestMain also is palco itself, screen and background process.
func TestMain(m *testing.M) {
	if os.Getenv("PALCO_TEST_PANIC") == "1" && len(os.Args) == 1 {
		panicking()
	}
	if os.Getenv("PALCO_TEST_MAIN") == "1" || len(os.Args) == 2 && os.Args[1] == "daemon" {
		// No test warns the owner for real.
		platform.PowerShell, platform.NotifySend, platform.SoundPlayers = "", "/bin/true", nil
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(deadline); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// newHome points HOME at a short folder, as socket paths are limited. At the end
// it ends every session and waits for the background process to leave.
func newHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("", "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PALCO_TEST_MAIN", "1")
	t.Setenv("GORACE", "log_path="+filepath.Join(home, "race"))
	socket := filepath.Join(home, ".palco", "palco.sock")
	t.Cleanup(func() {
		if _, err := os.Stat(socket); err == nil {
			endSessions(t)
			waitFor(t, "the background process to leave", func() bool {
				_, err := os.Stat(socket)
				return errors.Is(err, os.ErrNotExist)
			})
		}
		reports, _ := filepath.Glob(filepath.Join(home, "race.*"))
		for _, r := range reports {
			data, _ := os.ReadFile(r)
			t.Errorf("race:\n%s", data)
		}
		_ = os.RemoveAll(home)
	})
	return home
}

func endSessions(t *testing.T) {
	t.Helper()
	conn, sessions, err := session.Connect()
	if err != nil {
		t.Error(err)
		return
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(deadline))
	for _, s := range sessions {
		_ = conn.Send(protocol.Msg{Type: protocol.TypeClose, ID: s.ID})
	}
	for n := 0; n < len(sessions); {
		m, err := conn.Recv()
		if err != nil {
			t.Error(err)
			return
		}
		if m.Type == protocol.TypeExited {
			n++
		}
	}
}

func liveSessions(t *testing.T) []protocol.SessionInfo {
	t.Helper()
	conn, sessions, err := session.Connect()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	return sessions
}

// window is palco running in a pseudoterminal, with an emulator as the outer
// terminal.
type window struct {
	t    *testing.T
	cmd  *exec.Cmd
	pty  *os.File
	done chan struct{}
	code int

	mu    sync.Mutex
	outer terminal.Emulator
	raw   strings.Builder
}

// run starts palco in dir. A mute outer terminal answers no query.
func run(t *testing.T, dir string, mute bool, args ...string) *window {
	t.Helper()
	w := &window{t: t, cmd: exec.Command(os.Args[0], args...), done: make(chan struct{}), outer: cvtterm.New(terminal.Size{Cols: 120, Rows: 30})}
	w.outer.SetColors(rgb(0x40, 0x50, 0x60), rgb(0x10, 0x20, 0x30))
	w.cmd.Dir = dir
	w.cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	var err error
	if w.pty, err = platform.StartPTY(w.cmd, 120, 30); err != nil {
		t.Fatal(err)
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		buf := make([]byte, 4096)
		for {
			n, err := w.pty.Read(buf)
			w.mu.Lock()
			w.raw.Write(buf[:n])
			_, _ = w.outer.Write(buf[:n])
			w.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := w.outer.Read(buf)
			if n > 0 && !mute {
				_, _ = w.pty.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		_ = w.cmd.Wait()
		w.code = w.cmd.ProcessState.ExitCode()
		<-read
		close(w.done)
	}()
	t.Cleanup(func() {
		_ = w.cmd.Process.Kill()
		<-w.done
		_ = w.pty.Close()
	})
	return w
}

func (w *window) frame() terminal.Frame {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.outer.Frame()
}

func (w *window) text() string { return ansi.Strip(strings.Join(w.frame().Lines, "\n")) }

func (w *window) output() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.raw.String()
}

func (w *window) see(s string) {
	w.t.Helper()
	for end := time.Now().Add(deadline); !strings.Contains(w.text(), s); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Fatalf("no %q on screen:\n%s\n%q", s, w.text(), w.output())
		}
	}
}

func (w *window) typed(s string) {
	w.t.Helper()
	if _, err := io.WriteString(w.pty, s); err != nil {
		w.t.Fatal(err)
	}
}

// exit waits for palco to leave and checks the terminal is as it was.
func (w *window) exit(code int) {
	w.t.Helper()
	select {
	case <-w.done:
	case <-time.After(deadline):
		w.t.Fatalf("palco did not leave:\n%s", w.text())
	}
	if w.code != code {
		w.t.Errorf("exit %d, want %d: %s", w.code, code, w.text())
	}
	out := w.output()
	for _, p := range [][2]string{
		{"\x1b[?1049h", "\x1b[?1049l"}, {"\x1b[?1002h", "\x1b[?1002l"}, {"\x1b[?1006h", "\x1b[?1006l"},
		{"\x1b[?1004h", "\x1b[?1004l"}, {"\x1b[?2004h", "\x1b[?2004l"}, {"\x1b[>4;2m", "\x1b[>4m"},
		{"\x1b[=", "\x1b[<"}, {"\x1b[>1u", "\x1b[<"}, {"\x1b[1 q", "\x1b[0 q"}, {"\x1b[?25l", "\x1b[?25h"},
	} {
		if on := strings.LastIndex(out, p[0]); on >= 0 && strings.LastIndex(out, p[1]) < on {
			w.t.Errorf("%q left on: %q", p[0], out)
		}
	}
}

func rgb(r, g, b uint8) uvColor { return uvColor{r, g, b} }

type uvColor struct{ r, g, b uint8 }

func (c uvColor) RGBA() (uint32, uint32, uint32, uint32) {
	return uint32(c.r) * 0x101, uint32(c.g) * 0x101, uint32(c.b) * 0x101, 0xffff
}

func file(t *testing.T, path, want string) {
	t.Helper()
	var got []byte
	for end := time.Now().Add(deadline); ; time.Sleep(10 * time.Millisecond) {
		got, _ = os.ReadFile(path)
		if string(got) == want {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%s: got %q, want %q", filepath.Base(path), got, want)
		}
	}
}

// Items 1, 3, 4, 6, 7, 8, 9, 10 and 14 through the real screen.
func TestScreenEndToEnd(t *testing.T) {
	home := newHome(t)
	const line = "\x1b[1;38;2;200;100;50mbold\x1b[m \x1b[4:3mcurl\x1b[m \x1b]8;;https://x.test\x07link\x1b]8;;\x07 宽é|"
	if err := os.WriteFile(filepath.Join(home, "line"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARK", "from the window")
	w := run(t, home, false, "--", "/bin/sh", "-c",
		`echo "$MARK" > mark; stty raw -echo; printf '\033]11;?\007\033]10;?\007'; head -c 48 > t; mv t colors
		printf '\033[?2004h\033[?1000h\033[?1006h\033[?1004h\033[>1u'; cat line
		trap 'stty size > size' WINCH; stty size > size; printf '\r\nREADY'
		exec 3<&0; cat <&3 >> in & while :; do wait; done`)
	w.see("READY")
	w.see("Palco")
	file(t, filepath.Join(home, "size"), "25 85\n")
	file(t, filepath.Join(home, "mark"), "from the window\n")
	colors, err := os.ReadFile(filepath.Join(home, "colors"))
	if err != nil || !strings.Contains(string(colors), "rgb:1010/2020/3030") || !strings.Contains(string(colors), "rgb:4040/5050/6060") {
		t.Errorf("colors %q %v", colors, err)
	}

	f := w.frame()
	want := uv.NewScreenBuffer(85, 1)
	uv.NewStyledString(line).Draw(want, want.Bounds())
	got := uv.NewScreenBuffer(120, 1)
	uv.NewStyledString(f.Lines[4]).Draw(got, got.Bounds())
	for x := range 85 {
		if a, b := got.CellAt(35+x, 0), want.CellAt(x, 0); !a.Equal(b) {
			t.Errorf("column %d: %+v, want %+v", x, a, b)
		}
	}
	if !f.CursorVisible || f.CursorX != 35+len("READY") || f.CursorY != 5 {
		t.Errorf("cursor %+v", f)
	}

	for _, typed := range []string{
		"a", "\x1b[13;2u", "\x1b[99;5u", "\x1b[99;3u", // a, shift+enter, ctrl+c, alt+c
		"\x1b[93;5u", "z", // prefix and an unknown key: nothing
		"\x1b[93;5u", "\x1b[93;5u", // twice: one
		"\x1b[200~x\ry\x1dq\x1b[201~",
		"\x1b[<0;10;5M\x1b[<0;10;5m", // over the bar: nothing
		"\x1b[<0;41;9M\x1b[<32;42;9M\x1b[<0;42;9m\x1b[<64;41;9M",
		"\x1b[O\x1b[I",
	} {
		w.typed(typed)
		time.Sleep(20 * time.Millisecond) // one event at a time, as a person types
	}
	// Motion is reported to a program that asked for it only; this one asked
	// for clicks.
	file(t, filepath.Join(home, "in"),
		"a\x1b[13;2u\x1b[99;5u\x1b[99;3u\x1b[93;5u\x1b[200~x\ry\x1dq\x1b[201~"+
			"\x1b[<0;6;5M\x1b[<0;7;5m\x1b[<64;6;5M\x1b[O\x1b[I")

	if err := platform.SetSize(w.pty, 90, 20); err != nil {
		t.Fatal(err)
	}
	file(t, filepath.Join(home, "size"), "15 83\n")
	for _, cols := range []int{10, 90} {
		if err := platform.SetSize(w.pty, cols, 20); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	file(t, filepath.Join(home, "size"), "15 83\n")

	w.typed("\x1b[93;5uq")
	w.exit(0)
	if n := len(liveSessions(t)); n != 1 {
		t.Errorf("%d sessions after q", n)
	}
}

// Items 2, 5, 11, 12 and 13.
func TestSessionsAcrossWindows(t *testing.T) {
	home := newHome(t)
	first := run(t, home, true, "--", "/bin/sh", "-c", "echo $$ > pid; printf HERE; read x; printf 'BYE\\n'; exit 3")
	first.see("HERE") // a silent outer terminal does not stop it from opening
	if err := first.cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	<-first.done

	second := run(t, home, false)
	second.toSession()
	second.see("HERE")
	liveSessions(t) // takes over from second
	second.exit(0)
	if !strings.Contains(second.text(), "aberto em outra janela") {
		t.Errorf("replaced: %s", second.text())
	}

	third := run(t, home, false)
	third.toSession()
	third.see("HERE")
	third.typed("\r")
	third.see("terminou: código 3")
	third.see("BYE")
	third.typed("\x1dq")
	third.exit(0)

	// ctrl+] x asks; "Encerrar" ends the session and closes its card.
	fourth := run(t, home, false, "--", "/bin/sh", "-c", "printf ALIVE; exec sleep 100")
	fourth.see("ALIVE")
	fourth.typed("\x1dx")
	fourth.see("Fechar sessão?")
	fourth.typed("\x1b[C\r")
	fourth.see("nenhuma sessão")
	fourth.typed("\x1dq")
	fourth.exit(0)

	// Asked to end, it restores the terminal.
	fifth := run(t, home, false, "--", "/bin/sh", "-c", "printf FIFTH; exec sleep 100")
	fifth.see("FIFTH")
	if err := fifth.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	fifth.exit(0)
}

// Item 12: the background process dies, and there is no session to come back to.
func TestBackgroundProcessLost(t *testing.T) {
	home := newHome(t)
	w := run(t, home, false, "--", "/bin/sh", "-c", "printf HERE; exec sleep 100")
	w.see("HERE")
	pid := daemonPid(t, home)
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	w.see("a sessão não existe mais")
	w.exit(1)
	if got := liveSessions(t); len(got) != 0 {
		t.Errorf("opened again: %+v", got)
	}
}

// daemonPid finds the background process of this test by its HOME.
func daemonPid(t *testing.T, home string) int {
	t.Helper()
	out, err := exec.Command("pgrep", "-f", " daemon$").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range strings.Fields(string(out)) {
		env, _ := os.ReadFile("/proc/" + field + "/environ")
		if strings.Contains(string(env), "HOME="+home+"\x00") {
			var pid int
			for _, c := range field {
				pid = pid*10 + int(c-'0')
			}
			return pid
		}
	}
	t.Fatal("no background process")
	return 0
}

// The session is shown as it was in the next window.
func TestNextWindowShowsTheSameScreen(t *testing.T) {
	const attributes = "?62;1;22;28c" // cvt's answer to DA1
	home := newHome(t)
	first := run(t, home, false, "--", "/bin/sh", "-c",
		`stty raw -echo; printf '\033[c'; head -c `+strconv.Itoa(len(attributes)+2)+` > t; mv t da
		printf 'HERE '; head -c 3 > t; mv t typed; printf 'GOT'; exec sleep 100`)
	first.see("HERE")
	file(t, filepath.Join(home, "da"), "\x1b["+attributes)
	first.typed("abc")
	first.see("HERE GOT")
	file(t, filepath.Join(home, "typed"), "abc")
	before := first.frame()
	first.typed("\x1dq")
	first.exit(0)

	again := run(t, home, false)
	again.toSession()
	again.see("HERE GOT")
	// Cell by cell: coming from the overview, the renderer may leave another text
	// color on a blank, which nothing shows.
	if after := again.frame(); !slices.EqualFunc(before.Lines, after.Lines, sameCells) {
		t.Errorf("came back as %q, was %q", after.Lines, before.Lines)
	}
	again.typed("\x1dq")
	again.exit(0)
}

// Items 1 and 2: failures leave the terminal untouched and say why.
func TestCommandLineErrors(t *testing.T) {
	home := newHome(t)
	palco := func(args ...string) (string, int) {
		cmd := exec.Command(os.Args[0], args...)
		cmd.Dir = home
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	for _, c := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"--emulator", "cvt", "--", "sh"}, "opção inválida", 1},
		{[]string{"--nope"}, "opção inválida", 1},
		{[]string{"--"}, "falta o comando", 1},
		{[]string{"sh"}, "use --", 1},
		{[]string{"--session", "x"}, "opção inválida", 1},
		{[]string{"nope\x1b[2J"}, "use -- antes do comando: nope?[2J", 1},
	} {
		out, code := palco(c.args...)
		if code != c.code || !strings.Contains(out, c.want) || strings.Contains(out, "\x1b") {
			t.Errorf("%q: exit %d, %q", c.args, code, out)
		}
	}

	// With no session the window opens empty.
	empty := run(t, home, false)
	empty.see("nenhuma sessão")
	empty.typed("\x1dq")
	empty.exit(0)

	w := run(t, home, false, "--", "no-such-program-xyz")
	w.exit(1)
	if out := w.output(); !strings.Contains(out, "no-such-program-xyz") || strings.Contains(out, "\x1b[?1049h") {
		t.Errorf("missing program: %q", out)
	}

	for _, name := range []string{"first-program", "second-program"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/bin/sh\nprintf STARTED; exec sleep 100\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		open := run(t, home, false, "--", filepath.Join(home, name))
		open.see("STARTED")
		open.typed("\x1dq")
		open.exit(0)
	}
	// Both have a card in the next window.
	both := run(t, home, false)
	waitFor(t, "two cards", func() bool { return strings.Count(both.text(), "╭─") == 2 })
	both.typed("\x1dq")
	both.exit(0)
	if n := len(liveSessions(t)); n != 2 {
		t.Errorf("%d sessions", n)
	}
}
