package session

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

func TestSessionLimit(t *testing.T) {
	const limit = 100
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	ids := make([]string, limit)
	var last int64
	for i := range ids {
		c.send(request(home, "exec sleep 100"))
		ids[i] = c.until(protocol.TypeOpened).ID
		list := c.until(protocol.TypeSessions).Sessions
		for _, s := range list {
			if s.ID == ids[i] {
				// Sessions opened one after the other keep their order.
				if s.Started <= last {
					t.Fatalf("session %d started at %d, the one before at %d", i, s.Started, last)
				}
				last = s.Started
			}
		}
	}

	c.send(request(home, ": > extra; exec sleep 100"))
	if m := c.until(protocol.TypeError); !strings.Contains(m.Text, "limite de 100 sessões abertas") {
		t.Fatalf("the 101st: %q", m.Text)
	}
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: ids[0]})
	c.until(protocol.TypeExited)
	if exists(filepath.Join(home, "extra"))() {
		t.Error("the refused program ran")
	}
	c.open(request(home, "exec sleep 100"))
	c.send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version})
	if n := len(c.until(protocol.TypeSessions).Sessions); n != limit {
		t.Errorf("%d sessions", n)
	}

	if n, err := EndAll(); n != limit || err != nil {
		t.Errorf("ended %d, %v", n, err)
	}
}

// Opens in flight count, so that simultaneous ones do not pass the limit.
func TestSimultaneousOpensKeepTheLimit(t *testing.T) {
	srv := &server{sessions: map[string]*session{}}
	for range 99 {
		srv.sessions[string(rune(len(srv.sessions)+1))] = &session{}
	}
	var reserved atomic.Int32
	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			if srv.reserve() == nil {
				reserved.Add(1)
			}
		})
	}
	all.Wait()
	if n := reserved.Load(); n != 1 {
		t.Errorf("%d opens admitted with one place left", n)
	}
}
