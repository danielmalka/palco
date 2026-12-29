package session

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// What opens again comes from the history file, which may have been edited: the
// screen only names an entry, and only these forms of it are used.

// The list from before a restart has at most maxPast entries, the newest. A
// resumed one that fails within failsWithin comes back to it.
const (
	maxPast     = 20
	failsWithin = 10 * time.Second
)

// maxRun is far above the name of a program.
const maxRun = 4096

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// oneProgram reports that s names one program: no argument fits in it.
func oneProgram(s string) bool {
	return s != "" && len(s) <= maxRun && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || !unicode.IsPrint(r)
	})
}

// usable reports that an entry can be opened again. Lines of an older version
// have no folder.
func usable(e history.Entry) bool { return filepath.IsAbs(e.Dir) && oneProgram(e.Run) }

// resumable reports that the conversation of e comes back.
func resumable(e history.Entry) bool {
	return uuid.MatchString(e.Thread) && (e.CLI == provider.Name(provider.Claude) || e.CLI == provider.Name(provider.Codex))
}

// commandOf is what is typed to open e again. D11 (a): the name only, none of
// the arguments, which are not kept; an alias is read again.
func commandOf(e history.Entry) []string { return []string{e.Run} }

// again adds to the resolved command line what brings the conversation of e back,
// if it has one.
func again(argv []string, e history.Entry) ([]string, error) {
	if !resumable(e) {
		return argv, nil
	}
	var add []string
	switch kind := provider.Of(argv[0]); {
	case provider.Name(kind) != e.CLI:
		return nil, fmt.Errorf("%q agora abre outro programa: a conversa do %s não volta por ele", e.Run, e.CLI)
	case kind == provider.Claude:
		add = []string{"--resume", e.Thread}
	default:
		add = []string{"resume", e.Thread}
	}
	// Before "--", after which everything is text for the program.
	at := slices.Index(argv, "--")
	if at < 0 {
		at = len(argv)
	}
	return slices.Insert(slices.Clone(argv), at, add...), nil
}

// trusted reports that the folder of e is still the one recorded, and the
// owner's: one under /tmp may be gone after a restart and made again by another
// user, or be a link by now.
func trusted(e history.Entry) bool {
	real, err := filepath.EvalSymlinks(e.Dir)
	return err == nil && real == cmp.Or(e.Real, e.Dir) && platform.Owned(e.Dir)
}

// resume opens again the entry of the ID of m, apart from the reader: the folder
// and the shell may take long.
func (srv *server) resume(c *client, m protocol.Msg) error {
	cancel := srv.pending()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	i := slices.IndexFunc(srv.past, func(e history.Entry) bool { return e.ID == m.ID })
	if i < 0 {
		return errors.New("essa sessão não está mais na lista")
	}
	if srv.resuming[m.ID] { // asked twice: it opens once
		return nil
	}
	if srv.resuming == nil {
		srv.resuming = map[string]bool{}
	}
	srv.resuming[m.ID] = true
	e := srv.past[i]
	go func() {
		err := srv.reopen(c, m, e, cancel)
		srv.mu.Lock()
		delete(srv.resuming, m.ID)
		srv.mu.Unlock()
		if err != nil {
			c.fail(m.ID, err.Error())
		}
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.leaveIfIdle()
	}()
	return nil
}

func (srv *server) reopen(c *client, m protocol.Msg, e history.Entry, cancel <-chan struct{}) error {
	if info, err := os.Stat(e.Dir); err != nil || !info.IsDir() {
		return fmt.Errorf("a pasta não existe mais: %s", plain(clip(e.Dir, maxText)))
	}
	if !m.Confirmed && !trusted(e) {
		folder := plain(clip(e.Dir, maxText))
		if real, err := filepath.EvalSymlinks(e.Dir); err == nil && real != e.Dir {
			folder += " → " + plain(clip(real, maxText))
		}
		c.push(protocol.Msg{Type: protocol.TypeError, ID: m.ID, Code: protocol.ConfirmFolder,
			Text: "a pasta não é sua ou mudou desde a sessão: " + folder})
		return nil
	}
	return srv.open(c, protocol.Msg{ID: m.ID, Argv: commandOf(e), Dir: e.Dir, Env: m.Env,
		Cols: m.Cols, Rows: m.Rows, Fg: m.Fg, Bg: m.Bg}, cancel, &e)
}

// resumed takes e out of the list, in memory and in the history, and reports
// whether the line was written.
func (srv *server) resumed(e history.Entry) bool {
	e.Resumed, e.Result = true, history.Interrupted
	kept := srv.keep(e)
	srv.mu.Lock()
	defer srv.mu.Unlock()
	srv.past = slices.DeleteFunc(srv.past, func(p history.Entry) bool { return p.ID == e.ID })
	srv.notify()
	return kept
}

// dismiss takes the entry of id out of the list and records it as ended by the
// owner. It reports false when there is none, or it is being opened.
func (srv *server) dismiss(id string) bool {
	srv.mu.Lock()
	i := slices.IndexFunc(srv.past, func(e history.Entry) bool { return e.ID == id })
	if i < 0 || srv.resuming[id] {
		srv.mu.Unlock()
		return false
	}
	e := srv.past[i]
	srv.past = slices.Delete(srv.past, i, i+1)
	srv.notify()
	srv.mu.Unlock()
	e.Result, e.Ended = history.Ended, time.Now().UnixMilli()
	srv.keepIf(e, true)
	return true
}

// restore puts e, opened again and refused at once, back in the list.
func (srv *server) restore(e history.Entry) {
	e.Resumed, e.Result = false, history.Interrupted
	srv.keepIf(e, true)
	srv.mu.Lock()
	defer srv.mu.Unlock()
	srv.past = append(srv.past, e)
	slices.SortStableFunc(srv.past, func(a, b history.Entry) int { return cmp.Compare(b.Started, a.Started) })
	srv.notify()
}

// claudeThread takes what the statusline told of the conversation of s. One
// without an answer is not kept, and drops the one of before, as after /clear.
// The caller holds mu.
func (srv *server) claudeThread(s *session, thread string, answered bool) {
	if !s.options.tracked || provider.Of(s.program) != provider.Claude || !uuid.MatchString(thread) {
		return
	}
	switch {
	case answered:
		srv.setThread(s, strings.Clone(thread))
	case thread != s.thread:
		srv.setThread(s, "")
	}
}

// generation is gen, or 0 without a process, as in a test.
func (srv *server) generation() int64 {
	if srv == nil {
		return 0
	}
	return srv.gen
}
