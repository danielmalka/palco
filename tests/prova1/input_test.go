package prova1

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/terminal"
)

// received waits for the program to have read exactly want so far. libraryOK
// says whether the library alone produces the expected bytes, which separates
// its faults from those of the screen.
func (p *proof) received(log, want, screenCause string, libraryOK func() bool) {
	p.Helper()
	var got []byte
	for end := time.Now().Add(deadline); ; time.Sleep(5 * time.Millisecond) {
		got, _ = os.ReadFile(log)
		if string(got) == want {
			return
		}
		if time.Now().After(end) || !strings.HasPrefix(want, string(got)) {
			cause := "biblioteca"
			if libraryOK() {
				cause = screenCause
			}
			p.bad(cause, "the program read %q, want %q", got, want)
			p.FailNow()
		}
	}
}

// encodes is what the library alone sends for k, after the program wrote modes.
func (p *proof) encodes(modes string, k terminal.Key, want string) func() bool {
	return func() bool {
		e := emulators[p.lib](terminal.Size{Cols: 20, Rows: 4})
		defer func() { _ = e.Close() }()
		out := make(chan []byte, 16)
		go func() {
			buf := make([]byte, 256)
			for {
				n, err := e.Read(buf)
				if err != nil {
					return
				}
				out <- append([]byte(nil), buf[:n]...)
			}
		}()
		_, _ = e.Write([]byte(modes))
		go e.SendKey(k)
		var got []byte
		for {
			select {
			case b := <-out:
				got = append(got, b...)
			case <-time.After(200 * time.Millisecond):
				return string(got) == want
			}
		}
	}
}

type press struct {
	name, in, want string
	key            terminal.Key
}

// The bytes the program reads for each key, per keyboard mode it asked for.
func TestTeclas(t *testing.T) {
	ctrl, alt, shift := int(uv.ModCtrl), int(uv.ModAlt), int(uv.ModShift)
	same := func(name, seq string, key terminal.Key) press { return press{name, seq, seq, key} }
	legacy := []press{
		same("up", "\x1b[A", terminal.Key{Code: uv.KeyUp}),
		same("down", "\x1b[B", terminal.Key{Code: uv.KeyDown}),
		same("right", "\x1b[C", terminal.Key{Code: uv.KeyRight}),
		same("left", "\x1b[D", terminal.Key{Code: uv.KeyLeft}),
		same("enter", "\r", terminal.Key{Code: uv.KeyEnter}),
		same("esc", "\x1b", terminal.Key{Code: uv.KeyEscape}),
		same("tab", "\t", terminal.Key{Code: uv.KeyTab}),
		same("shift+tab", "\x1b[Z", terminal.Key{Code: uv.KeyTab, Mod: shift}),
		same("backspace", "\x7f", terminal.Key{Code: uv.KeyBackspace}),
		same("ctrl+a", "\x01", terminal.Key{Code: 'a', Mod: ctrl}),
		same("ctrl+c", "\x03", terminal.Key{Code: 'c', Mod: ctrl}),
		same("ctrl+d", "\x04", terminal.Key{Code: 'd', Mod: ctrl}),
		same("ctrl+r", "\x12", terminal.Key{Code: 'r', Mod: ctrl}),
		same("ctrl+z", "\x1a", terminal.Key{Code: 'z', Mod: ctrl}),
		same("alt+b", "\x1bb", terminal.Key{Code: 'b', Mod: alt}),
		same("alt+f", "\x1bf", terminal.Key{Code: 'f', Mod: alt}),
		same("alt+enter", "\x1b\r", terminal.Key{Code: uv.KeyEnter, Mod: alt}),
		same("ctrl+right", "\x1b[1;5C", terminal.Key{Code: uv.KeyRight, Mod: ctrl}),
		same("alt+left", "\x1b[1;3D", terminal.Key{Code: uv.KeyLeft, Mod: alt}),
		same("home", "\x1b[H", terminal.Key{Code: uv.KeyHome}),
		same("end", "\x1b[F", terminal.Key{Code: uv.KeyEnd}),
		same("delete", "\x1b[3~", terminal.Key{Code: uv.KeyDelete}),
		same("page up", "\x1b[5~", terminal.Key{Code: uv.KeyPgUp}),
		same("page down", "\x1b[6~", terminal.Key{Code: uv.KeyPgDown}),
		same("f1", "\x1bOP", terminal.Key{Code: uv.KeyF1}),
		same("letter", "x", terminal.Key{Code: 'x', Text: "x"}),
	}
	application := []press{
		{"app up", "\x1b[A", "\x1bOA", terminal.Key{Code: uv.KeyUp}},
		{"app left", "\x1b[D", "\x1bOD", terminal.Key{Code: uv.KeyLeft}},
	}
	kitty := []press{
		same("shift+enter", "\x1b[13;2u", terminal.Key{Code: uv.KeyEnter, Mod: shift}),
		same("ctrl+c", "\x1b[99;5u", terminal.Key{Code: 'c', Mod: ctrl}),
		same("alt+b", "\x1b[98;3u", terminal.Key{Code: 'b', Mod: alt}),
		same("esc", "\x1b[27u", terminal.Key{Code: uv.KeyEscape}),
		{"shift+tab", "\x1b[Z", "\x1b[9;2u", terminal.Key{Code: uv.KeyTab, Mod: shift}},
	}
	for name, mode := range map[string]struct {
		modes string
		keys  []press
	}{"legacy": {"", legacy}, "application cursor": {"\x1b[?1h", application}, "kitty": {"\x1b[>1u", kitty}} {
		t.Run(name, func(t *testing.T) {
			eachLib(t, "Teclas", func(p *proof) {
				log := p.path("log")
				w := p.start("-modes", mode.modes+"READY", "-log", log)
				w.see("READY")
				var want string
				for _, k := range mode.keys {
					want += k.want
					w.typed(k.in)
					p.received(log, want, "Bubble Tea ou Palco ("+k.name+")", p.encodes(mode.modes, k.key, k.want))
				}
			})
		})
	}
}

// Several lines arrive whole, between the markers, with no Enter after them.
func TestColar(t *testing.T) {
	eachLib(t, "Colar", func(p *proof) {
		log := p.path("log")
		w := p.start("-modes", "\x1b[?2004hREADY", "-log", log)
		w.see("READY")
		var want string
		for _, text := range []string{
			"primeira linha com ação\rsegunda linha: às vezes, não\rterceira: ç ã õ é ê í ó ú â",
			"with\nline feeds\n\tand a tab\n",
			strings.Repeat("comprida é ", 5000) + "\rfim",
		} {
			paste := "\x1b[200~" + text + "\x1b[201~"
			want += paste
			w.typed(paste)
			p.received(log, want, "Bubble Tea ou Palco", func() bool { return true })
		}
		w.typed("x") // nothing else was on its way
		p.received(log, want+"x", "Palco", func() bool { return true })
	})
}

// A click and the wheel arrive at the position in the program's area.
func TestMouse(t *testing.T) {
	eachLib(t, "Mouse", func(p *proof) {
		log := p.path("log")
		w := p.start("-modes", "\x1b[?1002h\x1b[?1006hREADY", "-log", log)
		w.see("READY")
		var want string
		for _, e := range []struct{ in, want string }{
			{"\x1b[<0;41;9M\x1b[<0;41;9m", "\x1b[<0;6;5M\x1b[<0;6;5m"}, // click, on the release
			{"\x1b[<64;51;11M", "\x1b[<64;16;7M"},                      // wheel up
			{"\x1b[<65;51;11M", "\x1b[<65;16;7M"},                      // and down
			{"\x1b[<2;36;5M", "\x1b[<2;1;1M"},                          // right button, first cell
			{"\x1b[<2;36;5m", "\x1b[<2;1;1m"},
			{"\x1b[<2;120;29M", "\x1b[<2;85;25M"},  // last cell
			{"\x1b[<34;90;28M", "\x1b[<34;55;24M"}, // drag
			{"\x1b[<2;90;28m", "\x1b[<2;55;24m"},
			{"\x1b[<0;41;9M\x1b[<32;50;9M\x1b[<0;50;9m", ""},               // left drag: Palco selects
			{"\x1b[<0;10;5M\x1b[<0;10;5m\x1b[<64;10;5M", ""},               // over the sidebar
			{"\x1b[<0;50;3M\x1b[<0;50;3m\x1b[<0;50;30M\x1b[<0;50;30m", ""}, // header and last line
			{"\x1b[<16;41;9M\x1b[<16;41;9m", "\x1b[<16;6;5M\x1b[<16;6;5m"}, // ctrl+click
		} {
			want += e.want
			w.typed(e.in)
			p.received(log, want, "Bubble Tea ou Palco", func() bool { return true })
		}
	})
}

// The prefix never reaches the program alone, and twice sends one.
func TestPrefixo(t *testing.T) {
	for name, mode := range map[string]struct{ modes, key, one string }{
		"legacy":          {"", prefix, prefix},
		"kitty":           {"\x1b[>1u", "\x1b[93;5u", "\x1b[93;5u"},
		"modifyOtherKeys": {"\x1b[>4;2m", "\x1b[27;5;93~", "\x1b[27;5;93~"},
	} {
		t.Run(name, func(t *testing.T) {
			eachLib(t, "Prefixo", func(p *proof) {
				log := p.path("log")
				w := p.start("-modes", mode.modes+"READY", "-log", log)
				w.see("READY")
				lib := p.encodes(mode.modes, terminal.Key{Code: ']', Mod: int(uv.ModCtrl)}, mode.one)
				w.typed(mode.key) // once: the next key is Palco's too
				p.bar(w)
				w.typed("z")
				w.typed("a")
				p.received(log, "a", "Palco", lib)
				w.typed(mode.key + mode.key) // twice: one
				w.typed("b")
				p.received(log, "a"+mode.one+"b", "Palco", lib)
			})
		})
	}
}

// bar waits for the bar to offer what the prefix does.
func (p *proof) bar(w *window) {
	p.Helper()
	p.until("the prefix on the bar", "Palco", func() bool {
		return strings.Contains(area(w.frame().Lines, 0, w.rows-1, w.cols, 1).text(), "aperte a tecla do atalho")
	})
}

// numbers are the line numbers on the rows of g, which must follow one another.
func numbers(g grid) []int {
	var out []int
	for y := range g.rows {
		rest, ok := strings.CutPrefix(g.row(y), "line ")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimRight(rest, ".")); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// run is the numbers from a to b.
func run(a, b int) []int {
	out := make([]int, b-a+1)
	for i := range out {
		out[i] = a + i
	}
	return out
}

const (
	history = 4000             // terminal.ScrollbackLines, written as a literal on purpose
	full    = history + 25 - 1 // lines that fit: the history and the screen, less the cursor's row
)

func wheel(n int, up bool) string {
	button := 65
	if up {
		button = 64
	}
	return strings.Repeat(fmt.Sprintf("\x1b[<%d;45;9M", button), n)
}

// The wheel reaches the first line of an answer that fills the whole history.
func TestRolagem(t *testing.T) {
	eachLib(t, "Rolagem", func(p *proof) {
		if history != terminal.ScrollbackLines {
			p.Fatalf("history is %d lines now", terminal.ScrollbackLines)
		}
		w := p.start("-lines", strconv.Itoa(full))
		bottom := func(g grid) bool { return slices.Equal(numbers(g), run(full-23, full)) }
		w.expect("the end of the answer", bottom)
		w.typed(wheel(10, true))
		w.expect("30 lines up", func(g grid) bool { return slices.Equal(numbers(g), run(full-53, full-29)) })
		w.typed(wheel(1500, true))
		w.expect("the first line", func(g grid) bool { return slices.Equal(numbers(g), run(1, 25)) && g.row(0) == "line 00001" })
		p.until("the cursor to hide while scrolled back", "biblioteca ou Palco", func() bool { return !w.frame().CursorVisible })
		w.typed(wheel(5, false))
		w.expect("15 lines down", func(g grid) bool { return slices.Equal(numbers(g), run(16, 40)) })
		w.typed("a") // typing goes back to the end
		w.expect("the end again", bottom)
	})
}
