package main

import (
	"regexp"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// toSession leaves the overview, where a window without a command opens, as the
// owner does with Esc.
func (w *window) toSession() {
	w.t.Helper()
	w.see("SESSÕES")
	w.typed("\x1b")
}

// meterText is the meter beside the name: it reads the machine, so it is blanked
// before two screens are compared.
var meterText = regexp.MustCompile(`(cpu \d+% · )?mem \d+%`)

func still(row string) string {
	return meterText.ReplaceAllStringFunc(row, func(s string) string { return strings.Repeat(" ", ansi.StringWidth(s)) })
}

func sameCells(a, b string) bool {
	a, b = still(a), still(b)
	draw := func(s string) uv.ScreenBuffer {
		buf := uv.NewScreenBuffer(120, 1)
		uv.NewStyledString(s).Draw(buf, buf.Bounds())
		return buf
	}
	x, y := draw(a), draw(b)
	for i := range 120 {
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
