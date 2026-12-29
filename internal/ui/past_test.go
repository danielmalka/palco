package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

var before = []protocol.HistoryEntry{
	{ID: "p1", CLI: "Claude Code", Project: "loja-aurora", Title: "tela de login", Started: time.Date(2026, 12, 27, 18, 20, 0, 0, time.Local).UnixMilli(), Resumable: true},
	{ID: "p2", CLI: "shell", Project: "api-farol", Title: "sem título", Started: time.Date(2026, 12, 27, 9, 5, 0, 0, time.Local).UnixMilli()},
}

func resumes(msgs []protocol.Msg) (ids []string) {
	for _, m := range msgs {
		if m.Type != protocol.TypeResume {
			ids = append(ids, "sent "+m.Type)
			continue
		}
		ids = append(ids, m.ID)
	}
	return ids
}

// The list from before the restart: nothing opens on its own, Enter opens the
// chosen one, without a conversation only the second, and nothing typed here
// reaches a program.
func TestPastScreen(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: before})
	m.openOverview()
	wants(t, m, "↺ 2 sessões abertas antes de reiniciar · ctrl+] r  segundo plano")
	if len(f.sent) != 0 {
		t.Fatalf("sent %+v", f.sent)
	}
	prefixed(m, 'r')
	wants(t, m, "✓ nenhuma", "ABERTAS ANTES DE REINICIAR", "loja-aurora · Claude Code", "27/12 18:20", "tela de login", msgFresh, "Enter  retomar")
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0) // held
	if got := resumes(f.take()); strings.Join(got, ",") != "p1" {
		t.Fatalf("sent %q", got)
	}
	// The one not found stays, and says why.
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "p1", Text: "a pasta não existe mais: /x"})
	wants(t, m, "✗ a pasta não existe mais: /x", "loja-aurora")

	pass(2 * time.Second)
	press(m, tea.KeyDown, 0)
	wants(t, m, "Enter  abrir nova")
	press(m, tea.KeyEnter, 0)
	press(m, tea.KeyEnter, 0) // the key held confirms nothing
	if len(f.sent) != 0 {
		t.Fatalf("one press opened: %+v", f.sent)
	}
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := resumes(f.take()); strings.Join(got, ",") != "p2" {
		t.Fatalf("sent %q", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "new", Text: "p2"})
	if m.screen != screenSession || m.sel != "new" {
		t.Fatalf("screen %d shows %q", m.screen, m.sel)
	}
	f.take()
	press(m, tea.KeyEnter, 0) // still the Enter that asked
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeKey {
			t.Errorf("the program got %+v", msg.Key)
		}
	}
}

// What is looked at is told as it changes: the session in front of a window with
// focus, and nothing otherwise.
func TestWatched(t *testing.T) {
	m, f := window(t, 120, 30, protocol.SessionInfo{ID: "S", Program: "sh"})
	f.watched = nil
	m.Update(tea.FocusMsg{}) // told on the first event
	m.Update(tea.BlurMsg{})
	m.Update(tea.FocusMsg{})
	prefixed(m, 'g')
	press(m, tea.KeyEscape, 0)
	if got := strings.Join(f.watched, ","); got != "S,,S,,S" {
		t.Errorf("told %q", got)
	}
}

func TestSettingsNotice(t *testing.T) {
	m, _, path := settingsWindow(t, 140, 60, "")
	prefixed(m, 'c')
	wants(t, m, "Quando uma sessão precisar de você", "(•) notificação do sistema", "( ) só um som", "( ) nada",
		"avisar também quando terminar", `notificacao = "sistema"`)
	pressAt(t, m, "( ) só um som")
	pressAt(t, m, "avisar também quando terminar")
	wants(t, m, "(•) só um som", `notificacao = "som"`, "avisar_ao_terminar = false")
	if got := readConfig(t, path); got != "notificacao = \"som\"\navisar_ao_terminar = false\n" {
		t.Errorf("file %q", got)
	}
}

func readConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// With nothing in front before, what is typed as the session opens again does
// not reach it, as with the form.
func TestResumeIntoAnEmptyWindow(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: before})
	prefixed(m, 'r')
	press(m, tea.KeyEnter, 0)
	pass(2 * time.Second)
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "new", Text: "p1"})
	f.take()
	press(m, 'y', 0)
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyEnter, 0)
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeKey {
			t.Errorf("the program got %+v", msg.Key)
		}
	}
}

// The list shows the end of the folder; one in doubt is shown whole and takes
// another Enter.
func TestResumeAsksForTheFolder(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 80, 24)
	dir := "/tmp/um-nome-de-pasta-bem-comprido-para-nao-caber/outro-nivel/loja-aurora"
	e := before[0]
	e.Dir = dir
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: []protocol.HistoryEntry{e}})
	prefixed(m, 'r')
	wants(t, m, "…", "nivel/loja-aurora")
	press(m, tea.KeyEnter, 0)
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "p1", Code: protocol.ConfirmFolder, Text: "a pasta não é sua ou mudou desde a sessão: " + dir + " → /home/outro/alvo"})
	wants(t, m, "pasta não é sua ou mudou", "→ /home/outro/alvo", "Enter  abrir nessa pasta")
	// Broken into lines, and nothing of it left out.
	if whole := strings.Join(m.doubtLines(e, 40), ""); !strings.Contains(whole, dir+" → /home/outro/alvo") {
		t.Errorf("the folder is not whole:\n%s", screenText(m))
	}
	f.take()
	press(m, tea.KeyEnter, 0) // the one that asked, held
	if len(f.sent) != 0 {
		t.Fatalf("confirmed by itself: %+v", f.sent)
	}
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeResume || !got[0].Confirmed {
		t.Errorf("sent %+v", got)
	}
}

// "Encerrar" takes an entry out of the list, without opening it; one without a
// title shows when and where it ran.
func TestDismissAndUntitled(t *testing.T) {
	pass := clock(t)
	m, f := window(t, 140, 40)
	e := before[1]
	e.Dir = "/p/api-farol"
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: []protocol.HistoryEntry{e}})
	prefixed(m, 'r')
	wants(t, m, "27/12 09:05", "/p/api-farol", "Encerrar")
	if strings.Contains(screenText(m), "sem título") {
		t.Errorf("untitled:\n%s", screenText(m))
	}
	f.take()
	press(m, tea.KeyRight, 0)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeClose || got[0].ID != "p2" {
		t.Fatalf("sent %+v", got)
	}
	pass(2 * time.Second)
	prefixed(m, 'x')
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeClose {
		t.Errorf("sent %+v", got)
	}
}

// A double click on "Encerrar" takes one entry out, not the one that comes to
// its place.
func TestDoubleClickDismissesOne(t *testing.T) {
	clock(t)
	m, f := window(t, 140, 40)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: before})
	prefixed(m, 'r')
	f.take()
	pressAt(t, m, "Encerrar")
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: before[1:]})
	pressAt(t, m, "Encerrar")
	closed := 0
	for _, msg := range f.take() {
		if msg.Type == protocol.TypeClose {
			closed++
		}
	}
	if closed != 1 {
		t.Errorf("%d closed", closed)
	}
}

// An entry without a title says when and where once, in a wide window and in a
// narrow one.
func TestUntitledSaysItOnce(t *testing.T) {
	for _, width := range []int{140, 80, 60} {
		for _, resumable := range []bool{true, false} {
			m, _ := window(t, width, 30)
			e := before[1]
			e.Dir, e.Resumable = "/p/api-farol", resumable
			m.from(protocol.Msg{Type: protocol.TypeSessions, Past: []protocol.HistoryEntry{e}})
			prefixed(m, 'r')
			all := screenText(m)
			if strings.Count(all, "27/12 09:05") != 1 || strings.Count(all, "/p/api-farol") != 1 || strings.Contains(all, "sem título") {
				t.Errorf("width %d resumable %v:\n%s", width, resumable, all)
			}
		}
	}
}

// Under a dialog or the shortcuts no session is looked at, and a new connection
// is told again.
func TestWatchedUnderADialogAndAfterReconnecting(t *testing.T) {
	m, f := window(t, 120, 30, protocol.SessionInfo{ID: "S", Program: "sh"})
	m.Update(tea.FocusMsg{})
	f.watched = nil
	prefixed(m, '?')
	press(m, tea.KeyEscape, 0)
	prefixed(m, 'x')
	press(m, tea.KeyEscape, 0)
	if got := strings.Join(f.watched, ","); got != ",S,,S" {
		t.Errorf("told %q", got)
	}
	m.lost()
	again := &fake{}
	m.Update(reconnected{conn: again, reply: protocol.Msg{Sessions: []protocol.SessionInfo{{ID: "S", Program: "sh"}}}})
	if got := strings.Join(again.watched, ","); got != "S" {
		t.Errorf("after reconnecting: %q", got)
	}
}

// What the program says it keeps names all of it.
func TestFooterSaysWhatIsKept(t *testing.T) {
	m, _ := window(t, 80, 24)
	prefixed(m, 'h')
	wants(t, m, "Em ~/.palco se guarda título, projeto, CLI, datas, resultado, pasta,", "nome digitado e identificador da conversa; nada do que foi conversado.")
}

// One with no title that did not open keeps the date and the folder, which are
// what tell it apart.
func TestPastFailedKeepsWhenAndWhere(t *testing.T) {
	entry := protocol.HistoryEntry{ID: "u", CLI: "Claude Code", Project: "um-projeto-de-nome-bem-comprido-mesmo", Title: "sem título",
		Dir: "/home/x/trabalho/um-projeto-de-nome-bem-comprido-mesmo", Started: time.Date(2026, 12, 27, 9, 5, 0, 0, time.Local).UnixMilli(), Resumable: true}
	for _, w := range []int{80, 140} {
		m, _ := window(t, w, 40)
		m.from(protocol.Msg{Type: protocol.TypeSessions, Past: []protocol.HistoryEntry{entry}})
		m.openOverview()
		prefixed(m, 'r')
		press(m, tea.KeyEnter, 0)
		m.from(protocol.Msg{Type: protocol.TypeError, ID: "u", Text: "comando \"claude\" não encontrado no PATH, e o shell não respondeu ao procurar o apelido"})
		wants(t, m, "✗ comando", "27/12 09:05 em ", "comprido-mesmo")
	}
}

// The count of what is out of view names only the sides that have some.
func TestBackgroundCountsNoZero(t *testing.T) {
	var past []protocol.HistoryEntry
	for i := range 12 {
		past = append(past, protocol.HistoryEntry{ID: fmt.Sprint("p", i), CLI: "shell", Project: fmt.Sprint("proj", i), Title: "t", Resumable: true})
	}
	m, _ := window(t, 100, 24)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: past})
	prefixed(m, 'r')
	wants(t, m, "↓ mais")
	lacks(t, m, "mais 0 ", "↑ mais")
	for range past {
		press(m, tea.KeyDown, 0)
		lacks(t, m, "mais 0 ")
	}
	press(m, tea.KeyUp, 0)
	for range len(past) - 2 {
		press(m, tea.KeyDown, 0)
	}
}
