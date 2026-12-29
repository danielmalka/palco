package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

func eight() (s []protocol.SessionInfo) {
	for i := range 8 {
		s = append(s, info(fmt.Sprint(i), "sh", fmt.Sprintf("/w/dir%d", i), int64(100-i)))
	}
	return s
}

// The number of the shown session brings back the card the wheel took away.
func TestChosenCardComesBack(t *testing.T) {
	m, _ := window(t, 140, 14, eight()...) // room for one card
	wheelAway := func() {
		for range 8 {
			m.Update(tea.MouseWheelMsg{X: 5, Y: 3, Button: tea.MouseWheelDown})
		}
		if strings.Contains(screenText(m), "╭─ dir0 ") {
			t.Fatal("the wheel did not take the card away")
		}
	}
	wheelAway()
	prefixed(m, '1')
	wants(t, m, "╭─ dir0 ")
}

// A close that never left must not take the card of a program that ends later.
func TestCloseWhileDownKeepsTheCard(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	prefixed(m, 'x')
	m.Update(incoming{conn: m.conn, err: fmt.Errorf("gone")})
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	m.Update(reconnected{conn: f, reply: protocol.Msg{Sessions: three}})
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "new", Code: 3})
	wants(t, m, "loja-aurora", "✗ erro")
}

// A low window shows a card cut at the bottom, with nothing on top of anything.
func TestLowWindowCutsTheCard(t *testing.T) {
	m, f := window(t, 140, 10, eight()...)
	rows := rowsOf(m)
	side := func(y int) string { return strings.TrimRight(string([]rune(rows[y])[:sideWidth]), " ") }
	for y, want := range map[int]string{2: " ╭─ dir0 ", 3: "❯│$ sh", 4: "  ↓ mais 7 abaixo", 5: "", 6: "  + Nova sessão", 7: "  ⇡ Segundo plano (0)", 8: ""} {
		if got := side(y); !strings.HasPrefix(got, want) || want == "" && got != "" {
			t.Errorf("row %d: %q, want %q", y, got, want)
		}
	}
	click(m, 5, 5)
	if m.confirm != nil || len(f.take()) != 0 || m.sel != "0" {
		t.Error("the cut part answers")
	}
	// With room for one, only whole cards.
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 19})
	if all := screenText(m); strings.Count(all, "╭─") != 1 || strings.Count(all, "╰─") != 1 {
		t.Errorf("cards:\n%s", all)
	}
}

// Started is in milliseconds.
func TestAgeInMilliseconds(t *testing.T) {
	if got := age(time.Now().Add(-3 * time.Hour).UnixMilli()); got != "há 3 h" {
		t.Errorf("age %q", got)
	}
}
