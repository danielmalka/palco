package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

var trio = []protocol.SessionInfo{two[0], two[1], {ID: "U", Program: "sh", Dir: "/w/zeta", Started: 0}}

// The click on a card that divides the screen narrows the sidebar, so the second
// of a double click falls on a pane: on the one left, or on the new one.
func TestDoubleClickOnCardThatDivides(t *testing.T) {
	for _, c := range []struct {
		name  string
		key   int
		x     int
		after []string // of a click later on the same cell
		focus string
	}{
		{"right", 0, 20, nil, "S"}, {"left", 1, 20, []string{"mouse U", "mouse U"}, "U"},
		// Left of the rail, where the same line may be the icon of another.
		{"rail", 0, 3, nil, "W"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pass := clock(t)
			f := &fake{}
			// Enough of them for the rail to have an icon on the line clicked.
			sessions := slices.Clone(trio)
			for _, id := range []string{"V", "W", "X", "Y", "Z"} {
				sessions = append(sessions, protocol.SessionInfo{ID: id, Program: "sh", Dir: "/", Started: -int64(id[0])})
			}
			m := newModel(Config{Conn: f, Sessions: sessions, Panes: 4})
			m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
			m.Update(colorsTimedOut{})
			m.visit("S")
			pass(time.Minute)
			m.divide()
			m.direct(c.key)
			x, y := -1, -1
			for i, row := range rowsOf(m) {
				side := ansi.Cut(row, 0, sideWidth)
				if at := strings.Index(side, "zeta"); at >= 0 {
					x, y = c.x, i // over the card
					break
				}
			}
			f.take()
			tap(m, x, y)
			if !m.split.has("U") || !m.narrow() || m.sel != "U" {
				t.Fatalf("divided %v, focus %s, at %d,%d", m.split.ids, m.sel, x, y)
			}
			pass(100 * ms)
			tap(m, x, y)
			if got := toPrograms(f.take()); m.sel != "U" || len(got) != 0 {
				t.Errorf("second click: %v, focus %s", got, m.sel)
			}
			pass(doubleClick)
			tap(m, x, y)
			if got := toPrograms(f.take()); m.sel != c.focus || !slices.Equal(got, c.after) {
				t.Errorf("later: %v, focus %s", got, m.sel)
			}
		})
	}
}

// Another card chosen before the command of the window opens takes the pane the
// command would, and the command then takes the focused one.
func TestCardChosenBeforeCommandOpens(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: trio, Panes: 4, Open: &protocol.Msg{Type: protocol.TypeOpen, Argv: []string{"sh"}},
		Layout: `{"v":1,"ids":["S","T"],"share":50,"focus":1}`})
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m.Update(colorsTimedOut{})
	f.take()
	shortcut(m, '3')
	if m.sel != "U" || m.split.ids != [2]string{"S", "U"} {
		t.Fatalf("focus %s of %v", m.sel, m.split.ids)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "N"})
	if m.sel != "N" || m.split.ids != [2]string{"S", "N"} {
		t.Errorf("opened: focus %s of %v", m.sel, m.split.ids)
	}
}

// With no live session in view the window looks at none: the process may still
// have the one of before as shown.
func TestUndivideOverEndedPane(t *testing.T) {
	m, f := pair(t, 160, 40, right)
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "T"})
	if m.watched != "T" {
		t.Fatalf("watched %q with S in view", m.watched)
	}
	shortcut(m, 'u')
	if m.split.on() || m.watched != "" || f.watched[len(f.watched)-1] != "" {
		t.Errorf("watched %q", f.watched)
	}
}

func TestPanesWithinDrawnWidth(t *testing.T) {
	m, _ := pair(t, 1500, 40, right)
	for _, v := range m.views() {
		if end := v.area.x + v.area.w; end > m.left()+maxSide {
			t.Errorf("%s ends at %d", v.id, end)
		}
	}
}
