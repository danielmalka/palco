// Package prova1 proves the ten items of the first proof (PRD-001 2.2) through
// the palco binary, in a pseudoterminal, with a fake CLI. The outer terminal is
// the emulator library that is NOT under test, so that a library cannot hide its
// own mistake.
package prova1

import (
	"errors"
	"fmt"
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

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
	"github.com/danielmalka/palco/internal/terminal/tuiosvt"
)

const (
	deadline = 60 * time.Second // generous: a loaded machine is not a failure
	areaTop  = 4                // tabs, header and their lines
	chrome   = areaTop + 1      // rows that are not the program's: also the last line
	prefix   = "\x1d"
)

var (
	palcoBin, fakeBin string
	libs              = []string{"cvt"}
	emulators         = map[string]func(terminal.Size) terminal.Emulator{"cvt": cvtterm.New, "tuiosvt": tuiosvt.New}
	outerOf           = map[string]string{"cvt": "tuiosvt", "tuiosvt": "cvt"}
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "pb")
	if err != nil {
		panic(err)
	}
	palcoBin, fakeBin = filepath.Join(dir, "palco"), filepath.Join(dir, "fakecli")
	for _, args := range [][]string{
		{"build", "-o", palcoBin, "../../cmd/palco"},
		{"test", "-c", "-o", fakeBin, "../fakecli"},
	} {
		if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "go %s: %v\n%s", args, err, out)
			os.Exit(1)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// proof is one item with one library.
type proof struct {
	*testing.T
	item, lib, home string
}

// eachLib runs the item with both libraries.
func eachLib(t *testing.T, item string, fn func(p *proof)) {
	for _, lib := range libs {
		t.Run(lib, func(t *testing.T) {
			t.Parallel()
			fn(newProof(t, item, lib))
		})
	}
}

// newProof gives the test a short HOME, as socket paths are limited. At the end
// every session is ended and the background process must leave.
func newProof(t *testing.T, item, lib string) *proof {
	t.Helper()
	home, err := os.MkdirTemp("", "p")
	if err != nil {
		t.Fatal(err)
	}
	p := &proof{T: t, item: item, lib: lib, home: home}
	// The real binary runs here: no test warns the owner.
	if err := os.Mkdir(filepath.Join(home, ".palco"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".palco", "config.toml"), []byte("notificacao = \"nada\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		daemon := p.listener()
		if conn, sessions, err := p.dial(); err == nil {
			for _, s := range sessions {
				_ = conn.Send(protocol.Msg{Type: protocol.TypeClose, ID: s.ID})
			}
			for n := 0; n < len(sessions); {
				m, err := conn.Recv()
				if err != nil {
					break
				}
				if m.Type == protocol.TypeExited {
					n++
				}
			}
			_ = conn.Close()
		}
		// It leaves once its sessions have ended.
		p.until("the background process to leave", "Palco", func() bool { return daemon == 0 || gone(daemon) })
		_ = os.RemoveAll(home)
	})
	return p
}

// bad reports a failure with the item, the library and the probable cause.
func (p *proof) bad(cause, format string, args ...any) {
	p.Helper()
	p.Errorf("item=%s biblioteca=%s causa provável: %s: %s", p.item, p.lib, cause, fmt.Sprintf(format, args...))
}

func (p *proof) until(what, cause string, ok func() bool) bool {
	p.Helper()
	for end := time.Now().Add(deadline); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			p.bad(cause, "timed out waiting for %s", what)
			return false
		}
	}
	return true
}

func (p *proof) path(name string) string { return filepath.Join(p.home, name) }

func (p *proof) write(name, data string) string {
	p.Helper()
	if err := os.WriteFile(p.path(name), []byte(data), 0o600); err != nil {
		p.Fatal(err)
	}
	return p.path(name)
}

// listener is the background process of this test, 0 when there is none: who
// listens on the socket of its HOME. No other process is looked at.
func (p *proof) listener() int {
	// Behind a proxy, the socket of the process has another name.
	for _, name := range []string{".palco/palco.sock.real", ".palco/palco.sock"} {
		nc, err := net.Dial("unix", p.path(name))
		if err != nil {
			continue
		}
		pid, err := platform.PeerPID(nc)
		_ = nc.Close()
		if err == nil {
			return pid
		}
	}
	return 0
}

func (p *proof) daemon() int {
	p.Helper()
	pid := p.listener()
	if pid == 0 {
		p.Fatal("no background process")
	}
	return pid
}

// gone reports that there is no process of that number.
func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

// dial connects as a screen, which takes over from any window.
func (p *proof) dial() (*protocol.Conn, []protocol.SessionInfo, error) {
	nc, err := net.Dial("unix", p.path(".palco/palco.sock"))
	if err != nil {
		return nil, nil, err
	}
	conn := protocol.NewConn(nc)
	_ = conn.SetDeadline(time.Now().Add(deadline))
	if err := conn.Send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version}); err != nil {
		return nil, nil, errors.Join(err, conn.Close())
	}
	m, err := conn.Recv()
	if err != nil {
		return nil, nil, errors.Join(err, conn.Close())
	}
	return conn, m.Sessions, nil
}

// window is palco running in a pseudoterminal, with an emulator as the outer
// terminal.
type window struct {
	*proof
	cmd        *exec.Cmd
	pty        *os.File
	done       chan struct{}
	cols, rows int

	mu    sync.Mutex
	outer terminal.Emulator
	raw   strings.Builder
}

// start opens fakecli with args in a new window of 120x30.
func (p *proof) start(args ...string) *window {
	p.Helper()
	return p.run(120, 30, append([]string{"--", fakeBin}, args...)...)
}

// reopen is a window without a command, which opens on the overview, taken to
// the session with Esc.
func (p *proof) reopen(cols, rows int) *window {
	p.Helper()
	w := p.run(cols, rows)
	w.see("SESSÕES")
	w.typed("\x1b")
	return w
}

func (p *proof) run(cols, rows int, args ...string) *window {
	p.Helper()
	w := &window{
		proof: p, cmd: exec.Command(palcoBin, args...), done: make(chan struct{}), cols: cols, rows: rows,
		outer: emulators[outerOf[p.lib]](terminal.Size{Cols: cols, Rows: rows}),
	}
	w.cmd.Dir = p.home
	w.cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + p.home, "TERM=xterm-256color", "LANG=C.UTF-8", "FAKECLI=1"}
	master, err := platform.StartPTY(w.cmd, cols, rows)
	if err != nil {
		p.Fatal(err)
	}
	// Non-blocking, so that closing it hangs the terminal up at once.
	fd, err := syscall.Dup(int(master.Fd()))
	if err != nil {
		p.Fatal(err)
	}
	syscall.CloseOnExec(fd)
	if err := syscall.SetNonblock(fd, true); err != nil {
		p.Fatal(err)
	}
	_ = master.Close()
	w.pty = os.NewFile(uintptr(fd), "ptmx")
	read, pumped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		buf := make([]byte, 32<<10)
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
		defer close(pumped)
		buf := make([]byte, 4096)
		for {
			n, err := w.outer.Read(buf)
			if n > 0 {
				_, _ = w.pty.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		_ = w.cmd.Wait()
		close(w.done)
	}()
	p.Cleanup(func() {
		_ = w.cmd.Process.Kill()
		<-w.done
		_ = w.pty.Close()
		<-read
		_ = w.outer.Close()
		<-pumped
	})
	return w
}

func (w *window) resize(cols, rows int) {
	w.Helper()
	w.mu.Lock()
	w.cols, w.rows = cols, rows
	w.outer.Resize(terminal.Size{Cols: cols, Rows: rows})
	w.mu.Unlock()
	if err := platform.SetSize(w.pty, cols, rows); err != nil {
		w.Fatal(err)
	}
}

func (w *window) typed(s string) {
	w.Helper()
	if _, err := io.WriteString(w.pty, s); err != nil {
		w.Fatal(err)
	}
}

func (w *window) output() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.raw.String()
}

func (w *window) frame() terminal.Frame {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.outer.Frame()
}

// grid is the program's area as cells.
type grid struct {
	buf        uv.ScreenBuffer
	cols, rows int
}

// left is where the program's area starts, past the sidebar and the divider: a
// window below 112 columns has the rail of icons.
func left(cols int) int {
	if cols < 112 {
		return 7
	}
	return 35
}

// area cuts from lines the cells that start at column skip and row top.
func area(lines []string, skip, top, cols, rows int) grid {
	full := uv.NewScreenBuffer(skip+cols, top+rows)
	uv.NewStyledString(strings.Join(lines, "\n")).Draw(full, full.Bounds())
	g := grid{uv.NewScreenBuffer(cols, rows), cols, rows}
	for y := range rows {
		for x := range cols {
			if c := full.CellAt(skip+x, top+y); c != nil && !c.IsZero() {
				g.buf.SetCell(x, y, c)
			}
		}
	}
	return g
}

func (g grid) cell(x, y int) uv.Cell {
	if c := g.buf.CellAt(x, y); c != nil {
		return *c
	}
	return uv.Cell{}
}

func (g grid) row(y int) string {
	var b strings.Builder
	for x := range g.cols {
		b.WriteString(g.cell(x, y).Content)
	}
	return strings.TrimRight(b.String(), " ")
}

func (g grid) text() string {
	rows := make([]string, g.rows)
	for y := range rows {
		rows[y] = g.row(y)
	}
	return strings.Join(rows, "\n")
}

func (w *window) grid() grid {
	return area(w.frame().Lines, left(w.cols), areaTop, w.cols-left(w.cols), w.rows-chrome)
}

// emulatorFrame asks the background process for the frame, taking the screen
// over: for diagnosis, after a failure.
func (w *window) emulatorFrame() (terminal.Frame, error) {
	conn, sessions, err := w.dial()
	if err != nil {
		return terminal.Frame{}, err
	}
	defer func() { _ = conn.Close() }()
	if len(sessions) != 1 {
		return terminal.Frame{}, fmt.Errorf("%d sessions", len(sessions))
	}
	if err := conn.Send(protocol.Msg{Type: protocol.TypeShow, ID: sessions[0].ID, Cols: w.cols - left(w.cols), Rows: w.rows - chrome}); err != nil {
		return terminal.Frame{}, err
	}
	for {
		m, err := conn.Recv()
		if err != nil {
			return terminal.Frame{}, err
		}
		if m.Type == protocol.TypeFrame {
			return *m.Frame, nil
		}
	}
}

// expect waits for the outer screen to satisfy ok. If it does not, the frame of
// the emulator tells whose fault it probably is.
func (w *window) expect(what string, ok func(grid) bool) {
	w.Helper()
	for end := time.Now().Add(deadline); !ok(w.grid()); time.Sleep(5 * time.Millisecond) {
		if time.Now().Before(end) {
			continue
		}
		shown := w.grid().text()
		f, err := w.emulatorFrame()
		var cause, inner string
		switch g := area(f.Lines, 0, 0, w.cols-left(w.cols), w.rows-chrome); {
		case err != nil:
			cause = "Palco (sem quadro do emulador: " + err.Error() + ")"
		case ok(g):
			cause = "Bubble Tea (R54): o quadro do emulador está certo e a tela de fora não; descartar o leitor " + outerOf[w.lib]
		default:
			cause, inner = "biblioteca: o quadro do emulador já está errado", g.text()
		}
		w.bad(cause, "%s\n--- tela de fora:\n%s\n--- quadro do emulador:\n%s", what, shown, inner)
		w.FailNow()
	}
}

func (w *window) see(s string) {
	w.Helper()
	w.expect("no "+strconv.Quote(s), func(g grid) bool { return strings.Contains(g.text(), s) })
}

// quit leaves with ctrl+] q and waits for the window to close.
func (w *window) quit() {
	w.Helper()
	w.typed(prefix + "q")
	w.gone()
}

func (w *window) gone() {
	w.Helper()
	select {
	case <-w.done:
	case <-time.After(deadline):
		w.Fatalf("item=%s biblioteca=%s causa provável: Palco: the window did not leave", w.item, w.lib)
	}
}
