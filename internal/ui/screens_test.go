package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

func screenText(m *model) string { return strings.Join(rowsOf(m), "\n") }

func wants(t *testing.T, m *model, wanted ...string) {
	t.Helper()
	all := screenText(m)
	for _, want := range wanted {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
}

func prefixed(m *model, code rune) tea.Cmd {
	press(m, ']', tea.ModCtrl)
	return press(m, code, 0)
}

// pressAt clicks on the label.
func pressAt(t *testing.T, m *model, label string) {
	t.Helper()
	for y, row := range rowsOf(m) {
		if i := strings.Index(row, label); i >= 0 {
			click(m, ansi.StringWidth(row[:i]), y)
			return
		}
	}
	t.Fatalf("no %q in\n%s", label, screenText(m))
}

func typeText(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// One instant for all of them: the list then goes by id.
var twoHoursAgo = time.Now().Add(-2 * time.Hour).UnixMilli()

func background(id, dir string) protocol.SessionInfo {
	s := info(id, "codex", dir, twoHoursAgo)
	s.Background = true
	return s
}

func TestEmptyScreen(t *testing.T) {
	m, f := window(t, 140, 40, background("b", "/w/portal"))
	wants(t, m, "╭─ nenhuma sessão ", "Nada aberto por aqui ainda.", "ctrl+] n  abre uma sessão nova",
		"ctrl+] r  retoma uma das 1 em 2º plano", " + Nova sessão ", " ⇡ Segundo plano (1) ")
	press(m, 'q', 0)
	press(m, tea.KeyEnter, 0)
	if len(f.sent) != 0 || m.screen != screenSession {
		t.Errorf("keys did something: %+v", f.sent)
	}
	pressAt(t, m, " Nova sessão ")
	wants(t, m, "NOVA SESSÃO")
	press(m, tea.KeyEscape, 0)
	pressAt(t, m, " Resgatar ")
	wants(t, m, "RODANDO EM SEGUNDO PLANO (1)")
}

func TestNewSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, "proj"), 0o700); err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	m := newModel(Config{Conn: f, Dir: home, Env: []string{"SHELL=/bin/zsh"}, Sessions: []protocol.SessionInfo{info("a", "sh", "/w/live", 1)}})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.Update(colorsTimedOut{})
	f.take()
	prefixed(m, 'n')
	wants(t, m, "NOVA SESSÃO", "(•) ✻ Claude Code", "( ) ◈ Codex", "( ) ▣ OpenCode", "( ) $ shell", "( ) • outro comando",
		"(•) ~", "( ) /w/live", "( ) outra:", "padrão da CLI", " Enter  abrir ", " Esc  cancelar ")
	if m.View().Cursor != nil {
		t.Error("the program's cursor is on the form")
	}
	opens := func(argv []string, dir string) {
		t.Helper()
		press(m, tea.KeyEnter, 0)
		got := f.take()
		if len(got) != 1 || got[0].Type != protocol.TypeOpen || !slices.Equal(got[0].Argv, argv) || got[0].Dir != dir || got[0].Cols != 105 || got[0].Rows != 35 {
			t.Fatalf("sent %+v", got)
		}
	}
	// Claude with a typed model and a typed folder.
	press(m, tea.KeyDown, 0)
	typeText(m, "~/nope")
	press(m, tea.KeyDown, 0)
	typeText(m, "opus")
	press(m, tea.KeyEnter, 0)
	if len(f.sent) != 0 {
		t.Fatalf("opened in a missing folder: %+v", f.sent)
	}
	wants(t, m, "✗ a pasta não existe: "+filepath.Join(home, "nope"), "outra: ~/nope")
	press(m, tea.KeyUp, 0)
	for range 4 {
		press(m, tea.KeyBackspace, 0)
	}
	m.Update(tea.PasteMsg{Content: "proj\n"})
	opens([]string{"claude", "--model", "opus"}, filepath.Join(home, "proj"))
	press(m, tea.KeyEnter, 0) // one is on its way
	m.from(protocol.Msg{Type: protocol.TypeError, Text: "exec: \"claude\":\x1b[2J not found"})
	wants(t, m, "✗ não abriu: exec: \"claude\":?[2J not found", "NOVA SESSÃO")
	if len(f.sent) != 0 {
		t.Fatalf("sent %+v", f.sent)
	}
	// Another command: nothing typed, then one with controls and more than fits.
	press(m, tea.KeyUp, 0)
	press(m, tea.KeyRight, 0)
	for range 4 {
		press(m, tea.KeyRight, 0)
	}
	press(m, tea.KeyLeft, 0)
	press(m, tea.KeyLeft, 0)
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyRight, 0)
	for m.form.kind != len(kinds)-1 {
		press(m, tea.KeyRight, 0)
	}
	press(m, tea.KeyEnter, 0)
	wants(t, m, "✗ digite o comando", "não se aplica")
	press(m, tea.KeyDown, 0)
	m.Update(tea.PasteMsg{Content: "top\x1b]0;x\x07 " + strings.Repeat("宽", 100) + " fim"})
	wants(t, m, "宽 fim▏")
	for y, r := range rowsOf(m) {
		if ansi.StringWidth(r) > 140 {
			t.Errorf("row %d: %q", y, r)
		}
	}
	if strings.ContainsAny(screenText(m), "\x1b\x07") {
		t.Error("controls on screen")
	}
	// The shell of the owner, in the folder of a live session.
	for m.form.kind != 5 {
		press(m, tea.KeyUp, 0)
		for m.form.field != fieldCLI {
			press(m, tea.KeyUp, 0)
		}
		press(m, tea.KeyLeft, 0)
	}
	pressAt(t, m, "/w/live")
	m.form.dirs[1] = home // a folder that exists
	opens([]string{"/bin/zsh"}, home)
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "n"})
	if got := f.take(); m.screen != screenSession || m.sel != "n" || len(got) != 1 || got[0].Type != protocol.TypeShow {
		t.Errorf("screen %d, selected %s, sent %+v", m.screen, m.sel, got)
	}
	// Esc leaves without opening.
	prefixed(m, 'n')
	press(m, tea.KeyEscape, 0)
	if m.screen != screenSession || len(f.sent) != 0 {
		t.Errorf("sent %+v", f.sent)
	}
}

// With a dialog open nothing reaches the program.
func TestConfirmClose(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: "new", Frame: &terminal.Frame{Lines: slices.Repeat([]string{strings.Repeat("x", 105)}, 35), CursorVisible: true}})
	prefixed(m, 'x')
	wants(t, m, "╭─ Fechar sessão? ", "✻ loja-aurora ainda está rodando.", "Você pode tirar da tela sem parar o trabalho.",
		"❯ Deixar em 2º plano ", " Encerrar ", " Cancelar ", "xxxxx")
	if m.View().Cursor != nil {
		t.Error("cursor over the dialog")
	}
	press(m, 'a', 0)
	press(m, ']', tea.ModCtrl)
	press(m, ']', tea.ModCtrl)
	prefixed(m, 'j')
	m.Update(tea.PasteMsg{Content: "rm -rf"})
	m.Update(tea.MouseClickMsg{X: 60, Y: 30, Button: tea.MouseLeft})
	m.Update(tea.MouseWheelMsg{X: 60, Y: 30, Button: tea.MouseWheelUp})
	click(m, 10, 10) // the cards behind do not answer
	if len(f.sent) != 0 || m.sel != "new" {
		t.Fatalf("leaked: %+v", f.sent)
	}
	press(m, tea.KeyEscape, 0)
	if m.confirm != nil || len(f.sent) != 0 {
		t.Fatalf("esc sent %+v", f.sent)
	}
	prefixed(m, 'x')
	pressAt(t, m, " Cancelar ")
	prefixed(m, 'x')
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeBackground || got[0].ID != "new" || !got[0].Background {
		t.Fatalf("sent %+v", got)
	}
	hidden := three[1]
	hidden.Background = true
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], three[2], hidden}})
	if m.sel != "mid" {
		t.Errorf("shown %s", m.sel)
	}
	wants(t, m, "Segundo plano (1)")
	f.take()
	// The session ends under the dialog: nothing left to ask.
	prefixed(m, 'x')
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "mid"})
	wants(t, m, "Sessão encerrada", "já terminou.", " OK ")
	press(m, 'a', 0)
	if m.confirm != nil || len(f.sent) != 0 {
		t.Errorf("still asking, sent %+v", f.sent)
	}
	prefixed(m, 'x') // ended: leaves at once
	if m.confirm != nil || m.sel != "old" {
		t.Errorf("selected %s", m.sel)
	}
	if !quits(prefixed(m, 'q')) {
		t.Error("cannot leave")
	}
}

func TestBackground(t *testing.T) {
	m, f := window(t, 140, 40, three[0], background("b1", "/w/portal"), background("b2", "/w/galeria"))
	f.take()
	prefixed(m, 'r')
	peeked := func(id string) {
		t.Helper()
		if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypePeek || got[0].ID != id {
			t.Fatalf("want a peek of %s, sent %+v", id, got)
		}
	}
	peeked("b1")
	m.from(protocol.Msg{Type: protocol.TypePeek, ID: "b1", Text: "Li 14 arquivos\nEscrevendo\x1b[2J…"})
	wants(t, m, "RODANDO EM SEGUNDO PLANO (2)", "Continuam vivas sem aba.", "❯ ◈ portal · modelo: sem dado", "há 2 h", "? sem dado",
		"╭─ prévia: portal ", "Li 14 arquivos", "Escrevendo?[2J…", "❯ Enter  retomar ", " Encerrar ")
	press(m, tea.KeyDown, 0)
	peeked("b2")
	m.from(protocol.Msg{Type: protocol.TypePeek, ID: "b1", Text: "late"})
	if strings.Contains(screenText(m), "late") {
		t.Error("the preview of another")
	}
	press(m, 'a', 0)
	m.Update(tea.PasteMsg{Content: "x"})
	if len(f.sent) != 0 {
		t.Fatalf("leaked: %+v", f.sent)
	}
	// Ending asks first.
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	wants(t, m, "╭─ Encerrar sessão? ", "A CLI será parada. O trabalho em curso se perde.", "❯ Cancelar ")
	if strings.Contains(screenText(m), "Deixar em 2º plano") || len(f.sent) != 0 {
		t.Fatalf("sent %+v", f.sent)
	}
	press(m, tea.KeyLeft, 0)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeClose || got[0].ID != "b2" {
		t.Fatalf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "b2"})
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], background("b1", "/w/portal")}})
	peeked("b1")
	press(m, tea.KeyEnter, 0) // the focus went back to the list
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeBackground || got[0].ID != "b1" || got[0].Background {
		t.Fatalf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeSessions, Sessions: []protocol.SessionInfo{three[0], info("b1", "codex", "/w/portal", 5)}})
	if got := f.take(); m.screen != screenSession || m.sel != "b1" || len(got) != 1 || got[0].Type != protocol.TypeShow {
		t.Errorf("selected %s, sent %+v", m.sel, got)
	}
	pressAt(t, m, " Segundo plano ")
	wants(t, m, "✓ nenhuma")
	press(m, tea.KeyEscape, 0)
	if m.screen != screenSession {
		t.Error("esc did not go back")
	}
}

func TestHelp(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	prefixed(m, '?')
	wants(t, m, "╭─ Atalhos ")
	for _, s := range newModel(Config{}).shortcuts() {
		wants(t, m, s[0], s[1])
	}
	press(m, 'a', 0)
	press(m, tea.KeyEnter, 0)
	if len(f.sent) != 0 {
		t.Errorf("leaked: %+v", f.sent)
	}
	press(m, tea.KeyEscape, 0)
	if strings.Contains(screenText(m), "Atalhos ─") || len(f.sent) != 0 {
		t.Error("still open")
	}
}

func TestEndedTakesNoKeyWithoutPrefix(t *testing.T) {
	m, f := window(t, 140, 40, three...)
	m.from(protocol.Msg{Type: protocol.TypeExited, ID: "new"})
	before := screenText(m)
	for _, k := range []rune{'q', 'x', 'n', '1', tea.KeyEnter, tea.KeyEscape} {
		if cmd := press(m, k, 0); cmd != nil {
			t.Errorf("%q did something", k)
		}
	}
	if len(f.sent) != 0 || screenText(m) != before {
		t.Errorf("sent %+v", f.sent)
	}
}

func TestRail(t *testing.T) {
	ids := []protocol.SessionInfo{three[0], three[1], three[2], background("b", "/w/portal")}
	m, f := window(t, 80, 24, ids...)
	f.take()
	fits := func() {
		t.Helper()
		rows := rowsOf(m)
		if len(rows) != 24 {
			t.Fatalf("%d rows", len(rows))
		}
		for y, r := range rows {
			if ansi.StringWidth(r) > 80 {
				t.Errorf("row %d: %d columns: %q", y, ansi.StringWidth(r), r)
			}
			if y < 23 && ansi.Cut(r, railWidth, railWidth+1) != "│" && !strings.Contains(r, "╭") && !strings.Contains(r, "│") {
				t.Errorf("row %d: no divider: %q", y, r)
			}
		}
	}
	fits()
	rows := rowsOf(m)
	for y, want := range map[int]string{0: "Palco │", 2: "❯✻ ?  │", 3: " --   │", 5: " $ ?  │", 8: " ◈ ?  │", 20: "  +   │"} {
		if !strings.HasPrefix(rows[y], want) {
			t.Errorf("row %d: %q, want %q", y, rows[y], want)
		}
	}
	wants(t, m, "Sessão ", " Fundo ")
	click(m, 2, 5)
	if got := f.take(); m.sel != "mid" || len(got) != 1 || got[0].Cols != 73 || got[0].Rows != 19 {
		t.Errorf("selected %s, sent %+v", m.sel, got)
	}
	for _, open := range []rune{'n', 'r', '?', 'x'} {
		prefixed(m, open)
		fits()
		press(m, tea.KeyEscape, 0)
	}
	prefixed(m, 'n')
	wants(t, m, " Enter  abrir ", "Modelo")
}

// No screen or dialog breaks at any size.
func TestScreensAtAnySize(t *testing.T) {
	open := map[string]func(*model){
		"empty": func(m *model) { m.cards = nil },
		"new":   func(m *model) { m.openNew() },
		"back":  func(m *model) { m.openBack() },
		"help":  func(m *model) { m.help = true },
		"close": func(m *model) { m.closeCard(m.sel) },
		"end":   func(m *model) { m.openBack(); m.endBack() },
	}
	for name, show := range open {
		m, _ := window(t, 140, 40, three[0], background("b", "/w/"+strings.Repeat("长", 80)))
		show(m)
		m.peek = strings.Repeat(strings.Repeat("宽", 300)+"\n", 6)
		for _, w := range []int{1, 2, 3, 5, 6, 7, 8, 20, 33, 59, 80, 111, 112, 113, 300} {
			for _, h := range []int{1, 2, 3, 5, 8, 9, 10, 13, 18, 24, 100} {
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})
				rows := rowsOf(m)
				for y, r := range rows {
					if len(rows) != h || ansi.StringWidth(r) > w {
						t.Fatalf("%s %dx%d row %d: %d columns: %q", name, w, h, y, ansi.StringWidth(r), r)
					}
				}
				click(m, w-1, h/2)
				show(m)
			}
		}
	}
}

// The README lists what the window lists.
func TestReadme(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range newModel(Config{}).shortcuts() {
		if want := "| `" + s[0] + "` |"; !strings.Contains(string(readme), want) {
			t.Errorf("no %q", want)
		}
	}
	for _, want := range []string{"make build", "WSL", "--encerrar-tudo", "Ainda não há pacote"} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("no %q", want)
		}
	}
}
