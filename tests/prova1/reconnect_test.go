package prova1

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielmalka/palco/internal/terminal"
)

// closings are the ways a window goes away without ending its session.
var closings = map[string]func(w *window){
	"ctrl+] q": func(w *window) { w.quit() },
	"kill -9":  func(w *window) { _ = w.cmd.Process.Signal(syscall.SIGKILL); w.gone() },
	"SIGHUP":   func(w *window) { _ = w.cmd.Process.Signal(syscall.SIGHUP); w.gone() },
	// The terminal itself is gone, as when its window is closed or SSH drops.
	"terminal closed": func(w *window) { _ = w.pty.Close(); w.gone() },
}

type shot struct {
	lines   []string
	x, y    int
	visible bool
	shape   terminal.CursorShape
	steady  bool
}

func (w *window) shot() shot {
	f := w.frame()
	if !f.CursorVisible { // a hidden cursor rests wherever the painting stopped
		return shot{lines: f.Lines}
	}
	return shot{f.Lines, f.CursorX, f.CursorY, true, f.CursorShape, f.CursorSteady}
}

func sameShot(a, b shot) bool {
	return slices.EqualFunc(a.lines, b.lines, sameCells) && a.x == b.x && a.y == b.y && a.visible == b.visible && a.shape == b.shape && a.steady == b.steady
}

// meterText is the meter beside the name: it reads the machine, so it is blanked
// before two screens are compared.
var meterText = regexp.MustCompile(`(cpu \d+% · )?mem \d+%`)

func still(row string) string {
	return meterText.ReplaceAllStringFunc(row, func(s string) string { return strings.Repeat(" ", ansi.StringWidth(s)) })
}

// sameCells compares two rows cell by cell. Coming from the overview, the
// renderer may leave another text color on a blank, which nothing shows.
func sameCells(a, b string) bool {
	a, b = still(a), still(b)
	width := max(ansi.StringWidth(a), ansi.StringWidth(b))
	x, y := uv.NewScreenBuffer(width, 1), uv.NewScreenBuffer(width, 1)
	uv.NewStyledString(a).Draw(x, x.Bounds())
	uv.NewStyledString(b).Draw(y, y.Bounds())
	for i := range width {
		p, q := *x.CellAt(i, 0), *y.CellAt(i, 0)
		if p.Content == " " {
			p.Style.Fg, q.Style.Fg = nil, nil
		}
		if !p.Equal(&q) {
			return false
		}
	}
	return true
}

// differ tells where two shots part.
func differ(a, b shot) string {
	for y := range min(len(a.lines), len(b.lines)) {
		if a.lines[y] != b.lines[y] {
			return fmt.Sprintf("row %d was %q, is %q", y, a.lines[y], b.lines[y])
		}
	}
	a.lines, b.lines = nil, nil
	return fmt.Sprintf("was %+v, is %+v", a, b)
}

// ends waits for two whole views and takes them: the end, with the cursor where
// the program left it, and the first lines. A view still being painted is not
// taken.
func (w *window) ends(last int) (bottom, top shot) {
	w.Helper()
	const mark = "cor fundo 漢字 ação END>"
	// The text is expected first, which tells whose fault a wrong one is; then
	// the cursor, painted after it.
	text := func(g grid) bool { return slices.Equal(numbers(g), run(last-23, last)) && g.row(24) == mark }
	end := func() {
		w.expect("the end", text)
		w.until("the cursor of the end", "biblioteca ou Palco", func() bool {
			f := w.frame()
			return text(w.grid()) && f.CursorVisible && f.CursorX == left(w.cols)+6 && f.CursorY == areaTop+19 &&
				f.CursorShape == terminal.CursorBar
		})
	}
	end()
	bottom = w.shot()
	w.typed(wheel(1500, true))
	first := func(g grid) bool { return slices.Equal(numbers(g), run(1, 25)) }
	w.expect("the first lines", first)
	w.until("the cursor to hide", "biblioteca ou Palco", func() bool { return first(w.grid()) && !w.frame().CursorVisible })
	top = w.shot()
	w.typed(wheel(1500, false))
	end()
	return bottom, top
}

// ADR-001 5.1: an idle program comes back identical, cursor and history too.
func TestReconectarParado(t *testing.T) {
	for name, closing := range closings {
		t.Run(name, func(t *testing.T) {
			eachLib(t, "Reconectar (1, parado, "+name+")", func(p *proof) {
				// Colours, wide cells and a bar cursor left mid-screen.
				lines := p.write("all", numberedText(300)+"\x1b[1;38;5;208mcor\x1b[m \x1b[48;2;1;2;3mfundo\x1b[m 漢字 ação END>\x1b[6 q\x1b[20;7H")
				w := p.start("-paint", lines)
				bottom, top := w.ends(300)
				closing(w)
				again := p.reopen(120, 30)
				bottom2, top2 := again.ends(300)
				if !sameShot(bottom, bottom2) {
					p.bad("biblioteca ou Palco", "the end came back different: %s", differ(bottom, bottom2))
				}
				if !sameShot(top, top2) {
					p.bad("biblioteca ou Palco", "the first lines came back different: %s", differ(top, top2))
				}
			})
		})
	}
}

func numberedText(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		s := strconv.Itoa(100000 + i)
		b.WriteString("line " + s[1:] + "\r\n")
	}
	return b.String()
}

// ADR-001 5.2 and 5.3: the program works and asks for the cursor position with
// no window; all of it is there afterwards, once each.
func TestReconectarTrabalhando(t *testing.T) {
	for name, closing := range closings {
		t.Run(name, func(t *testing.T) {
			eachLib(t, "Reconectar (2 e 3, trabalhando, "+name+")", func(p *proof) {
				const n = 300
				gate, reply, done := p.path("gate"), p.path("reply"), p.path("done")
				w := p.start("-modes", "WAITING\r\n", "-gate", gate, "-work", strconv.Itoa(n), "-ask", reply, "-done", done)
				w.see("WAITING")
				closing(w)
				p.write("gate", "")
				if !p.until("the work and the cursor reply with no window", "biblioteca ou Palco", exists(done)) {
					p.FailNow()
				}
				// The cursor is on the last row, after the lines.
				if got, _ := os.ReadFile(reply); string(got) != "\x1b[25;1R" {
					p.bad("biblioteca", "cursor position reply %q", got)
				}
				again := p.reopen(120, 30)
				again.expect("the end of the work", func(g grid) bool { return slices.Equal(numbers(g), run(n-23, n)) })
				again.everyLine(n)
			})
		})
	}
}

// everyLine walks from the line WAITING through the n numbered lines after it,
// three at a time: none may be missing or come twice.
func (w *window) everyLine(n int) {
	w.Helper()
	w.typed(wheel(200, true))
	w.expect("the start", func(g grid) bool { return g.row(0) == "WAITING" && slices.Equal(numbers(g), run(1, 24)) })
	seen := numbers(w.grid())
	for seen[len(seen)-1] < n {
		last := seen[len(seen)-1]
		next := min(last+3, n)
		w.typed(wheel(1, false))
		// The whole view: the top moves three lines, and stops where the
		// cursor's row, which has no number, is the last one.
		whole := run(min(last+3-24, n-23), next)
		w.expect("three lines down, in order", func(g grid) bool { return slices.Equal(numbers(g), whole) })
		seen = append(seen, run(last+1, next)...)
	}
	if !slices.Equal(seen, run(1, n)) {
		w.bad("biblioteca ou Palco", "lines seen: %v", seen)
	}
}

func exists(path string) func() bool {
	return func() bool { _, err := os.Stat(path); return err == nil }
}

// ADR-001 5.4: coming back at another size redraws with nothing left over.
func TestReconectarOutroTamanho(t *testing.T) {
	for name, size := range map[string][2]int{"smaller": {70, 15}, "larger": {140, 45}} {
		t.Run(name, func(t *testing.T) {
			eachLib(t, "Reconectar (4, outro tamanho, "+name+")", func(p *proof) {
				w := p.start("-tui")
				first := sizeScreen(85, 25)
				w.expect("the first screen", func(g grid) bool { return rows(g, first...) })
				w.quit()
				again := p.reopen(size[0], size[1])
				want := sizeScreen(size[0]-left(size[0]), size[1]-chrome)
				again.expect("the redraw", func(g grid) bool { return rows(g, want...) && again.barClean() })
			})
		})
	}
}

// ADR-001 5.6: killing the background process leaves no program behind, and only
// the owner reaches the folder and the socket.
func TestReconectarProcessoEPermissoes(t *testing.T) {
	eachLib(t, "Reconectar (6)", func(p *proof) {
		pid := p.path("pid")
		w := p.start("-pid", pid, "-modes", "READY")
		w.see("READY")
		for path, want := range map[string]os.FileMode{".palco": 0o700 | os.ModeDir, ".palco/palco.sock": 0o600 | os.ModeSocket} {
			info, err := os.Stat(p.path(path))
			if err != nil || info.Mode() != want {
				p.bad("Palco", "%s is %v %v, want %v", path, info.Mode(), err, want)
			}
		}
		data, err := os.ReadFile(pid)
		if err != nil {
			p.Fatal(err)
		}
		program, _ := strconv.Atoi(string(data))
		if err := syscall.Kill(p.daemon(), syscall.SIGKILL); err != nil {
			p.Fatal(err)
		}
		p.until("the program to end with the background process", "Palco", func() bool { return gone(program) })
	})
}

func TestReconectarOutroUsuario(t *testing.T) {
	t.Skip("not-run: connecting as another user needs a second user (no sudo); only the permissions are proved")
}
