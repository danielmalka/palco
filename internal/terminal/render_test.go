package terminal

import (
	"image/color"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Past the ceiling the links go first, then the styles; the text stays.
func TestRenderCeiling(t *testing.T) {
	grid := func(cols, rows int, link string) []uv.Line {
		lines := make([]uv.Line, rows)
		for y := range lines {
			for x := range cols {
				c := uv.Cell{Content: "x", Width: 1, Style: uv.Style{
					Fg: color.RGBA{R: uint8(x), A: 255}, Bg: color.RGBA{G: uint8(x), A: 255}}}
				if x%2 == 0 {
					c.Link.URL = link
				}
				lines[y] = append(lines[y], c)
			}
		}
		return lines
	}
	for name, tc := range map[string]struct {
		cols, rows    int
		links, styled bool
	}{
		"small":       {80, 24, true, true},
		"many links":  {150, 100, false, true},
		"many styles": {1000, 200, false, false},
	} {
		got := strings.Join(Render(grid(tc.cols, tc.rows, "https://x.test/"+strings.Repeat("a", 500))), "\n")
		if links := strings.Contains(got, "\x1b]8;"); links != tc.links {
			t.Errorf("%s: links = %v", name, links)
		}
		if styled := strings.Contains(got, "\x1b[38"); styled != tc.styled {
			t.Errorf("%s: styled = %v", name, styled)
		}
		if n := strings.Count(ansi.Strip(got), "x"); n != tc.cols*tc.rows {
			t.Errorf("%s: %d characters", name, n)
		}
	}
}

// A cell's text is bounded, so that a screen filled with one long cluster is
// too; real composed emoji stay whole.
func TestRenderCutsALongCluster(t *testing.T) {
	for _, emoji := range []string{
		"👩🏽‍👩🏽‍👧🏽‍👦🏽", "👩🏽‍❤️‍💋‍👨🏽", "🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f", "👍🏿",
	} {
		if got := Render([]uv.Line{{{Content: emoji, Width: 2}}})[0]; got != emoji {
			t.Errorf("%q became %q", emoji, got)
		}
	}
	long := "e" + strings.Repeat("\u0301", 2000)
	line := make(uv.Line, 100)
	for x := range line {
		line[x] = uv.Cell{Content: long, Width: 1}
	}
	got := Render([]uv.Line{line})[0]
	if len(got) > 100*64 || !utf8.ValidString(got) || strings.Count(got, "e") != 100 {
		t.Errorf("%d bytes, valid %v", len(got), utf8.ValidString(got))
	}
}

// The ceiling is on the bytes in the JSON of the protocol, where a quote or a
// backslash takes two.
func TestRenderCeilingCountsEscapedText(t *testing.T) {
	line := make(uv.Line, 100)
	for x := range line {
		line[x] = uv.Cell{Content: strings.Repeat(`"\`, 32), Width: 1, Link: uv.Link{URL: "https://x.test"}}
	}
	lines := make([]uv.Line, 200) // 1.3 MB of text, 2.6 MB of it in JSON
	for y := range lines {
		lines[y] = slices.Clone(line)
	}
	got := strings.Join(Render(lines), "\n")
	if strings.Contains(got, "\x1b]8;") {
		t.Error("the links stayed past the ceiling")
	}
	if n := strings.Count(got, `"`); n != 200*100*32 {
		t.Errorf("%d quotes", n)
	}
}
