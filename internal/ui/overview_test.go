package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

// overview is a window as `palco` opens it, without a command.
func overview(t *testing.T, w, h int, sessions ...protocol.SessionInfo) (*model, *fake) {
	t.Helper()
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: sessions})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.Update(colorsTimedOut{})
	f.take()
	return m, f
}

func list(m *model, sessions ...protocol.SessionInfo) {
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: sessions})
}

// board is the right side of the window.
func board(m *model) string {
	rows := rowsOf(m)
	for i := range rows {
		rows[i] = ansi.Cut(rows[i], m.left(), m.width)
	}
	return strings.Join(rows, "\n")
}

func has(t *testing.T, m *model, wanted ...string) {
	t.Helper()
	all := board(m)
	for _, want := range wanted {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
}

// chosen is the line of the board with the mark of the selection.
func chosen(m *model) string {
	for _, row := range strings.Split(board(m), "\n") {
		if strings.HasPrefix(row, "❯") {
			return row
		}
	}
	return ""
}

func needing(id, note string) protocol.SessionInfo {
	s := reporting(id, "claude", "blocked", true)
	s.Note, s.Topic = note, "topic of "+id
	s.Started = time.Now().Add(-12 * time.Minute).UnixMilli()
	return s
}

func away(s protocol.SessionInfo) protocol.SessionInfo { s.Background = true; return s }

func TestOverview(t *testing.T) {
	m, f := overview(t, 140, 40, needing("aurora", "Bash: go test ./..."),
		away(needing("farol", "")), reporting("ipe", "codex", "working", true))
	has(t, m, " Geral !2 ", " Sessão ", " Segundo plano ", "PRECISA DE VOCÊ (2)",
		"! ✻ aurora · Bash: go test ./...", "! ✻ farol · precisa de você", "ver ▶",
		"SESSÕES", "topic of aurora", "! precisa de você", "⠿ trabalhando", "◈ ipe", "sem dado",
		"12 min", "2º plano", "ATIVIDADE RECENTE")
	if m.View().Cursor != nil {
		t.Error("the program's cursor is on the overview")
	}
	press(m, 'q', 0)
	m.Update(tea.PasteMsg{Content: "x"})
	m.Update(tea.MouseClickMsg{X: 60, Y: 30, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 60, Y: 30, Button: tea.MouseLeft})
	if got := f.take(); len(got) != 0 {
		t.Errorf("sent from the overview: %+v", got)
	}

	list(m, reporting("ipe", "codex", "done", false))
	has(t, m, " Geral ", "PRECISA DE VOCÊ (0)", "✓ nada esperando")
	if strings.Contains(board(m), "Geral !") {
		t.Error("the count stayed")
	}
}

func TestOverviewActivity(t *testing.T) {
	m, _ := overview(t, 140, 40, reporting("a", "claude", "idle", false))
	at := time.Date(2026, 12, 28, 14, 32, 0, 0, time.Local).UnixMilli()
	var events []protocol.Event
	for i := range 50 {
		events = append(events, protocol.Event{At: at, ID: "a", Project: fmt.Sprintf("p%02d", i), Kind: "claude", What: "terminou"})
	}
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{reporting("a", "claude", "idle", false)}, Activity: events})
	has(t, m, "14:32  ✻ p49: terminou", "p44: terminou")
	if strings.Contains(board(m), "p43:") || strings.Index(board(m), "p49") > strings.Index(board(m), "p48") {
		t.Errorf("not the newest six, newest first:\n%s", board(m))
	}
}

func TestOverviewGoesToTheSession(t *testing.T) {
	pass := clock(t)
	m, f := overview(t, 140, 40, needing("aurora", ""), reporting("ipe", "codex", "working", true))
	pass(time.Second)
	press(m, tea.KeyEnter, 0)
	for range 3 { // held
		pass(100 * ms)
		press(m, tea.KeyEnter, 0)
	}
	if got := f.take(); m.screen != screenSession || m.sel != "aurora" || len(got) != 0 && got[0].Type != protocol.TypeShow || len(got) > 1 {
		t.Fatalf("shown %s, sent %+v", m.sel, got)
	}

	// A click, and the second one of a double click, reach no program.
	prefixed(m, 'g')
	has(t, m, "PRECISA DE VOCÊ (1)")
	pass(time.Second)
	f.take()
	pressAt(t, m, "ver ▶")
	click(m, 130, 4)
	m.Update(tea.MouseReleaseMsg{X: 130, Y: 4, Button: tea.MouseLeft})
	for _, s := range f.take() {
		if s.Type != protocol.TypeShow {
			t.Errorf("sent %+v", s)
		}
	}
	if m.screen != screenSession {
		t.Error("the click did not go to the session")
	}
}

func TestOverviewBringsBackFromTheBackground(t *testing.T) {
	pass := clock(t)
	other := reporting("ipe", "codex", "idle", false)
	m, f := overview(t, 140, 40, away(needing("farol", "")), other)
	pass(time.Second)
	f.take()
	press(m, tea.KeyEnter, 0)
	got := f.take()
	if len(got) != 1 || got[0].Type != protocol.TypeBackground || got[0].ID != "farol" || got[0].Background {
		t.Fatalf("sent %+v", got)
	}
	has(t, m, "PRECISA DE VOCÊ (1)") // the other session is not put in front meanwhile
	list(m, needing("farol", ""), other)
	for range 8 { // still held
		pass(100 * ms)
		press(m, tea.KeyEnter, 0)
	}
	for _, s := range f.take() {
		if s.Type != protocol.TypeShow {
			t.Errorf("sent %+v", s)
		}
	}
	if m.screen != screenSession || m.sel != "farol" {
		t.Errorf("screen %d, shown %s", m.screen, m.sel)
	}
}

func TestOverviewKeys(t *testing.T) {
	m, f := overview(t, 140, 40, reporting("a", "claude", "idle", false), reporting("b", "codex", "idle", false))
	first := chosen(m)
	press(m, tea.KeyDown, 0)
	if chosen(m) == first || chosen(m) == "" {
		t.Fatalf("down: %q", chosen(m))
	}
	press(m, tea.KeyUp, 0)
	if chosen(m) != first {
		t.Fatalf("up: %q", chosen(m))
	}
	press(m, tea.KeyEscape, 0)
	if m.screen != screenSession || len(f.sent) != 0 {
		t.Fatalf("esc: screen %d, sent %+v", m.screen, f.sent)
	}
	pressAt(t, m, " Geral ")
	has(t, m, "SESSÕES")
	prefixed(m, '?')
	wants(t, m, "ctrl+] g", "aba Geral")
}

// With a command the window shows its session; with no session at all, the
// empty screen.
func TestWhatTheWindowOpensOn(t *testing.T) {
	f := &fake{}
	m := newModel(Config{Conn: f, Open: &protocol.Msg{Type: protocol.TypeOpen}, Sessions: []protocol.SessionInfo{needing("a", "")}})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.Update(colorsTimedOut{})
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "n"})
	if m.screen != screenSession || m.sel != "n" {
		t.Errorf("screen %d, shown %s", m.screen, m.sel)
	}
	m, _ = overview(t, 140, 40)
	has(t, m, " Geral ", "Nada aberto por aqui ainda.")
}

func TestOverviewHostileNote(t *testing.T) {
	m, _ := overview(t, 80, 24, needing("a", "rm\x1b[2J\u202e -rf\n"+strings.Repeat("宽", 5000)), needing("b", " \t "))
	has(t, m, "! ✻ a · rm?[2J? -rf?", "…", "! ✻ b · precisa de você", "ver ▶")
	if strings.ContainsAny(board(m), "\x1b\u202e") || len(rowsOf(m)) != 24 {
		t.Errorf("board:\n%q", board(m))
	}
	for _, row := range rowsOf(m) {
		if ansi.StringWidth(row) > 80 {
			t.Errorf("too wide: %q", row)
		}
	}
}

// 100 sessions that change state without pause: the selection stays on the same
// one, which stays in view.
func TestOverviewManyAndFlapping(t *testing.T) {
	var all []protocol.SessionInfo
	for i := range 100 {
		s := reporting(fmt.Sprintf("s%03d", i), "claude", "idle", false)
		s.Started = int64(1000 - i)
		s.Background = i%2 == 1
		all = append(all, s)
	}
	m, _ := overview(t, 80, 24, all...)
	for range 30 {
		press(m, tea.KeyDown, 0)
	}
	name := func() string {
		_, after, _ := strings.Cut(chosen(m), " s")
		return "s" + after[:min(3, len(after))]
	}
	want := name()
	if !strings.HasPrefix(chosen(m), "❯") || want == "s" {
		t.Fatalf("no selection:\n%s", board(m))
	}
	for round := range 20 {
		for i := range all {
			all[i].State = [2]string{"blocked", "working"}[(i+round)%2]
		}
		list(m, all...)
		if got := name(); got != want {
			t.Fatalf("round %d: %s, want %s\n%s", round, got, want, board(m))
		}
	}
	has(t, m, "mais", "ATIVIDADE RECENTE")
	for _, size := range [][2]int{{20, 5}, {1, 1}, {0, 0}, {80, 24}, {300, 80}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.View()
		press(m, tea.KeyDown, 0)
		press(m, tea.KeyUp, 0)
	}
}

// A selected session that leaves does not hand its Enter to another.
func TestOverviewSelectionLost(t *testing.T) {
	pass := clock(t)
	m, f := overview(t, 140, 40, reporting("a", "claude", "idle", false), reporting("b", "codex", "idle", false))
	pass(time.Second)
	list(m, reporting("b", "codex", "idle", false))
	f.take()
	press(m, tea.KeyEnter, 0)
	if m.screen != screenOverview {
		t.Error("the Enter went to another session")
	}
}

// A list that only brings a new model or topic moves nothing on the overview,
// which shows the topic of the card.
func TestOverviewUnderAReport(t *testing.T) {
	pass := clock(t)
	a, b := reporting("a", "claude", "idle", false), reporting("b", "claude", "idle", false)
	m, f := overview(t, 140, 40, a, b)
	press(m, tea.KeyDown, 0)
	want := m.row
	pass(time.Second)
	f.take()
	b.Model, b.Used, b.Window, b.Topic = "Sonnet", 68000, 200000, "told by the statusline"
	list(m, a, b)
	if m.screen != screenOverview || m.row != want || m.holding() || len(f.take()) != 0 {
		t.Errorf("screen %d, row %+v, holding %v", m.screen, m.row, m.holding())
	}
	has(t, m, "told by the statusline")
	if !strings.Contains(side(m), "told by the statusline") {
		t.Errorf("card:\n%s", side(m))
	}
}
