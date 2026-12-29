package session

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/codexsession"
	"github.com/danielmalka/palco/internal/protocol"
)

func created(id, title string) protocol.TaskChange {
	return protocol.TaskChange{ID: id, Title: title, Created: true}
}

func TestTasksOfClaude(t *testing.T) {
	s := &session{}
	check := func(what string, done int, want ...protocol.Task) {
		t.Helper()
		d, total, list := s.progress()
		if d != done || total != len(want) || !slices.Equal(list, want) {
			t.Errorf("%s: %d/%d %+v", what, d, total, list)
		}
	}
	s.takeTask("a", created("1", "  x\x1b[31m\u202ey\x07 "))
	s.takeTask("a", created("2", "two"))
	s.takeTask("a", protocol.TaskChange{ID: "2", Status: "completed"})
	check("made", 1, protocol.Task{Title: "x?y?"}, protocol.Task{Title: "two", Done: true})
	s.takeTask("a", protocol.TaskChange{ID: "1", Status: "deleted"})
	check("deleted", 1, protocol.Task{Title: "two", Done: true})
	// A task never told, or without an identifier: nothing is guessed.
	s.takeTask("a", protocol.TaskChange{ID: "9", Status: "completed"})
	check("unknown", 0)
	s.takeTask("a", created("3", "three"))
	check("still unknown", 0)
	s.takeTask("b", created("1", "other"))
	check("another conversation", 0, protocol.Task{Title: "other"})
	s.takeTask("b", created("", "no identifier"))
	check("no identifier", 0)

}

// The count is of the whole list; only the names stop at maxTasks.
func TestTasksBeyondTheNames(t *testing.T) {
	s := &session{}
	for i := range 130 {
		s.takeTask("c", created(fmt.Sprint(i), strings.Repeat("é", 1<<16)))
		s.takeTask("c", protocol.TaskChange{ID: fmt.Sprint(i), Status: "completed"})
	}
	done, total, list := s.progress()
	if done != 130 || total != 130 || len(list) != maxTasks || len(list[0].Title) > maxTaskTitle {
		t.Errorf("%d/%d, %d names", done, total, len(list))
	}
}

// Claude Code keeps its tasks after /clear, and only after it.
func TestTasksAcrossConversations(t *testing.T) {
	s := &session{options: options{claudeTasks: true}}
	srv := &server{sessions: map[string]*session{"s": s}}
	report := func(thread string, c *protocol.TaskChange) {
		srv.takeReport(protocol.Msg{ID: "s", Thread: thread, Change: c})
	}
	start := func(thread, source string) { report(thread, &protocol.TaskChange{Source: source}) }
	add := func(thread, id string) {
		c := created(id, id)
		report(thread, &c)
	}
	total := func(what string, want int) {
		t.Helper()
		if _, got, _ := s.progress(); got != want {
			t.Errorf("%s: %d tasks, want %d", what, got, want)
		}
	}
	start("a", "startup")
	add("a", "1")
	// The statusline may tell the new conversation before the hook does.
	report("b", nil)
	total("statusline", 1)
	start("b", "clear")
	total("after /clear", 1)
	report("b", &protocol.TaskChange{ID: "1", Status: "completed"})
	add("b", "2")
	total("counting again", 2)
	start("b", "compact")
	total("after compacting", 2)
	for _, source := range []string{"resume", "startup", "fork"} {
		add("x"+source, "1")
		start("y"+source, source)
		total(source, 0)
	}
}

func TestTasksOfCodex(t *testing.T) {
	s := &session{report: report{done: 1, total: 2}}
	s.tasks.keep([]codexsession.Step{{Title: "a\x07", Done: true}, {Title: "b"}})
	if done, total, list := s.progress(); done != 1 || total != 2 ||
		!slices.Equal(list, []protocol.Task{{Title: "a?", Done: true}, {Title: "b"}}) {
		t.Errorf("%d/%d %+v", done, total, list)
	}
	// A list behind the count of the title is not shown.
	s.report.done = 2
	if done, total, list := s.progress(); done != 2 || total != 2 || list != nil {
		t.Errorf("behind: %d/%d %+v", done, total, list)
	}
}
