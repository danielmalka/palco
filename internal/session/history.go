package session

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// Every read and write of the history happens without server.mu.

const (
	noTitle      = "sem título"
	maxHistory   = 500 // entries in a reply
	maxQuery     = 256
	maxFolder    = 1024 // of each entry of a reply, which has many
	msgNotKept   = "o histórico não foi gravado em ~/.palco/history.jsonl"
	unreadFailed = 1 // Code of a history reply that could not read the file
	cutShort     = 2 // and of one with only the newest sessions
)

// maxTitles bounds the lines a program that keeps changing its title adds; the
// line of the end has the last one anyway.
const maxTitles = 20

// titleWait groups the changes of a topic that come one after the other.
var titleWait = 2 * time.Second

// historian is the history.Log, or a fake of a test.
type historian interface {
	Append(history.Entry) error
	Search(query string, limit int) ([]history.Entry, error)
}

// endDelay is how long the end of a program that left on its own waits to be
// written (ADR-001 3.1): one that the computer ends as it turns off is not ended.
// A test changes it.
var endDelay = 5 * time.Second

// maxThreads bounds the lines a program that keeps changing its conversation adds.
const maxThreads = 50

// entryOf is the history of s as it starts: the program and the project by name,
// and what opening it again takes.
func entryOf(s *session) history.Entry {
	cli := provider.Name(provider.Of(s.program))
	if provider.Of(s.program) == provider.Other {
		cli = clip(filepath.Base(s.program), maxProgram)
	}
	return history.Entry{ID: s.id, CLI: cli, Project: clip(filepath.Base(s.dir), maxProgram), Title: noTitle, Started: s.started,
		Dir: s.folder, Real: s.real, Run: s.typed, Thread: s.thread, Gen: s.srv.generation()}
}

// line is the entry of s as it is now. The caller holds mu.
func line(s *session) history.Entry {
	e := s.entry
	e.Title, e.Thread = title(s), s.thread
	return e
}

// keep writes a line of the history and reports whether it could.
func (srv *server) keep(e history.Entry) bool {
	return srv.history == nil || srv.history.Append(e) == nil
}

// title is the topic of Claude Code; other programs tell what may be the
// owner's request or a command. The caller holds mu.
func title(s *session) string {
	if provider.Of(s.program) != provider.Claude {
		return noTitle
	}
	return cmp.Or(s.told.topic, s.named, noTitle)
}

// retitle has a changed topic written, a moment later, so that a session that is
// interrupted has it. The caller holds mu.
func (srv *server) retitle(s *session) {
	if srv.history == nil || s.titling || s.titles >= maxTitles || title(s) == s.entry.Title {
		return
	}
	s.titling = true
	time.AfterFunc(titleWait, func() { srv.keepTitle(s) })
}

// keepTitle adds a line with the topic of now, unless the end is written.
func (srv *server) keepTitle(s *session) {
	s.logging.Lock()
	defer s.logging.Unlock()
	srv.mu.Lock()
	s.titling = false
	e := line(s)
	write := !s.logged && s.titles < maxTitles && e.Title != s.entry.Title
	if write {
		s.entry = e
		s.titles++
	}
	srv.mu.Unlock()
	srv.keepIf(e, write)
}

// setThread takes id, empty when not known, as the conversation to open s with
// again, and has it written. The caller holds mu.
func (srv *server) setThread(s *session, id string) {
	if id == s.thread || s.threads >= maxThreads {
		return
	}
	// Past the bound no conversation is kept, rather than an old one.
	if s.threads++; s.threads == maxThreads {
		id = ""
	}
	s.thread = id
	if srv.history != nil {
		go srv.keepThread(s)
	}
}

func (srv *server) keepThread(s *session) {
	s.logging.Lock()
	defer s.logging.Unlock()
	srv.mu.Lock()
	e := line(s)
	write := !s.logged && e.Thread != s.entry.Thread
	if write {
		s.entry = e
	}
	srv.mu.Unlock()
	srv.keepIf(e, write)
}

// keepIf writes a line and warns when it could not.
func (srv *server) keepIf(e history.Entry, write bool) {
	if write && !srv.keep(e) {
		srv.mu.Lock()
		srv.warn(msgNotKept)
		srv.mu.Unlock()
	}
}

// keepEnd writes how s ended. An end the owner did not ask for waits endDelay,
// and is never written if the process is told to leave meanwhile or has been: the
// session then counts as interrupted.
func (srv *server) keepEnd(s *session, code int) bool {
	asked := s.asked.Load()
	s.logging.Lock() // no other line is written after this
	defer s.logging.Unlock()
	s.logged = true
	srv.mu.Lock()
	closing, e := srv.closing, line(s)
	changed := e.Title != s.entry.Title || e.Thread != s.entry.Thread
	srv.mu.Unlock()
	end := e
	end.Ended = time.Now().UnixMilli()
	switch {
	case asked:
		end.Result = history.Ended
		return srv.keep(end)
	case code == 0:
		end.Result = history.OK
	default:
		end.Result = history.Failed
	}
	// What was still to be written goes now.
	kept := !changed || srv.keep(e)
	if !closing {
		var after func()
		if from := s.from; from != nil && code != 0 && time.Since(s.opened) < failsWithin {
			after = func() { srv.restore(*from) }
		}
		srv.hold(end, after)
	}
	return kept
}

// hold writes end after endDelay, unless the process is leaving by then, and
// then runs after, if any. Until then it counts as work to do.
func (srv *server) hold(end history.Entry, after func()) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.held == nil {
		srv.held = map[string]history.Entry{}
	}
	srv.held[end.ID] = end
	time.AfterFunc(endDelay, func() {
		srv.mu.Lock()
		closing := srv.closing
		srv.mu.Unlock()
		if closing {
			return
		}
		srv.keepIf(end, true)
		if after != nil {
			after()
		}
		srv.mu.Lock()
		defer srv.mu.Unlock()
		delete(srv.held, end.ID)
		srv.leaveIfIdle()
	})
}

// writeHeld writes the ends that were waiting, when the owner asked the process
// to leave; told to by a signal, they stay unwritten and count as interrupted.
func (srv *server) writeHeld() {
	srv.mu.Lock()
	var ends []history.Entry
	if srv.quitting {
		ends = slices.Collect(maps.Values(srv.held))
	}
	srv.mu.Unlock()
	for _, end := range ends {
		srv.keep(end)
	}
}

// warn tells the screen something of no session in particular. An older screen
// ignores the message. The caller holds mu.
func (srv *server) warn(text string) {
	if srv.screen != nil {
		srv.screen.push(protocol.Msg{Type: protocol.TypeWarning, Text: text})
	}
}

// search answers apart from the reader, so that a large history holds back no
// key. One runs per screen; of what is asked meanwhile, only the last is run.
func (srv *server) search(c *client, query string) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	busy := c.searching
	c.searching, c.query = true, &query
	if busy {
		return
	}
	go func() {
		for {
			srv.mu.Lock()
			next := c.query
			c.query, c.searching = nil, next != nil
			current := srv.screen == c
			srv.mu.Unlock()
			if next == nil || !current {
				return
			}
			reply := srv.found(*next)
			srv.mu.Lock()
			if srv.screen == c {
				c.push(reply)
			}
			srv.mu.Unlock()
		}
	}()
}

// found is the reply to a search; Text repeats what was asked.
func (srv *server) found(query string) protocol.Msg {
	m := protocol.Msg{Type: protocol.TypeHistory, Text: query}
	if srv.history == nil {
		return m
	}
	entries, err := srv.history.Search(clip(query, maxQuery), maxHistory+1)
	switch {
	case err != nil:
		m.Code = unreadFailed
	case len(entries) > maxHistory:
		m.Code, entries = cutShort, entries[:maxHistory]
	}
	srv.mu.Lock()
	for i, e := range entries {
		if end, ok := srv.held[e.ID]; ok { // ended, and not written yet
			entries[i] = end
		}
	}
	for _, e := range entries {
		p := shown(e)
		p.Reopen = srv.reopenable(e)
		p.Run, p.Dir = plain(clipStart(e.Run, maxFolder)), plain(clipStart(e.Dir, maxFolder))
		m.History = append(m.History, p)
	}
	srv.mu.Unlock()
	return m
}

// clipStart keeps the end of a path, which is what tells it apart.
func clipStart(s string, n int) string {
	return strings.ToValidUTF8(s[max(0, len(s)-n):], "")
}

// shown is e as it goes to the screen. The file may have been edited: nothing
// from it goes unclean.
func shown(e history.Entry) protocol.HistoryEntry {
	clean := func(s string) string { return plain(clip(s, maxTopic)) }
	return protocol.HistoryEntry{ID: clean(e.ID), CLI: clean(e.CLI), Project: clean(e.Project), Title: clean(e.Title),
		Started: e.Started, Ended: e.Ended, Result: clean(e.Result)}
}
