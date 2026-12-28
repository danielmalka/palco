package ui

import (
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

func TestModelAndContext(t *testing.T) {
	m, _ := window(t, 140, 40, reporting("a", "claude", "idle", false))
	wants(t, m, "modelo: sem dado", "contexto: sem dado")
	for _, c := range []struct {
		used, window int
		percent      int
		bar, figures string
		amber        bool
	}{
		{0, 200000, 0, "ctx ░░░░░░░░", "0% 0k/200k", false},
		{100, 200000, 0, "ctx ░░░░░░░░", "0% 0k/200k", false},
		{2000, 200000, 1, "ctx █░░░░░░░", "1% 2k/200k", false},
		{68000, 200000, 34, "ctx ███░░░░░", "34% 68k/200k", false},
		{142000, 200000, 71, "ctx ██████░░", "71% 142k/200k", true},
		{1000000, 1000000, 100, "ctx ████████", "100% 1000k/1000k", true},
		// A window of compaction smaller than the model's: no total to
		// mislead.
		{55536, 1000000, 8, "ctx █░░░░░░░", "8% 56k", false},
		{497000, 1000000, 71, "ctx ██████░░", "71% 497k", true},
	} {
		s := reporting("a", "claude", "idle", false)
		s.Model, s.Used, s.Window, s.Percent = "Sonnet 5.6", c.used, c.window, c.percent
		m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{s}})
		percent, _, _ := strings.Cut(c.figures, " ")
		card, header := c.bar+" "+c.figures, c.bar+" "+percent
		if got := side(m); !strings.Contains(got, card) || strings.Contains(got, c.figures+"/") || !strings.Contains(got, "Sonnet 5.6") || strings.Contains(got, "contexto: "+noData) {
			t.Errorf("%d/%d: no %q in\n%s", c.used, c.window, card, got)
		}
		if got := rowsOf(m)[2]; !strings.Contains(got, "Sonnet 5.6") || !strings.Contains(got, header) {
			t.Errorf("header %q, want %q", got, header)
		}
		col := colGreen
		if c.amber {
			col = colAmber
		}
		found := false
		for y, row := range rowsOf(m) {
			if strings.Contains(row, c.figures) {
				found = cellAt(m, 3, y).Style.Fg == col
			}
		}
		if !found {
			t.Errorf("%d/%d: color of the bar", c.used, c.window)
		}
	}
	// Values that cannot be are not drawn.
	s := reporting("a", "claude", "idle", false)
	s.Used, s.Window, s.Percent = 1, 2, 101
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{s}})
	wants(t, m, "contexto: sem dado")

	for _, c := range []struct {
		percent, window int
		want            string
	}{{0, 0, "--"}, {34, 200000, "34%"}, {100, 200000, "100%"}} {
		s := reporting("a", "claude", "idle", false)
		s.Percent, s.Window = c.percent, c.window
		n, _ := window(t, 80, 24, s)
		if got := rowsOf(n)[3]; !strings.HasPrefix(got, " "+c.want) {
			t.Errorf("rail %q, want %q", got, c.want)
		}
	}
}
