package session

import (
	"cmp"
	"path/filepath"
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

// entryOf is the history of s as it starts: the program and the folder by name
// only.
func entryOf(s *session) history.Entry {
	cli := provider.Name(provider.Of(s.program))
	if provider.Of(s.program) == provider.Other {
		cli = clip(filepath.Base(s.program), maxProgram)
	}
	return history.Entry{ID: s.id, CLI: cli, Project: clip(filepath.Base(s.dir), maxProgram), Title: noTitle, Started: s.started}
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
	e := s.entry
	e.Title = title(s)
	write := !s.logged && s.titles < maxTitles && e.Title != s.entry.Title
	if write {
		s.entry = e
		s.titles++
	}
	srv.mu.Unlock()
	if write && !srv.keep(e) {
		srv.mu.Lock()
		srv.warn(msgNotKept)
		srv.mu.Unlock()
	}
}

// keepEnd writes how s ended. When the process itself is leaving, a session the
// owner did not end gets no end: it counts as interrupted.
func (srv *server) keepEnd(s *session, code int) bool {
	asked := s.asked.Load()
	s.logging.Lock() // no title is written after this
	defer s.logging.Unlock()
	s.logged = true
	srv.mu.Lock()
	closing, e := srv.closing, s.entry
	e.Title = title(s)
	changed := e.Title != s.entry.Title
	srv.mu.Unlock()
	switch {
	case asked:
		e.Result = history.Ended
	case closing:
		return !changed || srv.keep(e) // the title that was still to be written
	case code == 0:
		e.Result = history.OK
	default:
		e.Result = history.Failed
	}
	e.Ended = time.Now().UnixMilli()
	return srv.keep(e)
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
	// The file may have been edited: nothing from it goes unclean.
	clean := func(s string) string { return plain(clip(s, maxTopic)) }
	for _, e := range entries {
		e.ID, e.CLI, e.Project = clean(e.ID), clean(e.CLI), clean(e.Project)
		e.Title, e.Result = clean(e.Title), clean(e.Result)
		m.History = append(m.History, protocol.HistoryEntry(e))
	}
	return m
}
