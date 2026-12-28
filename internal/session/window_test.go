package session

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

func (c *screen) peek(id string) string {
	c.t.Helper()
	c.send(protocol.Msg{Type: protocol.TypePeek, ID: id})
	m := c.until(protocol.TypePeek)
	if m.ID != id {
		c.t.Fatalf("peek of %q: %+v", id, m)
	}
	return m.Text
}

func (c *screen) next(kind string) protocol.Msg {
	c.t.Helper()
	m := c.recv()
	if m.Type != kind {
		c.t.Fatalf("got %s %q, want %s", m.Type, m.Text, kind)
	}
	return m
}

// The list is sent on every change, after the reply that made it.
func TestListFollowsTheSessions(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	before := time.Now().UnixMilli()
	c := connect(t)

	c.send(request(home, "cat"))
	id := c.next(protocol.TypeOpened).ID
	list := c.next(protocol.TypeSessions).Sessions
	if len(list) != 1 || list[0].ID != id || list[0].Program != "/bin/sh" || list[0].Dir != home ||
		list[0].Started < before || list[0].Started > time.Now().UnixMilli() || list[0].Background {
		t.Fatalf("after open: %+v", list)
	}

	for _, background := range []bool{true, false} {
		c.send(protocol.Msg{Type: protocol.TypeBackground, ID: id, Background: background})
		list = c.next(protocol.TypeSessions).Sessions
		if len(list) != 1 || list[0].Background != background {
			t.Fatalf("background %v: %+v", background, list)
		}
	}
	// The mark stays for the next window, and the program goes on.
	c.send(protocol.Msg{Type: protocol.TypeBackground, ID: id, Background: true})
	c.next(protocol.TypeSessions)
	c = connect(t)
	if len(c.listed) != 1 || !c.listed[0].Background {
		t.Fatalf("listed: %+v", c.listed)
	}
	c.show(id)
	c.send(protocol.Msg{Type: protocol.TypeKey, ID: id, Key: &terminal.Key{Code: 'z', Text: "z"}})
	c.frame(contains("z"))

	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	if m := c.until(protocol.TypeExited); m.ID != id {
		t.Fatalf("exited: %+v", m)
	}
	if list := c.next(protocol.TypeSessions).Sessions; len(list) != 0 {
		t.Fatalf("after exit: %+v", list)
	}
}

func TestPeek(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	shown := c.open(request(home, "printf shown; cat"))
	c.show(shown)
	c.frame(contains("shown"))
	id := c.open(request(home, `trap 'echo resized > resized' WINCH; seq 1 40
printf '\n\033[31mred\033[m \033]8;;https://x.test\007link\033]8;;\007\n\n\n'; : > printed; while :; do sleep 0.05; done`))
	waitFor(t, "the output", exists(filepath.Join(home, "printed")))
	want := "36\n37\n38\n39\n40\nred link"
	waitFor(t, "the lines", func() bool { return c.peek(id) == want })

	// A view scrolled back stays so, and the peek is of the bottom.
	c.show(id)
	c.send(protocol.Msg{Type: protocol.TypeScroll, ID: id, Delta: 10})
	back := c.frame(func(f terminal.Frame) bool { return f.ScrollOffset == 10 })
	c.show(shown)
	c.frame(contains("shown"))
	if got := c.peek(id); got != want {
		t.Errorf("scrolled back: %q", got)
	}
	// Peeking did not change what is shown: the next frames are of shown.
	c.send(protocol.Msg{Type: protocol.TypeKey, ID: shown, Key: &terminal.Key{Code: 'z', Text: "z"}})
	for {
		m := c.until(protocol.TypeFrame)
		if m.ID != shown {
			t.Fatalf("a frame of %q", m.ID)
		}
		if contains("z")(*m.Frame) {
			break
		}
	}
	c.show(id)
	for {
		m := c.until(protocol.TypeFrame)
		if m.ID == id {
			if !slices.Equal(m.Frame.Lines, back.Lines) {
				t.Errorf("the view moved: %q", m.Frame.Lines)
			}
			break
		}
	}
	if exists(filepath.Join(home, "resized"))() {
		t.Error("the program was resized")
	}
}

func TestStuckSessionHoldsBackNoPeek(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	good := c.open(request(home, "printf good; cat"))
	bad := c.open(request(home, "printf STUCK; cat"))
	// Armed: the mark is in the emulator, so the next frame of it never comes.
	waitFor(t, "the mark", exists(filepath.Join(home, "armed")))
	c.send(protocol.Msg{Type: protocol.TypePeek, ID: bad})
	waitFor(t, "the peek to stick", exists(filepath.Join(home, "sticking")))
	for range 20 { // repeated peeks of the stuck one hold nothing
		c.send(protocol.Msg{Type: protocol.TypePeek, ID: bad})
	}
	for range 20 {
		c.peek(good)
	}
	c.send(protocol.Msg{Type: protocol.TypeBackground, ID: good, Background: true})
	c.until(protocol.TypeSessions)
	touch(t, filepath.Join(home, "unstick"))
	if m := c.until(protocol.TypePeek); m.ID != bad || !strings.Contains(m.Text, "STUCK") {
		t.Errorf("released: %+v", m)
	}
}

func TestNothingLeavesWithControlSequences(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	name := "a\x1b[2J\x1b]0;t\x07b\u009b\u202ec\n"
	dir := filepath.Join(home, name)
	m := request(home, "")
	m.Dir = dir
	mustMkdir(t, dir)
	m.Argv = []string{filepath.Join(dir, "p\x1b[31mq")}
	writeScript(t, m.Argv[0], "#!/bin/sh\nprintf 'x\\033]0;t\\007y\\302\\233z\\342\\200\\256w\\356\\200\\200'; exec sleep 100\n")
	c.send(m)
	id := c.until(protocol.TypeOpened).ID
	list := c.until(protocol.TypeSessions).Sessions
	if len(list) != 1 || list[0].Dir != filepath.Join(home, "ab??c?") || list[0].Program != filepath.Join(home, "ab??c?", "pq") {
		t.Fatalf("listed %q in %q", list[0].Program, list[0].Dir)
	}
	var text string
	waitFor(t, "the output", func() bool { text = c.peek(id); return strings.Contains(text, "w?") })
	if text != "xyzw?" { // the adapter drops C1 and the override; a private use rune is replaced
		t.Errorf("peek %q", text)
	}
}

func TestEndAllWithoutAProcess(t *testing.T) {
	newHome(t)
	if n, err := EndAll(); n != 0 || err != ErrNotRunning {
		t.Errorf("%d, %v", n, err)
	}
}
