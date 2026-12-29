package session

import (
	"slices"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// What a session waits to be approved. It is kept in memory only, with its
// session: never on disk, in a log, in the history, the activity or a notice.

const (
	maxAsks = 8
	// maxAskBytes and maxAskLines bound what one request holds.
	maxAskBytes = 256 << 10
	maxAskLines = 5000
	maxAskFiles = 200
	maxTool     = 64
	maxSummary  = 2000
	maxKey      = 80
	minName     = 256
	maxExtra    = 1000
	maxNotes    = 8
)

// askedBefore is how long before the state the hook may tell its request: the
// prototype measured 0.2 s. An older one is of a question already gone.
const askedBefore = 2 * time.Second

type asks struct {
	list    []protocol.Request
	changed int // grows with the list, for the window to ask again
	// extra are the keys of those told and not kept: only their count is shown,
	// and only their own answers lower it.
	extra []string
}

// count is how many wait, also those not kept.
func (a *asks) count(state string) int {
	if state != "blocked" {
		return 0
	}
	return len(a.list) + len(a.extra)
}

// waiting is what is shown: nothing unless the program waits for the owner.
func (a *asks) waiting(state string) []protocol.Request {
	if state != "blocked" {
		return nil
	}
	return a.list
}

// state drops what a change of state leaves behind.
func (a *asks) state(from, to string) {
	n, more := len(a.list), len(a.extra)
	switch {
	case from == to:
	case to == "blocked":
		a.expire()
	case from == "blocked" || to == "done" || to == "idle":
		a.list, a.extra = nil, nil
	}
	if len(a.list) != n || len(a.extra) != more {
		a.changed++
	}
}

// expire drops what was told long before the wait; with all of them gone, those
// not kept were of then too.
func (a *asks) expire() {
	n := len(a.list)
	since := time.Now().Add(-askedBefore).UnixMilli()
	a.list = slices.DeleteFunc(a.list, func(r protocol.Request) bool { return r.At < since })
	if n > 0 && len(a.list) == 0 {
		a.extra = nil
	}
}

// add keeps the oldest ones, which are asked first, and counts the others.
func (a *asks) add(r protocol.Request, state string) {
	if state != "blocked" {
		a.expire()
	}
	if len(a.list) < maxAsks {
		a.list = append(a.list, r)
	} else if len(a.extra) < maxExtra {
		a.extra = append(a.extra, r.Key)
	}
	a.changed++
}

func (a *asks) answered(key string) bool {
	i := slices.IndexFunc(a.list, func(r protocol.Request) bool { return r.Key == key })
	if i >= 0 {
		a.list = slices.Delete(a.list, i, i+1)
	} else if j := slices.Index(a.extra, key); j >= 0 {
		a.extra = slices.Delete(a.extra, j, j+1)
	} else {
		return false // a tool that was never asked about
	}
	a.changed++
	return true
}

// set takes the whole list, as read from the file of Codex.
func (a *asks) set(list []protocol.Request) bool {
	var extra []string
	if len(list) > maxAsks {
		for _, r := range list[maxAsks:] {
			extra = append(extra, r.Key)
		}
		list = list[:maxAsks]
	}
	if slices.Equal(a.extra, extra) && slices.EqualFunc(a.list, list, func(x, y protocol.Request) bool { return x.Key == y.Key }) {
		return false
	}
	a.list, a.extra = list, extra
	a.changed++
	return true
}

// takeAsked keeps what a hook told. Like a report, any program of the user can
// send it: it is cleaned and cut, and only shown.
func (srv *server) takeAsked(m protocol.Msg) {
	var r protocol.Request
	if m.Request != nil {
		r = Bound(*m.Request)
		r.At = time.Now().UnixMilli()
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	s := srv.sessions[m.ID]
	if s == nil || !s.options.asks {
		return
	}
	switch {
	case m.Request != nil:
		s.asks.add(r, s.report.State)
	case !s.asks.answered(clip(m.Answered, maxKey)):
		return
	}
	if srv.screen != nil {
		srv.screen.relist()
	}
}

// requests answers the screen with what s waits for.
func (srv *server) requests(c *client, s *session) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	// The file of Codex may tell by now that a call was answered.
	if s.report.State == "blocked" {
		srv.refresh(s)
	}
	m := protocol.Msg{Type: protocol.TypeRequest, ID: s.id, Requests: slices.Clone(s.asks.waiting(s.report.State))}
	if s.report.State == "blocked" {
		m.More = len(s.asks.extra)
	}
	c.push(m)
}

// Asked is a request of a program as the protocol carries it, bounded.
func Asked(r provider.Request) protocol.Request {
	out := protocol.Request{Tool: r.Tool, Kind: r.Kind, Command: r.Command, Dir: r.Dir, Summary: r.Summary, Cut: r.Cut, Key: r.Key,
		Said: r.Said, Raw: r.Raw, Notes: r.Notes}
	for _, f := range r.Files {
		out.Files = append(out.Files, protocol.FileChange(f))
	}
	return Bound(out)
}

// Bound cleans a request and cuts it to size. Nothing of what runs is taken out
// in silence: what would not show is marked and what is cut is said to be.
func Bound(r protocol.Request) protocol.Request {
	room, lines := maxAskBytes, maxAskLines
	// reveal is one line of what runs, within the room left.
	// mark shows what would not show.
	mark := func(s string) string {
		shown, marked := protocol.Reveal(s)
		r.Altered = r.Altered || marked
		r.Lookalike = r.Lookalike || protocol.Lookalike(shown)
		return shown
	}
	clipped := false // the last one did not fit
	// keep takes s from the room left.
	keep := func(s string) string {
		clipped = len(s) > room
		if clipped {
			s, r.Cut = clip(s, room), true
		}
		room -= len(s)
		return s
	}
	reveal := func(s string) string { return keep(mark(s)) }
	// short cuts a name or a phrase, and marks where.
	short := func(s string, n int) string {
		// Cut before, by a first pass: no longer than the limit and the mark. The
		// mark alone says nothing: whoever writes the request can end with it.
		if len(s) > n && (len(s) > n+len("…") || !strings.HasSuffix(s, "…")) {
			s, r.Cut = clip(s, n)+"…", true
		}
		return s
	}
	// name is cut before it takes room, so that a long one does not take that of
	// the others.
	name := func(s string) string { return keep(short(mark(s), maxText)) }
	// The notes and the folder are small and go first: they say how it runs.
	if len(r.Notes) > maxNotes {
		r.Notes, r.Cut = r.Notes[:maxNotes], true
	}
	r.Notes = slices.Clone(r.Notes)
	for i, n := range r.Notes {
		r.Notes[i] = name(n)
	}
	r.Dir = name(r.Dir)
	r.Lookalike = r.Lookalike || r.Kind == protocol.RequestCommand && protocol.LookalikeName(r.Command)
	if r.Command != "" {
		var out []string
		for l := range strings.SplitSeq(r.Command, "\n") {
			if room <= 0 || lines <= 0 {
				r.Cut, r.Long = true, true
				break
			}
			lines--
			out = append(out, reveal(l))
			r.Long = r.Long || clipped
		}
		r.Command = strings.Join(out, "\n")
	}
	r.Files = slices.Clone(r.Files)
	// Counted before any is left out.
	removed := 0
	for _, f := range r.Files {
		if f.Deleted {
			removed++
		}
	}
	r.Deletes = max(r.Deletes, removed)
	if len(r.Files) > maxAskFiles {
		// Those removed are never the ones left out of sight.
		slices.SortStableFunc(r.Files, func(a, b protocol.FileChange) int {
			switch {
			case a.Deleted == b.Deleted:
				return 0
			case a.Deleted:
				return -1
			}
			return 1
		})
		r.Files, r.Cut = r.Files[:maxAskFiles], true
	}
	// The paths take their room before any line: each a share of what is left,
	// and never less than minName.
	left := 2 * len(r.Files)
	path := func(s string) string {
		limit := min(maxText, max(minName, room/max(1, left)))
		left--
		// A tab in a path is part of the name, not a space.
		shown := short(mark(strings.ReplaceAll(s, "\t", "\x00")), limit)
		return keep(strings.ReplaceAll(shown, "‹U+0000›", "‹U+0009›"))
	}
	for i := range r.Files {
		f := &r.Files[i]
		f.Path = path(f.Path)
		f.MovedTo = path(f.MovedTo)
	}
	for i := range r.Files {
		f := &r.Files[i]
		var out []string
		for _, l := range f.Lines {
			if room <= 0 || lines <= 0 {
				r.Cut = true
				break
			}
			lines--
			out = append(out, reveal(l))
		}
		f.Lines = out
	}
	switch r.Kind {
	case protocol.RequestCommand, protocol.RequestEdit:
	default:
		r.Kind = protocol.RequestOther
	}
	r.Tool = short(plain(r.Tool), maxTool)
	// The phrase is not what runs: a cut of it leaves the command whole.
	cut := r.Cut
	summary := short(r.Summary, maxSummary)
	r.Cut = cut
	r.Summary = plain(strings.Join(strings.Fields(summary), " "))
	r.Key = clip(r.Key, maxKey)
	return r
}
