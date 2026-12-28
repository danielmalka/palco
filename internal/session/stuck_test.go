package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
)

// soon is well under the deadline after which the stuck emulator gives up.
const soon = deadline / 2

// openStuck opens a session whose emulator never returns a frame after "go".
func openStuck(t *testing.T, c *screen, home string) string {
	t.Helper()
	return c.open(request(home, `while [ ! -e go ]; do sleep 0.02; done; echo STUCK; exec sleep 100`))
}

func stick(t *testing.T, home string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the emulator to be armed", exists(filepath.Join(home, "armed")))
}

// A session whose peek never returns still ends and frees its place.
func TestCloseOfAStuckEmulator(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := openStuck(t, c, home)
	stick(t, home)
	c.send(protocol.Msg{Type: protocol.TypePeek, ID: id})
	waitFor(t, "the peek", exists(filepath.Join(home, "sticking")))
	start := time.Now()
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	x := c.until(protocol.TypeExited)
	if x.ID != id || x.Frame != nil || time.Since(start) > soon {
		t.Fatalf("exited %+v after %v", x, time.Since(start))
	}
	if list := c.until(protocol.TypeSessions).Sessions; len(list) != 0 {
		t.Errorf("still listed: %+v", list)
	}
	start = time.Now()
	d.stop(t) // SIGTERM
	if time.Since(start) > soon {
		t.Errorf("left after %v", time.Since(start))
	}
}

// The same with the session shown, whose writer asks for the stuck frame.
func TestEndAllWithAStuckShownSession(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := openStuck(t, c, home)
	c.show(id)
	c.until(protocol.TypeFrame)
	stick(t, home)
	waitFor(t, "the frame", exists(filepath.Join(home, "sticking")))
	start := time.Now()
	if n, err := EndAll(); n != 1 || err != nil {
		t.Fatalf("ended %d, %v", n, err)
	}
	if err := d.wait(t); err != nil || time.Since(start) > soon {
		t.Errorf("left after %v: %v", time.Since(start), err)
	}
}

// A preview goes to the window that asked, never to the one that took over.
func TestPeekAnswersWhoAsked(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	first := connect(t)
	id := openStuck(t, first, home)
	stick(t, home)
	first.send(protocol.Msg{Type: protocol.TypePeek, ID: id})
	waitFor(t, "the peek", exists(filepath.Join(home, "sticking")))
	second := connect(t)
	mark := filepath.Join(home, "unstick")
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := second.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if m, err := second.Recv(); err == nil {
		t.Errorf("the second window got %s %q", m.Type, m.Text)
	}
	third := connect(t)
	third.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	third.until(protocol.TypeExited)
}

// The list carries the folder as asked, besides the cleaned one.
func TestListCarriesTheFolderAsAsked(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	dir := filepath.Join(home, "a\x01b")
	mustMkdir(t, dir)
	c.send(request(dir, "exec sleep 100"))
	id := c.until(protocol.TypeOpened).ID
	list := c.until(protocol.TypeSessions).Sessions
	if len(list) != 1 || list[0].Path != dir || list[0].Dir != filepath.Join(home, "a?b") {
		t.Errorf("%+v", list)
	}
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	c.until(protocol.TypeExited)
}
