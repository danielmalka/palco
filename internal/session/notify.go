package session

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/platform"
)

// msgNoNotice is shown once, when a warning is given up. It fits in 80 columns.
const msgNoNotice = "desisti de avisar fora da janela: notificação e som não saíram"

// Sessions that finish within groupWait are told in one warning, and one of them
// at most every finishEvery. A test changes them.
var (
	groupWait   = 2 * time.Second
	finishEvery = 10 * time.Second
	// groupEvery is the least time between two warnings of the end.
	groupEvery = 10 * time.Second
	// needEvery is the least time between two warnings that one session waits.
	needEvery = 10 * time.Second
	// A warning that fails is tried again after retryWait, which doubles, for
	// retryFor.
	retryWait = 5 * time.Second
	retryFor  = 2 * time.Minute
	// lingerFor is how long a process with nothing else left waits for a warning on
	// its way.
	lingerFor = 5 * time.Second
)

// alerts are the warnings to give, one program at a time. Guarded by server.mu.
type alerts struct {
	queue   []alert
	sending bool
	// group are the sessions that finished and are not in the queue yet.
	group []alert
	// timer tells the group when its time comes, one at a time; round is the
	// number of the group, so that a timer already on its way tells no other.
	timer *time.Timer
	round int
	last  map[string]time.Time // when each last finished
	// asked is when the wait of each was last told, and later those whose next
	// one is put off until needEvery has passed.
	asked map[string]time.Time
	later map[string]bool
	// ended is when the last warning of an end was queued.
	ended time.Time
	// newest is the number of the last warning of each session.
	newest map[string]int
	count  int
	// failed is that one could not be given; told, that the screen heard of it.
	failed, told bool
}

// alert is one warning; done is one that a session finished.
type alert struct {
	id, body string
	done     bool
	number   int
	since    time.Time     // of the first try
	wait     time.Duration // before the next one
}

// alertOf has the project of s and a fixed text, nothing the program wrote.
func alertOf(s *session, what string) alert {
	return alert{id: s.id, body: clip(filepath.Base(s.dir), maxProgram) + ": " + what}
}

// alert warns that s waits for the owner. One that comes too soon after the last
// is put off, and given then if s still waits. The caller holds mu.
func (srv *server) alert(s *session, what string) {
	a := &srv.alerts
	if what != needsYou || a.later[s.id] ||
		slices.ContainsFunc(a.queue, func(q alert) bool { return !q.done && q.id == s.id }) {
		return
	}
	if wait := needEvery - time.Since(a.asked[s.id]); wait > 0 {
		if a.later == nil {
			a.later = map[string]bool{}
		}
		a.later[s.id] = true
		time.AfterFunc(wait, func() {
			srv.mu.Lock()
			defer srv.mu.Unlock()
			delete(a.later, s.id)
			if srv.sessions[s.id] == s && s.report.State == "blocked" {
				srv.alert(s, needsYou)
			}
		})
		return
	}
	if a.asked == nil {
		a.asked = map[string]time.Time{}
	}
	maps.DeleteFunc(a.asked, func(_ string, at time.Time) bool { return time.Since(at) >= needEvery })
	a.asked[s.id] = time.Now()
	srv.enqueue(alertOf(s, what))
}

// looking reports that the owner has s in front of him, as the window says: one
// that shows it may have the overview, or anything else, over it. While he looks
// at one session he sees all those in view. The caller holds mu.
func (srv *server) looking(s *session) bool {
	c := srv.screen
	return c != nil && (c.watching == s.id || c.watching != "" && c.shows(s))
}

// alertFinished adds s to the next warning of finished sessions, unless the
// owner is looking at it or heard of it just now. The caller holds mu.
func (srv *server) alertFinished(s *session) {
	a := &srv.alerts
	if srv.looking(s) || time.Since(a.last[s.id]) < finishEvery {
		return
	}
	if a.last == nil {
		a.last = map[string]time.Time{}
	}
	maps.DeleteFunc(a.last, func(_ string, at time.Time) bool { return time.Since(at) >= finishEvery })
	a.last[s.id] = time.Now()
	one := alertOf(s, finished)
	one.done = true
	a.group = append(a.group, one)
	if a.timer != nil {
		return
	}
	round := a.round
	a.timer = time.AfterFunc(max(groupWait, groupEvery-time.Since(a.ended)), func() {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		if a.round == round {
			srv.flushFinished()
		}
	})
}

// flushFinished queues the warning of the sessions waiting to be told, if any.
// The caller holds mu.
func (srv *server) flushFinished() {
	if srv.alerts.timer != nil {
		srv.alerts.timer.Stop()
		srv.alerts.timer = nil
		srv.alerts.round++
	}
	if len(srv.alerts.group) == 0 {
		return
	}
	one := srv.alerts.group[0]
	if n := len(srv.alerts.group); n > 1 {
		one.body = fmt.Sprintf("%d sessões terminaram", n)
	}
	srv.alerts.group, srv.alerts.ended = nil, time.Now()
	srv.enqueue(one)
}

// enqueue queues a new warning. The caller holds mu.
func (srv *server) enqueue(a alert) {
	if srv.alerts.newest == nil {
		srv.alerts.newest = map[string]int{}
	}
	srv.alerts.count++
	a.number, a.since, a.wait = srv.alerts.count, time.Now(), retryWait
	srv.alerts.newest[a.id] = a.number
	srv.send(a)
}

// send has a given after those before it. The caller holds mu.
func (srv *server) send(a alert) {
	srv.alerts.queue = append(srv.alerts.queue, a)
	if !srv.alerts.sending {
		srv.alerts.sending = true
		go srv.sendAlerts()
	}
}

func (srv *server) sendAlerts() {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for len(srv.alerts.queue) > 0 {
		a := srv.alerts.queue[0]
		srv.mu.Unlock()
		err := give(a)
		srv.mu.Lock()
		srv.alerts.queue = srv.alerts.queue[1:]
		if err != nil {
			srv.retry(a, err)
		}
	}
	srv.alerts.sending = false
	srv.leaveIfIdle()
}

// retry tries a again later, apart from the others, unless it is given up.
// The caller holds mu.
func (srv *server) retry(a alert, err error) {
	// Nothing to warn with does not get better.
	if errors.Is(err, platform.ErrNoNotifier) || time.Since(a.since)+a.wait > retryFor {
		srv.alerts.failed = true
		srv.tellUnsent()
		return
	}
	wait := a.wait
	a.wait = min(2*wait, retryFor/4)
	time.AfterFunc(wait, func() {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		if srv.stands(a) {
			srv.send(a)
		}
	})
}

// stands reports that a is still worth giving: no newer one of its session, which
// still waits, or is still not looked at. The caller holds mu.
func (srv *server) stands(a alert) bool {
	if srv.alerts.newest[a.id] != a.number {
		return false
	}
	s := srv.sessions[a.id]
	if a.done {
		return s == nil || !srv.looking(s)
	}
	return s != nil && s.report.State == "blocked"
}

// give warns as the settings say now.
func give(a alert) error {
	dir, err := stateDir()
	if err != nil {
		return err
	}
	cfg, _ := config.Load(filepath.Join(dir, "config.toml"))
	if a.done && !cfg.NoticeDone {
		return nil
	}
	switch cfg.Notice {
	case config.NoticeSystem:
		return platform.Notify(a.body)
	case config.NoticeSound:
		return platform.Sound()
	}
	return nil
}

// tellUnsent says once that a warning was not given, to the screen there is or
// the next one. The caller holds mu.
func (srv *server) tellUnsent() {
	if srv.alerts.failed && !srv.alerts.told && srv.screen != nil {
		srv.alerts.told = true
		srv.warn(msgNoNotice)
	}
}
