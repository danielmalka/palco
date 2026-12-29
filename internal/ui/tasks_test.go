package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

func TestProgressAndTasks(t *testing.T) {
	s := reporting("a", "codex", "idle", false)
	s.Done, s.Total = 3, 7
	for _, title := range []string{"one", "two", "three"} {
		s.Tasks = append(s.Tasks, protocol.Task{Title: title, Done: true})
	}
	s.Tasks = append(s.Tasks, protocol.Task{Title: "four"}, protocol.Task{Title: "five\x1b[2J"})
	m, _ := overview(t, 140, 40, s)
	if !strings.Contains(side(m), "○ ocioso                  3/7") {
		t.Errorf("no count in\n%s", side(m))
	}
	has(t, m, "✓ (+2 antes) three", "✓ two", "○ four", "○ five")

	s.Done, s.Total, s.Tasks = 0, 0, nil
	list(m, s)
	if all := screenText(m); strings.Contains(all, "0/0") || strings.Contains(all, "✓ (+") {
		t.Errorf("tasks without tasks in\n%s", all)
	}
}

// How many came before is of the whole list, also past the names that are sent.
func TestDoneBeyondTheNames(t *testing.T) {
	s := reporting("a", "claude", "idle", false)
	s.Done, s.Total = 130, 130
	for range 3 {
		s.Tasks = append(s.Tasks, protocol.Task{Title: "one", Done: true})
	}
	m, _ := overview(t, 140, 40, s)
	has(t, m, "✓ (+129 antes) one")
}

// An open that takes long says so; one the owner walked away from comes to the
// list and not in front, and another is not asked for meanwhile.
func TestSlowOpen(t *testing.T) {
	m, f := overview(t, 140, 40, reporting("a", "bash", "", false))
	m.visit("a")
	prefixed(m, 'n')
	m.form.dirs = []string{t.TempDir()}
	f.take()
	press(m, tea.KeyEnter, 0)
	if len(f.take()) != 1 {
		t.Fatal("nothing asked")
	}
	wants(t, m, "abrindo…")
	press(m, tea.KeyEscape, 0)
	if m.screen != screenSession || m.sel != "a" {
		t.Fatalf("screen %d, selected %s", m.screen, m.sel)
	}
	prefixed(m, 'n')
	m.form.dirs = []string{t.TempDir()}
	f.take()
	wants(t, m, "abrindo…")
	press(m, tea.KeyEnter, 0)
	if got := f.take(); len(got) != 0 {
		t.Errorf("asked again: %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeOpened, ID: "n"})
	if m.screen != screenNew || m.sel != "a" || m.asked != nil {
		t.Errorf("screen %d, selected %s", m.screen, m.sel)
	}
}

// Esc on "abrindo…" cancels the open; what comes back says nothing.
func TestEscCancelsAnOpen(t *testing.T) {
	m, f := overview(t, 140, 40, reporting("a", "bash", "", false))
	m.visit("a")
	prefixed(m, 'n')
	m.form.dirs = []string{t.TempDir()}
	press(m, tea.KeyEnter, 0)
	f.take()
	press(m, tea.KeyEscape, 0)
	if got := f.take(); len(got) == 0 || got[0].Type != protocol.TypeCancel {
		t.Errorf("sent %+v", got)
	}
	m.from(protocol.Msg{Type: protocol.TypeError, Text: protocol.Cancelled})
	if m.asked != nil || m.notice != "" || m.sel != "a" {
		t.Errorf("asked %v, notice %q, selected %s", m.asked, m.notice, m.sel)
	}
}
