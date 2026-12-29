package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/protocol"
)

// atNoon makes now() a fixed moment that each call of the returned function moves.
func atNoon(t *testing.T) (pass func()) {
	t.Helper()
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, time.Local)
	now = func() time.Time { return at }
	t.Cleanup(func() { now = stepping })
	return func() { at = at.Add(2 * time.Second) }
}

func past(days, hour int, cli, project, title, result string) protocol.HistoryEntry {
	at := time.Date(2026, 12, 28-days, hour, 20, 0, 0, time.Local)
	return protocol.HistoryEntry{ID: project + title, CLI: cli, Project: project, Title: title, Started: at.UnixMilli(), Result: result}
}

var threeDays = []protocol.HistoryEntry{
	past(0, 14, "OpenCode", "estudio-pipa", "sem título", "ok"),
	past(0, 9, "Claude Code", "loja-aurora", "tela de login\x1b[31m", ""),
	past(1, 18, "Codex", "api-farol", "sem título", "falhou"),
	past(3, 15, "htop", "portal-lume", "sem título", "encerrada"),
	past(3, 9, "shell", "api-farol", "sem título", "interrompida"),
}

func queries(msgs []protocol.Msg) (q []string) {
	for _, m := range msgs {
		if m.Type != protocol.TypeHistory {
			return []string{"sent " + m.Type}
		}
		q = append(q, m.Text)
	}
	return q
}

// Criteria 12 to 16.
func TestHistoryScreen(t *testing.T) {
	pass := atNoon(t)
	m, f := window(t, 140, 40, three...)
	prefixed(m, 'h')
	if got := queries(f.take()); m.screen != screenHistory || len(got) != 1 || got[0] != "" {
		t.Fatalf("screen %d asked %q", m.screen, got)
	}
	wants(t, m, "lendo…", "Em ~/.palco se guarda título, projeto, CLI, datas, resultado, pasta,", "nome digitado e identificador da conversa; nada do que foi conversado.")
	m.from(protocol.Msg{Type: protocol.TypeHistory, History: threeDays})
	wants(t, m, "HOJE", "ONTEM", "SEXTA, 25/12", "14:20", "▣ estudio-pipa", "tela de login", "✓ feito", "⠿ rodando",
		"✗ falhou", "■ encerrada", "! interrompida", "htop · sem título", "aperte / ou clique aqui para buscar")

	// The search key, without the prefix; its repeat is not typed.
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	pass()
	for _, r := range "api" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(tea.PasteMsg{Content: "-farol\n"})
	if got := queries(f.take()); strings.Join(got, ",") != "a,ap,api,api-farol" {
		t.Fatalf("asked %q", got)
	}
	// A reply to what was typed before is not shown.
	m.from(protocol.Msg{Type: protocol.TypeHistory, Text: "a", History: nil})
	wants(t, m, "estudio-pipa", "api-farol▏")
	m.from(protocol.Msg{Type: protocol.TypeHistory, Text: "api-farol"})
	wants(t, m, "Nada encontrado para essa busca.")

	// Esc clears, then leaves; a held Esc does not do both.
	press(m, tea.KeyEscape, 0)
	press(m, tea.KeyEscape, 0)
	if m.screen != screenHistory || m.hist.query != "" || m.hist.searching {
		t.Fatalf("screen %d %+v", m.screen, m.hist)
	}
	m.from(protocol.Msg{Type: protocol.TypeHistory})
	wants(t, m, "Nenhuma sessão no histórico ainda.")
	pass()
	press(m, tea.KeyEscape, 0)
	if got := queries(f.take()); m.screen != screenSession || strings.Join(got, ",") != "" || len(got) != 1 {
		t.Fatalf("screen %d asked %q", m.screen, got)
	}
}

// Criteria 12, 15 and 16.
func TestHistoryScrollsAndNothingReachesTheCLI(t *testing.T) {
	atNoon(t)
	m, f := window(t, 80, 24, three...)
	pressAt(t, m, " Histórico ")
	var many []protocol.HistoryEntry
	for i := range 60 {
		many = append(many, past(i/20, 12, "shell", "p", "t"+strings.Repeat("x", i%3), "ok"))
	}
	f.take()
	m.from(protocol.Msg{Type: protocol.TypeHistory, History: many})
	wants(t, m, "↓ mais abaixo")
	for range 200 {
		press(m, tea.KeyDown, 0)
	}
	bottom := m.hist.scroll
	wants(t, m, "↑ mais acima")
	m.Update(tea.MouseWheelMsg{X: 40, Y: 8, Button: tea.MouseWheelUp})
	if bottom == 0 || m.hist.scroll != bottom-1 {
		t.Errorf("scroll %d of %d", m.hist.scroll, bottom)
	}
	click(m, 40, 8)
	m.Update(tea.PasteMsg{Content: "rm -rf"})
	m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	press(m, tea.KeyEnter, 0)
	if len(f.sent) != 0 {
		t.Fatalf("leaked %+v", f.sent)
	}

	// A process of the version before.
	prefixed(m, 'h')
	m.from(protocol.Msg{Type: protocol.TypeError, Text: "unknown message type"})
	wants(t, m, "reinicie o Palco")
}

func settingsWindow(t *testing.T, w, h int, file string) (*model, *fake, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if file != "" {
		if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := &fake{}
	m := newModel(Config{Conn: f, Sessions: three, Settings: path})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.Update(colorsTimedOut{})
	m.visit(m.sel)
	f.take()
	return m, f, path
}

func typed(m *model, r rune, mod tea.KeyMod, text string) {
	m.Update(tea.KeyPressMsg{Code: r, Mod: mod, Text: text})
}

// Criteria 6 to 11 and 15.
func TestSettingsScreen(t *testing.T) {
	pass := atNoon(t)
	m, f, path := settingsWindow(t, 140, 40, "")
	prefixed(m, 'c')
	wants(t, m, "CONFIGURAÇÕES", "ctrl+]", "buscar no histórico (sem prefixo)", "✓ nenhum conflito conhecido", "~/.palco/config.toml")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the file was created by looking")
	}
	enter := func() {
		pass()
		press(m, tea.KeyEnter, 0)
		press(m, tea.KeyEnter, 0) // held: not the key recorded
		pass()
	}
	// The prefix: only ctrl and a key.
	enter()
	wants(t, m, "aperte a tecla…")
	typed(m, 'a', 0, "a")
	wants(t, m, "✗ o prefixo é ctrl + letra")
	enter()
	typed(m, 'b', tea.ModCtrl, "")
	wants(t, m, "▲ conflito: ctrl+b já é usado por: tmux", "ctrl+b ?  atalhos")
	// The new prefix works, the old one does not.
	press(m, ']', tea.ModCtrl)
	if m.prefix {
		t.Fatal("old prefix")
	}
	press(m, 'b', tea.ModCtrl)
	if !m.prefix {
		t.Fatal("new prefix")
	}
	press(m, tea.KeyEscape, 0)

	// A shortcut: "geral" takes the key of "nova".
	press(m, tea.KeyDown, 0)
	enter()
	typed(m, 'n', 0, "n")
	wants(t, m, `"n" repetida: aba Geral e nova sessão`)
	enter()
	typed(m, 'o', 0, "o")
	if got, err := os.ReadFile(path); err != nil || string(got) != "prefixo = \"ctrl+b\"\n\n[atalhos]\ngeral = \"o\"\n" {
		t.Fatalf("%q %v", got, err)
	}
	press(m, 'b', tea.ModCtrl)
	typed(m, '?', tea.ModShift, "?")
	wants(t, m, "ctrl+b o", "ctrl+b ctrl+b")
	press(m, tea.KeyEscape, 0)

	// Leaving cannot take the key of the settings.
	pass()
	m.opts.row = 10 // "sair"
	enter()
	typed(m, 'c', 0, "c")
	wants(t, m, "✗ sair e configurações não podem ter a mesma tecla")

	// The switches.
	m.opts.row = 1 + len(config.Actions) // "dados extras"
	enter()
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "dados_extras = false") || m.set.Extras {
		t.Errorf("%q", got)
	}
	if len(f.sent) != 0 {
		t.Fatalf("leaked %+v", f.sent)
	}
	pass()
	press(m, tea.KeyEscape, 0)
	if m.screen != screenSession {
		t.Error("esc did not go back")
	}
}

// Criteria 9 and 15: a small window, a bad file, only the keyboard.
func TestSettingsSmallAndBadFile(t *testing.T) {
	m, f, path := settingsWindow(t, 80, 24, "prefixo = \n")
	wants(t, m, "config.toml inválido na linha 1")
	prefixed(m, 'c')
	wants(t, m, "▲ config.toml inválido na linha 1", "↓ mais abaixo")
	for range optionRows - 1 {
		press(m, tea.KeyDown, 0)
	}
	wants(t, m, "❯ avisar também quando terminar", "↑ mais acima")
	press(m, tea.KeyEnter, 0)
	wants(t, m, "✗ config.toml inválido na linha 1")
	if got, _ := os.ReadFile(path); string(got) != "prefixo = \n" || len(f.sent) != 0 {
		t.Errorf("%q %+v", got, f.sent)
	}
	prefixed(m, 'q')

}

// The key of a shortcut, held, never reaches the CLI it brought to the front.
func TestHeldShortcutDoesNotReachTheCLI(t *testing.T) {
	pass := atNoon(t)
	for _, c := range []struct {
		from, code rune
		mod        tea.KeyMod
		text       string
	}{
		{0, '1', 0, "1"}, {0, '2', 0, "2"}, {0, 'j', 0, "j"}, {0, 'k', 0, "k"}, {'g', '1', 0, "1"},
		{'h', 'j', 0, "j"}, {'c', '2', 0, "2"}, {0, 'z', 0, "z"}, {0, tea.KeyEscape, 0, ""}, {'?', '?', tea.ModShift, "?"},
	} {
		m, f := window(t, 140, 40, three...)
		m.visit(m.sel)
		if c.from != 0 {
			prefixed(m, c.from)
		}
		pass()
		press(m, ']', tea.ModCtrl)
		typed(m, c.code, c.mod, c.text)
		if !m.onCLI() {
			t.Fatalf("%q from %q: not on the CLI", c.code, c.from)
		}
		f.take()
		typed(m, c.code, c.mod, c.text)
		typed(m, c.code, c.mod, c.text)
		for _, msg := range f.take() {
			if msg.Type == protocol.TypeKey {
				t.Errorf("%q from %q: the repeat reached the CLI", c.code, c.from)
			}
		}
		typed(m, 'y', 0, "y")
		if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeKey {
			t.Errorf("%q from %q: another key sent %+v", c.code, c.from, got)
		}
	}
}

// A click or another row ends the recording, which keeps its action.
func TestClickEndsTheRecording(t *testing.T) {
	pass := atNoon(t)
	for _, then := range []string{"dados extras", "tarefas das CLIs", "Sessão  "} {
		m, _, path := settingsWindow(t, 140, 40, "")
		prefixed(m, 'c')
		pass()
		pressAt(t, m, "nova sessão ")
		pressAt(t, m, then)
		if then == "Sessão  " {
			pressAt(t, m, " Configurações ")
		}
		pass()
		typed(m, 'z', 0, "z")
		if m.set.Keys["nova"] != "n" {
			t.Errorf("%s: recorded %q", then, m.set.Keys["nova"])
		}
		if got, _ := os.ReadFile(path); strings.Contains(string(got), "z") {
			t.Errorf("%s: wrote %q", then, got)
		}
	}
}

// Warnings come in a fixed order, and those that do not fit can be reached.
func TestManyWarnings(t *testing.T) {
	m, _, _ := settingsWindow(t, 80, 24, "tarefas = 1\ndados_extras = 1\nprefixo = 1\n[atalhos]\nnova = 1\ngeral = 1\nbusca = 1\nsair = 1\n")
	prefixed(m, 'c')
	wants(t, m, "dados_extras ignorado", "tarefas ignorado", "prefixo ignorado", "e mais 4")
	for range 40 {
		if strings.Contains(screenText(m), "atalhos.sair ignorado") {
			return
		}
		press(m, tea.KeyDown, 0)
	}
	t.Error("the last warning is never shown")
}

func TestHistoryCutShort(t *testing.T) {
	atNoon(t)
	m, _ := window(t, 80, 24, three...)
	prefixed(m, 'h')
	m.from(protocol.Msg{Type: protocol.TypeHistory, History: threeDays, Code: 2})
	wants(t, m, "Só as 500 sessões mais recentes.", "estudio-pipa")
}

// With a command, what is wrong with the settings is told until a key, or for a
// few seconds.
func TestSettingsWarningWithACommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("tarefas = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []bool{true, false} {
		m := newModel(Config{Conn: &fake{}, Open: &protocol.Msg{Type: protocol.TypeOpen, Argv: []string{"sh"}}, Settings: path})
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
		m.Update(colorsTimedOut{})
		m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "S"})
		wants(t, m, "tarefas ignorado")
		if key {
			press(m, 'a', 0)
		} else {
			m.Update(hushed{})
		}
		if strings.Contains(screenText(m), "tarefas ignorado") {
			t.Errorf("still there, key %v", key)
		}
	}
}

// A letter typed right after the shortcut of the same letter is not lost: it
// waits a moment to see whether the key is held.
func TestLetterAfterItsShortcut(t *testing.T) {
	atNoon(t)
	sent := func(msgs []protocol.Msg) (s string) {
		for _, m := range msgs {
			if m.Type == protocol.TypeKey {
				s += string(m.Key.Code)
			}
		}
		return s
	}
	start := func() (*model, *fake) {
		m, f := window(t, 140, 40, three...)
		m.visit(m.sel)
		press(m, ']', tea.ModCtrl)
		typed(m, 'j', 0, "j")
		f.take()
		return m, f
	}
	// "json", typed.
	m, f := start()
	for _, r := range "json" {
		typed(m, r, 0, string(r))
	}
	if got := sent(f.take()); got != "json" {
		t.Errorf("typed %q", got)
	}
	// Alone, it comes when the wait ends, once.
	m, f = start()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	if got := sent(f.take()); got != "" || cmd == nil {
		t.Fatalf("not held: %q", got)
	}
	due := cmd()
	m.Update(due)
	m.Update(due)
	if got := sent(f.take()); got != "j" {
		t.Errorf("after the wait %q", got)
	}
	// Held: none, also when the wait ends.
	m, f = start()
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	for range 3 {
		typed(m, 'j', 0, "j")
	}
	m.Update(cmd())
	if got := sent(f.take()); got != "" {
		t.Errorf("held sent %q", got)
	}
	// Before a paste, in its order.
	m, f = start()
	typed(m, 'j', 0, "j")
	m.Update(tea.PasteMsg{Content: "x"})
	if got := types(f.take()); strings.Join(got, ",") != "key,paste" {
		t.Errorf("order %q", got)
	}
	// A terminal that tells repeats: nothing waits.
	m, f = start()
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j", IsRepeat: true})
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j", IsRepeat: true})
	if got := sent(f.take()); got != "" {
		t.Errorf("repeats sent %q", got)
	}
	typed(m, 'j', 0, "j")
	if got := sent(f.take()); got != "j" {
		t.Errorf("a press after the repeats %q", got)
	}
}

// A session that waits for the owner gets no letter held back: it could answer
// the question.
func TestHeldLetterDoesNotAnswer(t *testing.T) {
	atNoon(t)
	// Waiting when the letter comes, or only after it was held.
	for _, early := range []bool{true, false} {
		for _, next := range []string{"due", "key"} {
			m, f := window(t, 140, 40, three...)
			m.visit(m.sel)
			press(m, ']', tea.ModCtrl)
			typed(m, 'j', 0, "j")
			f.take()
			if early {
				m.current().State = "blocked"
			}
			_, cmd := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
			m.current().State = "blocked"
			switch {
			case next == "key":
				typed(m, 'o', 0, "o")
			case cmd != nil:
				m.Update(cmd())
			}
			for _, msg := range f.take() {
				if msg.Type == protocol.TypeKey && msg.Key.Code == 'j' {
					t.Errorf("early %v, %s: the held letter was sent", early, next)
				}
			}
		}
	}
}
