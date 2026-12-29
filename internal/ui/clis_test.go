package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// In 80x24 every CLI, the fields and the buttons are on screen, and Pi and
// Antigravity are chosen by keys or by a click.
func TestNewSessionPiAndAntigravityAt80x24(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	f := &fake{}
	sessions := []protocol.SessionInfo{info("a", "sh", "/w/a", 1), info("b", "sh", "/w/b", 2), info("c", "sh", "/w/c", 3)}
	m := newModel(Config{Conn: f, Dir: dir, Sessions: sessions})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(colorsTimedOut{})
	f.take()
	prefixed(m, 'n')
	all := []string{"✻ Claude Code", "◈ Codex", "▣ OpenCode", "π Pi", "✦ Antigravity", "$ shell", "• outro comando",
		"/w/c", "outra:", "padrão da CLI", " Enter  abrir ", " Esc  cancelar "}
	wants(t, m, all...)
	opens := func(argv ...string) {
		t.Helper()
		press(m, tea.KeyEnter, 0)
		got := f.take()
		if len(got) != 1 || !slices.Equal(got[0].Argv, argv) || got[0].Dir != dir {
			t.Fatalf("sent %+v, want %q", got, argv)
		}
		m.asked = nil
	}
	for range 3 {
		press(m, tea.KeyRight, 0)
	}
	wants(t, m, "(•) π Pi")
	opens("pi")
	pressAt(t, m, "✦ Antigravity")
	wants(t, m, "(•) ✦ Antigravity")
	opens("agy")
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyDown, 0)
	typeText(m, "some-model")
	opens("agy", "--model", "some-model")
	// The tallest form: another command, with a message.
	pressAt(t, m, "outro comando")
	press(m, tea.KeyEnter, 0)
	wants(t, m, append(all[:7:7], "comando:", "outra:", "não se aplica", "✗ digite o comando", " Enter  abrir ")...)
}

// A tall window keeps the list of the prototype, one CLI per line.
func TestNewSessionListWhenTall(t *testing.T) {
	m, _ := window(t, 140, 40)
	prefixed(m, 'n')
	for _, row := range rowsOf(m) {
		if strings.Contains(row, "Claude Code") && strings.Contains(row, "Codex") {
			t.Fatalf("two CLIs in a line: %q", row)
		}
	}
}

func TestPiAndAntigravityOnScreen(t *testing.T) {
	for program, symbol := range map[string]string{"/usr/bin/pi": "π", "agy": "✦"} {
		s := info("a", program, "/w/proj", 1)
		b := info("b", program, "/w/back", 2)
		b.Background = true
		for _, width := range []int{140, 80} {
			m, _ := window(t, width, 30, s, b)
			if !strings.Contains(side(m), symbol) {
				t.Errorf("%s at %d: no symbol in\n%s", program, width, side(m))
			}
			if width == 140 {
				wants(t, m, "modelo: sem dado", "contexto: sem dado", "? sem dado")
			}
			prefixed(m, 'g')
			wants(t, m, symbol+" proj", symbol+" back")
			prefixed(m, 'r')
			wants(t, m, symbol+" back")
		}
	}
	for name, symbol := range map[string]string{"Pi": "π", "Antigravity": "✦"} {
		if got := symbolOfHistory(name); got != symbol {
			t.Errorf("history of %s: %q", name, got)
		}
	}
}

func symbolOfHistory(cli string) string { return provider.Symbol(kindOf(cli)) }
