package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

func reopenable(how ...string) (entries []protocol.HistoryEntry) {
	for i, h := range how {
		e := past(0, 14-i%10, "Claude Code", "p"+string(rune('a'+i%26)), "t", "ok")
		e.ID, e.Reopen = "h"+string(rune('a'+i%26)), h
		entries = append(entries, e)
	}
	return entries
}

func onHistory(t *testing.T, entries []protocol.HistoryEntry) (*model, *fake, func(time.Duration)) {
	t.Helper()
	pass := clock(t)
	m, f := window(t, 140, 40)
	prefixed(m, 'h')
	m.from(protocol.Msg{Type: protocol.TypeHistory, History: entries})
	f.take()
	return m, f, pass
}

func TestReopenFromTheHistory(t *testing.T) {
	m, f, pass := onHistory(t, reopenable(protocol.ReopenResume, protocol.ReopenNew, protocol.ReopenBusy, protocol.ReopenOpen, protocol.ReopenLost, ""))
	press(m, tea.KeyEnter, 0)
	wants(t, m, "Reabrir sessão", "❯ Retomar a conversa", "Começar nova")
	press(m, tea.KeyEnter, 0) // held
	press(m, tea.KeyEscape, 0)
	if m.confirm != nil || m.screen != screenHistory || len(f.sent) != 0 {
		t.Fatalf("esc: %+v", f.sent)
	}

	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeResume || got[0].Reopen != protocol.ReopenResume || got[0].Confirmed || got[0].ID != "ha" {
		t.Fatalf("sent %+v", got)
	}
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0) // one is on its way
	if m.confirm != nil || len(f.sent) != 0 {
		t.Fatalf("asked twice: %+v", f.sent)
	}

	// The folder is confirmed as on the list from before a restart.
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "ha", Code: protocol.ConfirmFolder, Text: "a pasta não é sua: /tmp/x"})
	wants(t, m, "Confirmar a pasta", "a pasta não é sua: /tmp/x", "❯ Abrir nessa pasta")
	press(m, tea.KeyEnter, 0) // on its way: not an answer
	if len(f.sent) != 0 {
		t.Fatalf("confirmed at once: %+v", f.sent)
	}
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || !got[0].Confirmed || got[0].Reopen != protocol.ReopenResume {
		t.Fatalf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "ha", Text: "a pasta não existe mais: /x"})
	wants(t, m, "não abriu: a pasta não existe mais: /x")

	// Only a new one, with the warning.
	for _, warn := range []string{msgFresh, "já está aberta em outra sessão"} {
		pass(2 * time.Second)
		press(m, tea.KeyDown, 0)
		press(m, tea.KeyEnter, 0)
		wants(t, m, "❯ Começar nova", warn)
		if strings.Contains(screenText(m), "Retomar a conversa") {
			t.Error("offered to resume")
		}
		pass(2 * time.Second)
		press(m, tea.KeyEscape, 0)
	}
	// Those that do not open say why.
	for _, why := range []string{"ainda está aberta", "não foram gravados", "Processo antigo"} {
		pass(2 * time.Second)
		press(m, tea.KeyDown, 0)
		press(m, tea.KeyEnter, 0)
		wants(t, m, why)
		if m.confirm != nil || len(f.sent) != 0 {
			t.Fatalf("%s: %+v", why, f.sent)
		}
	}
}

// A click opens the question, the second of a double one answers nothing, and
// what opens comes to the front.
func TestReopenByClick(t *testing.T) {
	m, f, pass := onHistory(t, reopenable(protocol.ReopenResume))
	pressAt(t, m, " pa ")
	pressAt(t, m, " Começar nova ")
	if m.confirm == nil || len(f.sent) != 0 {
		t.Fatalf("double click: %+v", f.sent)
	}
	pass(2 * time.Second)
	pressAt(t, m, " Começar nova ")
	if got := f.take(); len(got) != 1 || got[0].Reopen != protocol.ReopenNew || got[0].ID != "ha" {
		t.Fatalf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "new", Text: "ha"})
	if m.screen != screenSession || m.sel != "new" {
		t.Fatalf("screen %d shows %q", m.screen, m.sel)
	}
}

func TestHistoryChoiceStaysInView(t *testing.T) {
	how := make([]string, 26)
	for i := range how {
		how[i] = protocol.ReopenNew
	}
	m, _, _ := onHistory(t, reopenable(how...))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	chosen := func() string {
		for _, r := range strings.Split(screenText(m), "\n") {
			if strings.Contains(r, "❯") {
				return r
			}
		}
		return ""
	}
	for _, d := range []rune{tea.KeyDown, tea.KeyUp} {
		for range 30 {
			press(m, d, 0)
			if want := " p" + string(rune('a'+m.hist.sel)) + " "; !strings.Contains(chosen(), want) {
				t.Fatalf("entry %d, scroll %d, not in view: %q", m.hist.sel, m.hist.scroll, screenText(m))
			}
		}
	}
	if m.hist.scroll != 0 {
		t.Errorf("top at %d", m.hist.scroll)
	}
}

// The second click of the double one that asked does not confirm the folder; a
// later one does.
func TestDoubleClickDoesNotConfirmTheFolder(t *testing.T) {
	doubt := protocol.Msg{Type: protocol.TypeError, ID: "ha", Code: protocol.ConfirmFolder, Text: "a pasta não é sua: /tmp/x"}
	m, f, pass := onHistory(t, reopenable(protocol.ReopenResume))
	press(m, tea.KeyEnter, 0)
	pass(2 * time.Second)
	pressAt(t, m, " Começar nova ")
	f.take()
	m.from(doubt) // before the second click
	pressAt(t, m, " Abrir nessa pasta ")
	if got := f.take(); len(got) != 0 || m.confirm == nil {
		t.Fatalf("double click sent %+v", got)
	}
	pass(2 * time.Second)
	pressAt(t, m, " Abrir nessa pasta ")
	if got := f.take(); len(got) != 1 || !got[0].Confirmed {
		t.Fatalf("a later click sent %+v", got)
	}

	// The same on the list from before a restart.
	m, f = window(t, 140, 40)
	m.from(protocol.Msg{Type: protocol.TypeSessions, Past: before})
	prefixed(m, 'r')
	pressAt(t, m, " Enter  retomar ")
	f.take()
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "p1", Code: protocol.ConfirmFolder, Text: "x"})
	pressAt(t, m, " Enter  abrir nessa pasta ")
	if got := f.take(); len(got) != 0 {
		t.Fatalf("double click on the list sent %+v", got)
	}
	pass(2 * time.Second)
	pressAt(t, m, " Enter  abrir nessa pasta ")
	if got := f.take(); len(got) != 1 || !got[0].Confirmed {
		t.Fatalf("a later click on the list sent %+v", got)
	}
}

// The dialog says what it runs and where, keeps its buttons in a low window, and
// confirms nothing that is not whole on the screen.
func TestReopenDialogFits(t *testing.T) {
	e := reopenable(protocol.ReopenResume)
	e[0].Run, e[0].Dir = "cx", "/home/u/"+strings.Repeat("d/", 200)+"fim"
	m, f, pass := onHistory(t, e)
	press(m, tea.KeyEnter, 0)
	wants(t, m, "programa: cx", "pasta: …", "d/fim")
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 6})
	wants(t, m, "Retomar a conversa", "Começar nova")
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 1 || got[0].Type != protocol.TypeResume {
		t.Fatalf("sent %+v", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.from(protocol.Msg{Type: protocol.TypeError, ID: "ha", Code: protocol.ConfirmFolder, Text: "a pasta não é sua: " + e[0].Dir})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 8})
	wants(t, m, "Abrir nessa pasta", "Cancelar")
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 0 {
		t.Fatalf("confirmed what was cut: %+v", got)
	}
	wants(t, m, "aumente a janela")

	// Too low even for the buttons.
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 3})
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 0 {
		t.Fatalf("confirmed without buttons: %+v", got)
	}
}

func TestEnterAfterTheWheel(t *testing.T) {
	how := make([]string, 26)
	for i := range how {
		how[i] = protocol.ReopenNew
	}
	m, _, pass := onHistory(t, reopenable(how...))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	for range 20 {
		m.wheel(1)
	}
	press(m, tea.KeyEnter, 0)
	if m.confirm != nil || !m.chosenInView() {
		t.Fatalf("acted on a line out of view: %+v", m.confirm)
	}
	pass(2 * time.Second)
	press(m, tea.KeyEnter, 0)
	if m.confirm == nil {
		t.Fatal("the line in view did not open")
	}
}

func TestChoiceInViewOfALowWindow(t *testing.T) {
	m, _, _ := onHistory(t, reopenable(protocol.ReopenNew, protocol.ReopenNew, protocol.ReopenNew))
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 8})
	for _, d := range []rune{tea.KeyDown, tea.KeyDown, tea.KeyUp, tea.KeyUp} {
		press(m, d, 0)
		if !m.chosenInView() {
			t.Fatalf("entry %d, scroll %d", m.hist.sel, m.hist.scroll)
		}
	}
}

func TestReconnectSearchesOnce(t *testing.T) {
	m, _, _ := onHistory(t, reopenable(protocol.ReopenNew))
	m.down = true
	f := &fake{}
	m.Update(reconnected{conn: f, reply: protocol.Msg{Sessions: three}})
	n := 0
	for _, msg := range f.sent {
		if msg.Type == protocol.TypeHistory {
			n++
		}
	}
	if n != 1 {
		t.Errorf("searched %d times", n)
	}
}
