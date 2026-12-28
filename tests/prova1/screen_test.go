package prova1

import (
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func rows(g grid, want ...string) bool {
	for y := range g.rows {
		var w string
		if y < len(want) {
			w = want[y]
		}
		if g.row(y) != w {
			return false
		}
	}
	return true
}

// cursor waits for the outer cursor to be on a cell of the program's area.
func (w *window) cursor(x, y int) {
	w.Helper()
	w.until(fmt.Sprintf("the cursor at %d,%d", x, y), "biblioteca ou Palco", func() bool {
		f := w.frame()
		return f.CursorVisible && f.CursorX == left(w.cols)+x && f.CursorY == areaTop+y
	})
}

// Text and position as written, with nothing left over from what was erased.
func TestTela(t *testing.T) {
	eachLib(t, "Tela", func(p *proof) {
		file := p.write("paint", "top left"+
			"\x1b[3;10Hat 3,10"+
			"\x1b[4;1Ha long line that is overwritten\r\x1b[Kshort"+
			"\x1b[5;1Hleftover leftover\x1b[5;9H\x1b[K"+
			"\x1b[6;1Hgone\x1b[6;1H\x1b[2K"+
			"\x1b[7;1H"+strings.Repeat("=", 85)+"next"+ // wraps at the edge
			"\x1b[25;79Hbottom!")
		w := p.start("-paint", file)
		want := make([]string, 25)
		want[0] = "top left"
		want[2] = "         at 3,10"
		want[3] = "short"
		want[4] = "leftover"
		want[6] = strings.Repeat("=", 85)
		want[7] = "next"
		want[24] = strings.Repeat(" ", 78) + "bottom!"
		w.expect("the painted screen", func(g grid) bool { return rows(g, want...) })
		w.cursor(84, 24)
	})
}

var sgr = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// sent tells whether an SGR written right before name, so for the program's text
// and not for what Palco draws, carries param.
func sent(out, name, param string) bool {
	before := regexp.MustCompile("(?:" + sgr.String() + ")+" + regexp.QuoteMeta(name))
	for _, m := range sgr.FindAllStringSubmatch(strings.Join(before.FindAllString(out, -1), ""), -1) {
		if strings.Contains(";"+m[1]+";", ";"+param+";") {
			return true
		}
	}
	return false
}

// The 16, 256 and truecolor attributes of each cell, and the bytes that carry
// them to the outer terminal.
func TestCores(t *testing.T) {
	type c struct {
		name, on, param string
		ok              func(uv.Style) bool
	}
	rgb := func(c color.Color, r, g, b uint32) bool {
		if c == nil {
			return false
		}
		cr, cg, cb, _ := c.RGBA()
		return cr>>8 == r && cg>>8 == g && cb>>8 == b
	}
	fg := func(want color.Color) func(uv.Style) bool {
		return func(s uv.Style) bool { return s.Fg == want }
	}
	bg := func(want color.Color) func(uv.Style) bool {
		return func(s uv.Style) bool { return s.Bg == want }
	}
	attr := func(a uint8) func(uv.Style) bool { return func(s uv.Style) bool { return s.Attrs&a != 0 } }
	cases := []c{
		{"fg16", "31", "31", fg(ansi.Red)},
		{"fg16 bright", "96", "96", fg(ansi.BrightCyan)},
		{"bg16", "44", "44", bg(ansi.Blue)},
		{"bg16 bright", "103", "103", bg(ansi.BrightYellow)},
		{"fg256", "38;5;208", "38;5;208", fg(ansi.IndexedColor(208))},
		{"bg256", "48;5;27", "48;5;27", bg(ansi.IndexedColor(27))},
		{"fg true", "38;2;200;100;50", "38;2;200;100;50", func(s uv.Style) bool { return rgb(s.Fg, 200, 100, 50) }},
		{"bg true", "48;2;1;2;3", "48;2;1;2;3", func(s uv.Style) bool { return rgb(s.Bg, 1, 2, 3) }},
		{"bold", "1", "1", attr(uv.AttrBold)},
		{"faint", "2", "2", attr(uv.AttrFaint)},
		{"italic", "3", "3", attr(uv.AttrItalic)},
		{"reverse", "7", "7", attr(uv.AttrReverse)},
		{"strike", "9", "9", attr(uv.AttrStrikethrough)},
		{"underline", "4", "4", func(s uv.Style) bool { return s.Underline == uv.UnderlineSingle }},
		{"curly underline", "4:3", "4:3", func(s uv.Style) bool { return s.Underline == uv.UnderlineCurly }},
		{"blink", "5", "5", attr(uv.AttrBlink)},
		{"conceal", "8", "8", attr(uv.AttrConceal)},
		{"double underline", "4:2", "4:2", func(s uv.Style) bool { return s.Underline == uv.UnderlineDouble }},
		{"dotted underline", "4:4", "4:4", func(s uv.Style) bool { return s.Underline == uv.UnderlineDotted }},
		{"dashed underline", "4:5", "4:5", func(s uv.Style) bool { return s.Underline == uv.UnderlineDashed }},
		{"underline color", "4;58;5;9", "58;5;9", func(s uv.Style) bool { return s.UnderlineColor != nil }},
	}
	eachLib(t, "Cores", func(p *proof) {
		var paint strings.Builder
		for _, c := range cases {
			fmt.Fprintf(&paint, "\x1b[%sm%s\x1b[m|\r\n", c.on, c.name)
		}
		w := p.start("-paint", p.write("paint", paint.String()))
		w.see("underline color|")
		for y, c := range cases {
			w.expect(c.name+" on its cells", func(g grid) bool {
				for x := range len(c.name) {
					if !c.ok(g.cell(x, y).Style) {
						return false
					}
				}
				return !c.ok(g.cell(len(c.name), y).Style) // and it ends
			})
			if !sent(w.output(), c.name, c.param) {
				p.bad("biblioteca ou Bubble Tea", "no SGR %q in the bytes for %s", c.param, c.name)
			}
		}
	})
}

// Portuguese typed, shown, erased and painted, composed or not.
func TestAcentos(t *testing.T) {
	eachLib(t, "Acentos", func(p *proof) {
		const typed = "ação, português, pão, à tarde, você"
		const painted = "Às vezes não: ç ã õ é ê í ó ú â ÇÃO 漢字 e\u0301|"
		log := p.path("log")
		w := p.start("-paint", p.write("paint", painted+"\r\n"), "-echo", "text", "-log", log)
		w.expect("the painted accents", func(g grid) bool { return g.row(0) == painted })
		w.typed(typed)
		p.received(log, typed, "Bubble Tea ou Palco", func() bool { return true })
		w.expect("the typed accents", func(g grid) bool { return g.row(1) == typed })
		// Letter by letter: the two of "você" and the accented one before them.
		for _, want := range []string{"você", "voc", "vo"} {
			w.expect("before erasing", func(g grid) bool { return strings.HasSuffix(g.row(1), want) })
			w.typed("\x7f")
		}
		w.expect("erased", func(g grid) bool { return g.row(1) == "ação, português, pão, à tarde, v" })
		for range 10 {
			w.typed("\x7f")
		}
		w.expect("erased past an accent", func(g grid) bool { return g.row(1) == "ação, português, pão," })
		if !strings.Contains(w.output(), "ç") {
			p.bad("Bubble Tea", "no UTF-8 bytes of the accent in the output")
		}
	})
}

// sizeScreen is what fakecli's full screen shows at a size, written apart from
// it on purpose.
func sizeScreen(cols, rowsN int) []string {
	want := []string{fmt.Sprintf("SIZE %03dx%03d ", cols, rowsN) + strings.Repeat("=", cols-13)}
	for y := 2; y < rowsN; y++ {
		row := fmt.Sprintf("|row %03d", y)
		want = append(want, row+strings.Repeat(" ", cols-len(row)-1)+"|")
	}
	return append(want, "END "+strings.Repeat("-", cols-4))
}

// barClean reports that no program text is on the sidebar or on the header.
func (w *window) barClean() bool {
	lines := w.frame().Lines
	side := left(w.cols)
	text := area(lines, 0, 0, side, w.rows).text() + area(lines, side, 0, w.cols-side, areaTop).text()
	return !slices.ContainsFunc([]string{"|", "=", "row"}, func(s string) bool { return strings.Contains(text, s) })
}

// The program is told each new size and redraws, leaving nothing behind.
func TestRedimensionar(t *testing.T) {
	eachLib(t, "Redimensionar", func(p *proof) {
		w := p.start("-tui")
		for _, size := range [][2]int{{120, 30}, {90, 20}, {130, 40}, {60, 12}, {120, 30}} {
			w.resize(size[0], size[1])
			want := sizeScreen(size[0]-left(size[0]), size[1]-chrome)
			w.expect(fmt.Sprintf("the redraw at %v", size), func(g grid) bool { return rows(g, want...) && w.barClean() })
			w.cursor(11, 2)
		}
	})
}
