package session

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/codexsession"
	"github.com/danielmalka/palco/internal/protocol"
)

const (
	// maxTasks is how many names are kept; the counts are of the whole list, up
	// to maxListed.
	maxTasks     = 100
	maxListed    = 999
	maxTaskTitle = 200
	maxTaskID    = 64
)

// rereadAfter covers a file written just after the state that asked to read it;
// a test changes it.
var rereadAfter = 500 * time.Millisecond

// tasks is the conversation of a session and its list of tasks, in memory only.
type tasks struct {
	thread string
	// Of Claude Code: the tasks its hooks told, in order of arrival. broken is
	// set when one of them could not be matched, and the list says nothing.
	list   []task
	broken bool
	// Of Codex: the last list in the session file, which may be behind the count
	// in the title. It is kept cleaned and cut, with the counts of the whole.
	plan                []protocol.Task
	planDone, planTotal int
	reading, again      bool
}

type task struct {
	id string
	protocol.Task
}

// other drops what is of another conversation than thread, and reports whether
// there was something.
func (t *tasks) other(thread string) bool {
	if thread == "" || thread == t.thread {
		return false
	}
	had := len(t.list) > 0
	t.thread, t.list, t.broken = clip(thread, maxTaskID), nil, false
	t.keep(nil)
	return had
}

// keep takes a list read from the file of Codex, once for every reading.
func (t *tasks) keep(steps []codexsession.Step) {
	t.plan, t.planDone, t.planTotal = nil, 0, len(steps)
	for i, step := range steps {
		if step.Done {
			t.planDone++
		}
		if i < maxTasks {
			t.plan = append(t.plan, protocol.Task{Title: cleanTitle(step.Title), Done: step.Done})
		}
	}
}

func cleanTitle(s string) string {
	return clip(strings.TrimSpace(plain(clip(s, maxText))), maxTaskTitle)
}

// takeTask applies a change told by Claude Code, and reports whether the list
// may have changed. The caller holds server.mu.
func (s *session) takeTask(thread string, c protocol.TaskChange) bool {
	t := &s.tasks
	// Claude Code keeps its tasks after /clear and when it compacts; any other
	// start of a conversation has its own.
	switch c.Source {
	case "":
	case "clear", "compact":
		t.thread = clip(thread, maxTaskID)
		return false
	default:
		return t.other(thread)
	}
	changed := t.other(thread)
	i := slices.IndexFunc(t.list, func(k task) bool { return k.id == c.ID })
	switch {
	case t.broken:
		return changed
	case c.ID == "" || len(c.ID) > maxTaskID:
		t.broken, t.list = true, nil
	case c.Created:
		if i < 0 {
			if len(t.list) >= maxListed { // the count could no longer be told
				t.broken, t.list = true, nil
				return true
			}
			i = len(t.list)
			t.list = append(t.list, task{id: strings.Clone(c.ID)})
		}
		t.list[i].Task = protocol.Task{Title: cleanTitle(c.Title)}
	case i < 0:
		// A task never told: the list is not whole.
		t.broken, t.list = true, nil
	case c.Status == "deleted":
		t.list = slices.Delete(t.list, i, i+1)
	default:
		if c.Status != "" {
			t.list[i].Done = c.Status == "completed"
		}
		if title := cleanTitle(c.Title); title != "" {
			t.list[i].Title = title
		}
	}
	return true
}

// progress is the count and the list of tasks of s, as listed. The caller holds
// server.mu.
func (s *session) progress() (done, total int, list []protocol.Task) {
	for _, k := range s.tasks.list {
		if k.Done {
			done++
		}
		list = append(list, k.Task)
	}
	if list != nil || s.report.total == 0 {
		return done, len(list), list[:min(len(list), maxTasks)]
	}
	// Codex: the title counts, and the list is shown only when it agrees.
	done, total = s.report.done, s.report.total
	if s.tasks.planTotal != total || s.tasks.planDone != done {
		return done, total, nil
	}
	return done, total, s.tasks.plan
}

// follow takes thread as the conversation of s, a session of Codex, and drops
// what was of another. The caller holds mu.
func (srv *server) follow(s *session, thread string) {
	if s.options.codexHome == "" || thread == s.tasks.thread {
		return
	}
	s.tasks.other(thread)
	s.asks.set(nil)
	s.told = told{}
	// The one kept is of the conversation left; readCodex tells the new one.
	if !strings.HasPrefix(s.thread, strings.TrimSuffix(thread, "...")) {
		srv.setThread(s, "")
	}
	if srv.screen != nil {
		srv.screen.relist()
	}
}

// refresh reads the file of the conversation of s again, apart from whoever
// asks: one read at a time, and one more when asked meanwhile. The caller holds
// mu.
func (srv *server) refresh(s *session) {
	if s.options.codexHome == "" || s.tasks.thread == "" {
		return
	}
	if s.tasks.reading {
		s.tasks.again = true
		return
	}
	s.tasks.reading = true
	go srv.readCodex(s)
}

func (srv *server) readCodex(s *session) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	// Changes that come during a reading are read together, and once more a
	// moment after the last of them.
	for last := false; ; {
		thread := s.tasks.thread
		s.tasks.again = false
		srv.mu.Unlock()
		// Looked for every time: another file of the same start may have come.
		file := codexsession.Find(s.options.codexHome, thread)
		data, err := codexsession.Read(file)
		var pending []protocol.Request
		for _, r := range data.Pending {
			pending = append(pending, Asked(r))
		}
		srv.mu.Lock()
		if thread == s.tasks.thread {
			// Only what a session that waits left unanswered is asked of the owner.
			if s.report.State != "blocked" {
				s.asks.set(nil)
			} else {
				for i := range pending {
					pending[i].At = time.Now().UnixMilli()
				}
				s.asks.set(pending)
			}
			var t told
			if err == nil {
				// The model is told at the start of an answer, which a long one
				// leaves out of the part that is read.
				t.model = cmp.Or(clip(strings.TrimSpace(plain(clip(data.Model, maxText))), maxModel), s.told.model)
				if data.Window > 0 {
					t.used, t.window = data.Used, data.Window
					t.percent = (data.Used*100 + data.Window/2) / data.Window
				}
				// A list written long ago is out of the part that is read.
				if data.Plan != nil {
					s.tasks.keep(data.Plan)
				}
			} else {
				s.tasks.keep(nil)
			}
			s.told = t
			// Kept once it has an answer: an empty one does not open again.
			if err == nil && data.Window > 0 && s.options.tracked {
				srv.setThread(s, codexsession.ID(file))
			}
			if srv.screen != nil && srv.sessions[s.id] == s {
				srv.screen.relist()
			}
		}
		switch {
		case s.tasks.again:
			last = false
		case !last:
			srv.mu.Unlock()
			time.Sleep(rereadAfter)
			srv.mu.Lock()
			last = !s.tasks.again
		default:
			s.tasks.reading = false
			return
		}
	}
}
