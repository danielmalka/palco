package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const areaLeft = sideWidth + 1

func info(id, program, dir string, started int64) protocol.SessionInfo {
	return protocol.SessionInfo{ID: id, Program: program, Dir: dir, Started: started}
}

var three = []protocol.SessionInfo{
	info("old", "/usr/bin/codex", "/w/api-farol", 10),
	info("new", "claude", "/w/loja-aurora", 30),
	info("mid", "/bin/bash", "/w/estudio-pipa", 20),
}

// window is a screen of the given size showing sessions, past the overview.
func window(t *testing.T, w, h int, sessions ...protocol.SessionInfo) (*model, *fake) {
	t.Helper()
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: sessions})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.Update(colorsTimedOut{})
	m.visit(m.sel)
	f.take()
	return m, f
}

func rowsOf(m *model) []string { return strings.Split(ansi.Strip(m.View().Content), "\n") }

// cellAt is the cell of the screen at x, y.
func cellAt(m *model, x, y int) uv.Cell {
	return cells(strings.Split(m.View().Content, "\n")[y], m.width)[x]
}

func click(m *model, x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }

// tap is a whole click: a program gets it on the release.
func tap(m *model, x, y int) {
	click(m, x, y)
	m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// column is where want starts on a row, in cells.
func column(t *testing.T, row, want string) int {
	t.Helper()
	i := strings.Index(row, want)
	if i < 0 {
		t.Fatalf("no %q in %q", want, row)
	}
	return ansi.StringWidth(row[:i])
}

func TestCards(t *testing.T) {
	m, _ := window(t, 140, 40, three...)
	rows := rowsOf(m)
	if len(rows) != 40 {
		t.Fatalf("%d rows", len(rows))
	}
	side := make([]string, 40)
	for i, r := range rows {
		side[i] = ansi.Truncate(r, sideWidth, "")
		if ansi.Cut(r, sideWidth, sideWidth+1) != "│" && i != 39 {
			t.Errorf("row %d: no divider: %q", i, r)
		}
	}
	// Newest on top, six rows each.
	for i, want := range [][2]string{{"loja-aurora", "✻"}, {"estudio-pipa", "$"}, {"api-farol", "◈"}} {
		y := 2 + 6*i
		if !strings.HasPrefix(side[y], " ╭─ "+want[0]+" ") || column(t, side[y], "╮") != 32 {
			t.Errorf("top of card %d: %q", i, side[y])
		}
		if column(t, side[y+1], want[1]) != 2 || column(t, side[y+1], "×") != 31 {
			t.Errorf("model line of card %d: %q", i, side[y+1])
		}
		if !strings.Contains(side[y+5], "╰") {
			t.Errorf("bottom of card %d: %q", i, side[y+5])
		}
	}
	all := strings.Join(side, "\n")
	for _, want := range []string{"Palco", "modelo: sem dado", "bash", "│sem dado", "contexto: sem dado", "? sem dado"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	// The chosen card has a mark besides its color.
	if !strings.HasPrefix(side[3], "❯") || strings.HasPrefix(side[9], "❯") {
		t.Errorf("mark: %q %q", side[3], side[9])
	}
	right := func(y int) string { return ansi.Cut(rows[y], sideWidth+1, 140) }
	for y, want := range map[int]string{
		0:  "  Geral   Sessão   Segundo plano   Histórico   Configurações",
		1:  strings.Repeat("─", 105),
		2:  fmt.Sprintf("%-96s%s", " ✻ modelo: sem dado  loja-aurora  ? sem dado", "Dividir"),
		3:  strings.Repeat("─", 105),
		39: "",
	} {
		if got := strings.TrimRight(right(y), " "); y != 39 && got != want {
			t.Errorf("row %d: %q, want %q", y, got, want)
		}
	}
	if !strings.Contains(rows[39], "ctrl+] ?  atalhos") {
		t.Errorf("status %q", rows[39])
	}
	for _, c := range []struct {
		x, y   int
		fg, bg any
	}{
		{1, 0, colBlue, colSide}, {36, 0, colText, colSel}, {44, 0, colBase, colBlue}, {10, 2, colDim, colSel}, {10, 8, colDim, colSide}, {34, 10, colDim, colBase},
		{2, 3, colOrange, colSel}, {2, 15, colCyan, colSide}, {5, 39, colDim, colSel},
	} {
		s := cellAt(m, c.x, c.y).Style
		if fmt.Sprint(s.Fg) != fmt.Sprint(c.fg) || fmt.Sprint(s.Bg) != fmt.Sprint(c.bg) {
			t.Errorf("colors at %d,%d: %v on %v, want %v on %v", c.x, c.y, s.Fg, s.Bg, c.fg, c.bg)
		}
	}
}

func TestSwitchingSessions(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	shows := func(id string) {
		t.Helper()
		got := f.take()
		if len(got) != 1 || got[0].Type != protocol.TypeShow || got[0].ID != id || got[0].Cols != 105 || got[0].Rows != 35 {
			t.Errorf("want show of %s, sent %+v", id, got)
		}
	}
	prefixed := func(code rune) {
		press(m, ']', tea.ModCtrl)
		press(m, code, 0)
	}
	click(m, 10, 10) // second card
	shows("mid")
	prefixed('3')
	shows("old")
	prefixed('j')
	shows("new")
	prefixed('k')
	shows("old")
	prefixed('1')
	shows("new")
	prefixed('9')
	if got := f.take(); len(got) != 0 {
		t.Errorf("no ninth session: %+v", got)
	}
	press(m, 'a', 0)
	if got := f.take(); len(got) != 1 || got[0].ID != "new" || got[0].Type != protocol.TypeKey {
		t.Errorf("key sent %+v", got)
	}
	// Frames of another session do not replace the one shown.
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "old", Frame: &terminal.Frame{Lines: []string{"OTHER"}}})
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "new", Frame: &terminal.Frame{Lines: []string{"MINE"}}})
	rows := rowsOf(m)
	if ansi.Cut(rows[4], areaLeft, areaLeft+4) != "MINE" || strings.Contains(m.View().Content, "OTHER") {
		t.Errorf("area %q", rows[4])
	}
}

func TestCloseCards(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	click(m, 31, 9) // the × of the second card, alive: it asks first
	if got := f.take(); len(got) != 0 || m.confirm == nil || m.sel != "new" {
		t.Fatalf("sent %+v, selected %s", got, m.sel)
	}
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeClose || got[0].ID != "mid" {
		t.Fatalf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "mid", Code: 129})
	if strings.Contains(strings.Join(rowsOf(m), "\n"), "estudio-pipa") {
		t.Error("the closed card stayed")
	}
	// Ended on its own, a card stays until closed.
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "old", Code: 2})
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "new"})
	m.from(protocol.Msg{Type: protocol.TypeSessions})
	all := strings.Join(rowsOf(m), "\n")
	for _, want := range []string{"✓ terminou", "✗ erro", "loja-aurora", "api-farol"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	click(m, 31, 9) // the second card is now the ended "old"
	if got := f.take(); len(got) != 0 || m.confirm != nil || strings.Contains(strings.Join(rowsOf(m), "\n"), "api-farol") {
		t.Errorf("the ended card stayed, sent %+v", got)
	}
	press(m, ']', tea.ModCtrl)
	if quits(press(m, 'x', 0)) {
		t.Fatal("left")
	}
	if all := strings.Join(rowsOf(m), "\n"); !strings.Contains(all, "nenhuma sessão") || m.View().Cursor != nil {
		t.Errorf("empty:\n%s", all)
	}
	if got := f.take(); len(got) != 0 {
		t.Errorf("sent %+v", got)
	}
}

func TestSessionsList(t *testing.T) {
	m, f := window(t, 140, 40)
	if !strings.Contains(strings.Join(rowsOf(m), "\n"), "nenhuma sessão") {
		t.Fatal("not empty")
	}
	hidden := info("bg", "sh", "/w/hidden", 99)
	hidden.Background = true
	// The same start time is ordered by id.
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{info("b", "sh", "/w/two", 1), hidden, info("a", "sh", "/w/one", 1)}})
	if got := f.take(); m.sel != "a" || len(got) != 1 || got[0].Type != protocol.TypeShow {
		t.Errorf("selected %q, sent %+v", m.sel, got)
	}
	all := strings.Join(rowsOf(m), "\n")
	if strings.Contains(all, "hidden") || strings.Index(all, "one") > strings.Index(all, "two") {
		t.Errorf("cards:\n%s", all)
	}
}

func TestScrollingCards(t *testing.T) {
	var many []protocol.SessionInfo
	for i := range 9 {
		many = append(many, info(fmt.Sprint(i), "sh", fmt.Sprintf("/w/dir%d", i), int64(100-i)))
	}
	m, f := window(t, 140, 30, many...) // room for three cards
	see := func(above, below int, dirs ...int) {
		t.Helper()
		all := strings.Join(rowsOf(m), "\n")
		for i := range 9 {
			if strings.Contains(all, fmt.Sprintf("╭─ dir%d ", i)) != slices.Contains(dirs, i) {
				t.Errorf("card %d:\n%s", i, all)
			}
		}
		for text, n := range map[string]int{"↑ mais %d acima": above, "↓ mais %d abaixo": below} {
			switch {
			case n > 0 && !strings.Contains(all, fmt.Sprintf(text, n)):
				t.Errorf("no "+text+":\n%s", n, all)
			case n == 0 && strings.Contains(all, text[:4]):
				t.Errorf("unexpected %q:\n%s", text, all)
			}
		}
	}
	wheel := func(b tea.MouseButton) { m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: b}) }
	see(0, 6, 0, 1, 2)
	wheel(tea.MouseWheelDown)
	see(1, 5, 1, 2, 3)
	for range 20 {
		wheel(tea.MouseWheelDown)
	}
	see(6, 0, 6, 7, 8)
	wheel(tea.MouseWheelUp)
	see(5, 1, 5, 6, 7)
	if got := f.take(); len(got) != 0 {
		t.Errorf("the wheel over the bar sent %+v", got)
	}
	press(m, ']', tea.ModCtrl)
	press(m, '2', 0)
	see(1, 5, 1, 2, 3)
	press(m, ']', tea.ModCtrl)
	press(m, '9', 0)
	see(6, 0, 6, 7, 8)
}

// Names from outside never move the border, and no size breaks the screen.
func TestHostileNamesAndSizes(t *testing.T) {
	long := strings.Repeat("宽漢字", 40)
	sessions := []protocol.SessionInfo{
		info("a", "\x1b[31msh\x1b]0;t\x07", "/w/"+long, 3),
		info("b", "/bin/"+long+"/zsh", "/w/👩‍💻⚠️\u202e\tx\n", 2),
		info("c", "claude", "/w/"+strings.Repeat("e\u0301", 200), 1),
	}
	m, _ := window(t, 120, 30, sessions...)
	for y, r := range rowsOf(m)[:29] {
		if ansi.StringWidth(r) > 120 || ansi.Cut(r, sideWidth, sideWidth+1) != "│" {
			t.Errorf("row %d: %d columns: %q", y, ansi.StringWidth(r), r)
		}
		if y > 1 && y < 20 && !strings.ContainsAny(ansi.Cut(r, 32, 33), "╮│╯") {
			t.Errorf("row %d: border moved: %q", y, r)
		}
	}
	if c := m.View().Content; strings.ContainsAny(c, "\x07\t\u202e") || strings.Contains(c, "\x1b[31msh") {
		t.Errorf("control sequences: %q", c)
	}
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "a", Frame: &terminal.Frame{
		Lines: []string{strings.Repeat("x", 400)}, CursorVisible: true, CursorX: 399,
	}})
	for _, w := range []int{1, 2, 7, 33, 34, 35, 36, 37, 80, 300} {
		for _, h := range []int{1, 2, 3, 4, 5, 6, 8, 12, 13, 100} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			rows := rowsOf(m)
			if len(rows) != h {
				t.Fatalf("%dx%d: %d rows", w, h, len(rows))
			}
			for y, r := range rows {
				if ansi.StringWidth(r) > w {
					t.Fatalf("%dx%d row %d: %d columns: %q", w, h, y, ansi.StringWidth(r), r)
				}
			}
			click(m, w-1, h-1)
			m.Update(tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelDown})
		}
	}
}

func TestStatusLine(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	status := func() string { return rowsOf(m)[39] }
	press(m, ']', tea.ModCtrl)
	if !strings.Contains(status(), "ctrl+] …  aperte a tecla do atalho") {
		t.Errorf("armed: %q", status())
	}
	press(m, '?', 0)
	if !strings.Contains(strings.Join(rowsOf(m), "\n"), "Atalhos") {
		t.Error("no shortcuts")
	}
	press(m, tea.KeyEscape, 0)
	press(m, ']', tea.ModCtrl)
	press(m, tea.KeyEscape, 0)
	if !strings.Contains(status(), "ctrl+] ?  atalhos") || len(f.take()) != 0 {
		t.Errorf("after esc: %q", status())
	}
}

// A topic takes two lines at most; the second is cut.
func TestPhraseWrap(t *testing.T) {
	m, _ := window(t, 140, 40, three...)
	m.cards[0].Topic = "publicando a central de ajuda com a busca nova e mais um bocado de texto que sobra"
	side := rowsOf(m)
	for y, want := range map[int]string{
		4: " │publicando a central de ajuda │",
		5: " │com a busca nova e mais um bo…│",
		9: " ╭─ estudio-pipa ",
	} {
		if !strings.HasPrefix(side[y], want) {
			t.Errorf("row %d: %q, want %q", y, side[y], want)
		}
	}
}
