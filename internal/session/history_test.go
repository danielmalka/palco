package session

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/protocol"
)

// skipTo returns the next message of the given type, whatever else comes, such as
// the end of a short session.
func (c *screen) skipTo(kind string) protocol.Msg {
	c.t.Helper()
	for {
		if m := c.recv(); m.Type == kind {
			return m
		}
	}
}

func (c *screen) start(m protocol.Msg) string {
	c.t.Helper()
	c.send(m)
	return c.skipTo(protocol.TypeOpened).ID
}

// history asks for the history until ok accepts it.
func (c *screen) history(query string, ok func([]protocol.HistoryEntry) bool) []protocol.HistoryEntry {
	c.t.Helper()
	for range 500 {
		c.send(protocol.Msg{Type: protocol.TypeHistory, Text: query})
		m := c.skipTo(protocol.TypeHistory)
		if m.Text != query || m.Code != 0 {
			c.t.Fatalf("reply %q code %d", m.Text, m.Code)
		}
		if ok(m.History) {
			return m.History
		}
		time.Sleep(5 * time.Millisecond) // poll interval
	}
	c.t.Fatal("the history did not come")
	return nil
}

func results(entries []protocol.HistoryEntry) string {
	var all []string
	for _, e := range entries {
		all = append(all, e.Result)
	}
	return strings.Join(all, ",")
}

// Criteria 1 to 3: a line when a session opens and one when it ends, newest
// first, with no argument, environment or typed text.
func TestHistory(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)

	ok := request(home, `exit 0 # SECRETARG`)
	ok.Env = append(ok.Env, "MARK=SECRETENV")
	c.start(ok)
	c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == "ok" })
	c.start(request(home, `exit 3`))
	closed := c.start(request(home, `stty -echo; printf '\033]0;SECRETTITLE\007'; printf ready; cat`))
	c.show(closed)
	for !contains("ready")(*c.skipTo(protocol.TypeFrame).Frame) {
	}
	c.send(protocol.Msg{Type: protocol.TypePaste, ID: closed, Text: "SECRETPASTE\n"})
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: closed})
	c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == "encerrada,falhou,ok" })
	running := c.start(request(home, `cat`))
	got := c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == ",encerrada,falhou,ok" })
	if e := got[0]; e.ID != running || e.CLI != "shell" || e.Project != filepath.Base(home) || e.Title != "sem título" || e.Started == 0 {
		t.Errorf("entry %+v", e)
	}
	if found := c.history("SHELL", func([]protocol.HistoryEntry) bool { return true }); len(found) != 4 {
		t.Errorf("search by CLI: %d", len(found))
	}

	data := readFile(t, filepath.Join(home, ".palco", "history.jsonl"))
	for _, secret := range []string{"SECRET", "stty", "exit 3"} {
		if strings.Contains(data, secret) {
			t.Errorf("the file has %q:\n%s", secret, data)
		}
	}
	for path, want := range map[string]os.FileMode{".palco": 0o700, ".palco/history.jsonl": 0o600} {
		if info, err := os.Stat(filepath.Join(home, path)); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v", path, info, err)
		}
	}

	// The process is ended without the owner asking: the session gets no end. The
	// ends of before are on disk by then: they wait, see hold.
	waitFor(t, "the ends on disk", func() bool {
		b := readFile(t, filepath.Join(home, ".palco", "history.jsonl"))
		return strings.Contains(b, `"result":"ok"`) && strings.Contains(b, `"result":"falhou"`)
	})
	d.stop(t)
	spawn(t)
	waitSocket(t, home)
	c = connect(t)
	c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == "interrompida,encerrada,falhou,ok" })
}

// Criterion 4: a history that cannot be written warns and ends no session.
func TestHistoryNotWritable(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	if err := os.Mkdir(filepath.Join(home, ".palco", "history.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := connect(t)
	c.send(request(home, "cat"))
	id := c.skipTo(protocol.TypeOpened).ID
	if m := c.skipTo(protocol.TypeWarning); m.Text != msgNotKept {
		t.Errorf("warning %q", m.Text)
	}
	c.show(id)
	c.send(protocol.Msg{Type: protocol.TypePaste, ID: id, Text: "alive"})
	c.frame(contains("alive"))
	c.send(protocol.Msg{Type: protocol.TypeHistory})
	if m := c.skipTo(protocol.TypeHistory); m.Code != unreadFailed {
		t.Errorf("code %d", m.Code)
	}
}

// The topic of Claude Code is kept while it runs, so that a session that is
// interrupted has it: one line for a burst of changes.
func TestClaudeTitleIsKeptWhileRunning(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	claude := filepath.Join(home, "claude")
	writeScript(t, claude, `#!/bin/sh
for t in Um Dois Tres; do printf '\033]0;* %s\007' $t; sleep 0.1; done
while [ ! -e more ]; do sleep 0.05; done
printf '\033]0;* Quatro\007'
while [ ! -e last ]; do sleep 0.05; done
printf '\033]0;* Cinco\007'; : > said
sleep 60
`)
	c := connect(t)
	m := request(home, "")
	m.Argv = []string{claude}
	c.start(m)
	file := filepath.Join(home, ".palco", "history.jsonl")
	lines := func(title string, n int) {
		t.Helper()
		var data string
		waitFor(t, title+" in the history", func() bool {
			b, _ := os.ReadFile(file)
			data = string(b)
			return strings.Contains(data, `"title":"`+title+`"`)
		})
		if got := strings.Count(data, "\n"); got != n {
			t.Errorf("%d lines at %s:\n%s", got, title, data)
		}
	}
	touch := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lines("Tres", 2) // the start and one for the three
	touch("more")
	lines("Quatro", 3)
	// Changed just before the process leaves: written on the way out.
	touch("last")
	waitFor(t, "the last title", exists(filepath.Join(home, "said")))
	pause := time.After(300 * time.Millisecond) // the output is read
	<-pause
	d.stop(t)
	spawn(t)
	waitSocket(t, home)
	c = connect(t)
	got := c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == "interrompida" })
	if got[0].Title != "Cinco" {
		t.Errorf("title %q", got[0].Title)
	}
}

// A link in place of the settings is not read, and keeps nothing from opening.
func TestLinkedSettingsStillOpen(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	target := filepath.Join(home, "dotfiles.toml")
	if err := os.WriteFile(target, []byte("tarefas = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(home, ".palco", "config.toml")); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	connect(t)
	if n, err := EndAll(); err != nil || n != 0 {
		t.Errorf("end all: %d %v", n, err)
	}
}

// slowHistory holds every search until release is closed.
type slowHistory struct{ searching, release chan struct{} }

func (slowHistory) Append(history.Entry) error { return nil }

func (h slowHistory) Search(string, int) ([]history.Entry, error) {
	h.searching <- struct{}{}
	<-h.release
	return make([]history.Entry, maxHistory+1), nil
}

// Criterion 5: a slow search holds back neither the reader of the connection
// nor the sessions.
func TestSlowSearchHoldsNothingBack(t *testing.T) {
	h := slowHistory{make(chan struct{}, 8), make(chan struct{})}
	release := sync.OnceFunc(func() { close(h.release) })
	defer release()
	a, b := net.Pipe()
	defer func() { _, _ = a.Close(), b.Close() }()
	c := newClient(protocol.NewConn(a))
	c.greeted = true
	srv := &server{history: h, screen: c}

	handled := make(chan struct{})
	go func() {
		srv.handle(c, protocol.Msg{Type: protocol.TypeHistory})
		close(handled)
	}()
	for what, done := range map[string]chan struct{}{"the search": h.searching, "the reader": handled} {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatalf("%s is held back", what)
		}
	}
	if !srv.mu.TryLock() {
		t.Fatal("the search holds the server")
	}
	srv.mu.Unlock()
	release()
	select {
	case m := <-c.out:
		if m.Code != cutShort || len(m.History) != maxHistory {
			t.Errorf("code %d, %d entries", m.Code, len(m.History))
		}
	case <-time.After(deadline):
		t.Fatal("no reply")
	}
}

// written keeps the lines appended to it.
type written struct{ entries *[]history.Entry }

func (w written) Append(e history.Entry) error {
	*w.entries = append(*w.entries, e)
	return nil
}
func (written) Search(string, int) ([]history.Entry, error) { return nil, nil }

// A title that comes after the end is written adds no line, which would be read
// in its place. A program that keeps changing it adds at most maxTitles.
func TestTitleLines(t *testing.T) {
	var lines []history.Entry
	srv := &server{history: written{&lines}}
	s := &session{program: "claude", entry: history.Entry{ID: "s", Title: noTitle}}
	change := func(topic string) {
		srv.mu.Lock()
		s.named = topic
		srv.mu.Unlock()
		srv.keepTitle(s)
	}
	change("first")
	s.asked.Store(true) // an end of its own would wait, see hold
	srv.keepEnd(s, 0)
	change("late")
	if last := lines[len(lines)-1]; len(lines) != 2 || last.Title != "first" || last.Result != history.Ended {
		t.Errorf("after the end: %d lines, last %+v", len(lines), last)
	}

	lines, s = nil, &session{program: "claude", entry: history.Entry{ID: "s", Title: noTitle}}
	for i := range 100 {
		change(strconv.Itoa(i))
	}
	s.asked.Store(true)
	if len(lines) != maxTitles {
		t.Fatalf("%d title lines", len(lines))
	}
	srv.keepEnd(s, 0)
	if last := lines[len(lines)-1]; len(lines) != maxTitles+1 || last.Title != "99" {
		t.Errorf("%d lines, last %+v", len(lines), last)
	}
}
