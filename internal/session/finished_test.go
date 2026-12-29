package session

import (
	"testing"
	"time"
)

// A warning of sessions that finished waits its whole time: a timer of one
// already given does not give the next one early.
func TestOneTimerForTheFinished(t *testing.T) {
	wait, every := groupWait, groupEvery
	defer func() { groupWait, groupEvery = wait, every }()
	groupWait, groupEvery = 300*time.Millisecond, 300*time.Millisecond
	srv := &server{}
	srv.alerts.sending = true // nothing is really given
	finish := func(id string) {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.alertFinished(&session{id: id, dir: "/x"})
	}
	queued := func() int {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		return len(srv.alerts.queue)
	}
	finish("a")
	time.Sleep(200 * time.Millisecond)
	srv.mu.Lock()
	srv.flushFinished() // as when the process is leaving
	srv.mu.Unlock()
	finish("b")
	time.Sleep(200 * time.Millisecond) // past the time of the first timer
	if n := queued(); n != 1 {
		t.Fatalf("%d warnings: the second one left early", n)
	}
	waitFor(t, "the second warning", func() bool { return queued() == 2 })
}
