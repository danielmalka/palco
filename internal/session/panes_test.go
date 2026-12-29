package session

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// teller echoes what is typed, and says the size of its terminal at each Enter.
const teller = "printf ready; while read -r x; do stty size; done"

// tellers opens n of them and waits until none has a frame of its own to come.
func (c *screen) tellers(home string, n int) []string {
	c.t.Helper()
	ids := make([]string, n)
	for i := range ids {
		ids[i] = c.open(request(home, teller))
	}
	for _, id := range ids {
		waitFor(c.t, "the program", func() bool { return strings.Contains(c.peek(id), "ready") })
	}
	<-time.After(syncTimeout + 200*time.Millisecond) // the frame owed after the last output
	return ids
}

// split is a show of ids, each with a size of its own.
func split(ids ...string) protocol.Msg {
	m := protocol.Msg{Type: protocol.TypeShow, ID: ids[0], Cols: 60, Rows: 20}
	for i, id := range ids[1:] {
		m.Beside = append(m.Beside, protocol.Pane{ID: id, Cols: 61 + i, Rows: 21 + i})
	}
	return m
}

func (c *screen) press(id string, code rune, text string) {
	c.t.Helper()
	c.send(protocol.Msg{Type: protocol.TypeKey, ID: id, Key: &terminal.Key{Code: code, Text: text}})
}

// frameOf reads until a frame of id satisfies ok, and fails on one of a session
// that is not in view.
func (c *screen) frameOf(id string, ok func(terminal.Frame) bool, view ...string) {
	c.t.Helper()
	for {
		m := c.until(protocol.TypeFrame)
		if !slices.Contains(view, m.ID) {
			c.t.Fatalf("a frame of %s, in view %v", m.ID, view)
		}
		if m.ID == id && ok(*m.Frame) {
			return
		}
	}
}

// layout is the one kept, as a list tells it.
func (c *screen) layout(id string) string {
	c.t.Helper()
	c.send(protocol.Msg{Type: protocol.TypeBackground, ID: id})
	return c.until(protocol.TypeSessions).Layout
}

func TestPanes(t *testing.T) {
	for _, n := range []int{2, 4} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			home := newHome(t)
			spawn(t)
			waitSocket(t, home)
			c := connect(t)
			ids := c.tellers(home, n)

			// One frame of each, of its own size, the one of ID first.
			c.send(split(ids...))
			for i, id := range ids {
				if m := c.next(protocol.TypeFrame); m.ID != id || len(m.Frame.Lines) != 20+i {
					t.Fatalf("frame %d: %d lines of %s, want %s", i, len(m.Frame.Lines), m.ID, id)
				}
			}
			// Then only of the one that changes.
			c.press(ids[1], 'z', "z")
			c.frameOf(ids[1], contains("z"), ids[1])
			for i, id := range ids {
				c.press(id, '\r', "")
				c.frameOf(id, contains(fmt.Sprintf("%d %d", 20+i, 60+i)), ids...)
			}

			// Without Beside, as an older window sends it, the others leave.
			c.send(split(ids[0]))
			c.press(ids[1], 'q', "q")
			for !strings.Contains(c.peek(ids[1]), "q") {
				<-time.After(5 * time.Millisecond)
			}
			c.press(ids[0], 'w', "w")
			c.frameOf(ids[0], contains("w"), ids[0])
		})
	}
}

// A show sends a frame only of a pane that is new or looks different.
func TestShowSendsOnlyWhatChanged(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	ids := c.tellers(home, 2)
	// frames are those sent up to the answer of a list, past a round of them.
	frames := func(m protocol.Msg) (got []string) {
		c.send(m)
		<-time.After(100 * time.Millisecond)
		c.send(protocol.Msg{Type: protocol.TypeBackground, ID: ids[0]})
		for {
			switch r := c.recv(); r.Type {
			case protocol.TypeFrame:
				got = append(got, r.ID)
			case protocol.TypeSessions:
				return got
			}
		}
	}
	check := func(name string, m protocol.Msg, want ...string) {
		t.Helper()
		if got := frames(m); !slices.Equal(got, want) {
			t.Errorf("%s: frames of %v, want %v", name, got, want)
		}
	}
	m := split(ids...)
	check("first", m, ids...)
	check("the same again", m)
	m.Beside[0].Cols++
	check("one resized", m, ids[1])
	m.Fg, m.Bg = "#010203", "#040506"
	check("new colors", m, ids...)
	check("the same colors", m)
	check("one leaves", split(ids[0]))
	check("and comes back", split(ids...), ids[1])

	// Sent to the background, it is out of view: the window dropped its frame.
	c.send(split(ids[0]))
	for _, background := range []bool{true, false} {
		c.send(protocol.Msg{Type: protocol.TypeBackground, ID: ids[0], Background: background})
		c.until(protocol.TypeSessions) // so the next one answers the list asked for
	}
	check("back from the background", split(ids[0]), ids[0])
}

// A show that is refused changes nothing: view, sizes or layout.
func TestBadShowChangesNothing(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	ids := c.tellers(home, 5)
	good := split(ids[:2]...)
	good.Layout = strings.Repeat("a", protocol.MaxLayout)
	c.send(good)

	for name, change := range map[string]func(*protocol.Msg){
		"five":             func(m *protocol.Msg) { *m = split(ids...) },
		"ID again":         func(m *protocol.Msg) { m.Beside[1].ID = m.ID },
		"beside twice":     func(m *protocol.Msg) { m.Beside[1].ID = m.Beside[0].ID },
		"no width":         func(m *protocol.Msg) { m.Beside[1].Cols = 0 },
		"negative height":  func(m *protocol.Msg) { m.Beside[1].Rows = -1 },
		"absurd width":     func(m *protocol.Msg) { m.Beside[1].Cols = maxSide + 1 },
		"size of ID":       func(m *protocol.Msg) { m.Rows = 0 },
		"color":            func(m *protocol.Msg) { m.Bg = "red" },
		"layout too large": func(m *protocol.Msg) { m.Layout = strings.Repeat("b", protocol.MaxLayout+1) },
		"ID not live":      func(m *protocol.Msg) { m.ID = "none" },
	} {
		m := split(ids[2], ids[1], ids[0]) // other sizes too
		m.Layout = "other"
		change(&m)
		c.send(m)
		if got := c.until(protocol.TypeError); got.ID != m.ID || got.Text == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}

	if got := c.layout(ids[0]); got != good.Layout {
		t.Errorf("layout %.10q", got)
	}
	for i, id := range ids[:2] {
		c.press(id, '\r', "")
		c.frameOf(id, contains(fmt.Sprintf("%d %d", 20+i, 60+i)), ids[:2]...)
	}
}

// A session that ends leaves the others in view.
func TestPaneEnds(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	ids := c.tellers(home, 3)
	end := func(id string) {
		c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
		if m := c.until(protocol.TypeExited); m.ID != id {
			t.Fatalf("exited: %+v", m)
		}
	}
	end(ids[2])
	c.send(split(ids[0], ids[2], ids[1]))
	if m := c.until(protocol.TypeError); m.ID != ids[2] {
		t.Fatalf("error: %+v", m)
	}
	c.press(ids[1], '\r', "")
	c.frameOf(ids[1], contains("22 62"), ids[:2]...)
	end(ids[0])
	c.press(ids[1], 'z', "z")
	c.frameOf(ids[1], contains("z"), ids[1])
}

// The layout outlives the window, not the process.
func TestLayoutIsKept(t *testing.T) {
	home := newHome(t)
	first := func() protocol.Msg {
		t.Helper()
		conn, reply, _, err := dial(filepath.Join(home, ".palco"))
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		if reply.Panes != 4 || reply.Protocol != 2 {
			t.Errorf("protocol %d, %d panes", reply.Protocol, reply.Panes)
		}
		return reply
	}
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, "cat"))
	m := split(id)
	m.Layout = "a \"b\" \x1b ç"
	c.send(m)
	if got := c.layout(id); got != m.Layout {
		t.Errorf("listed %q", got)
	}
	_ = c.Close()
	if got := first().Layout; got != m.Layout {
		t.Errorf("the next window got %q", got)
	}
	c = connect(t)
	c.show(id) // as an older window
	if got := c.layout(id); got != "" {
		t.Errorf("not erased: %q", got)
	}
	c.send(m)
	c.layout(id)
	d.stop(t)
	err := filepath.WalkDir(filepath.Join(home, ".palco"), func(path string, e os.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if strings.Contains(string(data), "layout") {
			t.Errorf("%s has the layout", path)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
	spawn(t)
	waitSocket(t, home)
	rawDial(t, home) // left open: a process with no connection and no session leaves
	if got := first().Layout; got != "" {
		t.Errorf("another process has %q", got)
	}
}

// A window on its way out writes nothing over what the new one said.
func TestReplacedWindowKeepsNoLayout(t *testing.T) {
	srv := &server{screen: newClient(nil), layout: "new"}
	m := split("a")
	m.Layout = "old"
	if err := srv.show(newClient(nil), m); err != nil || srv.layout != "new" {
		t.Errorf("layout %q, %v", srv.layout, err)
	}
}

// Every pane counts as looked at while the window has the focus on one of them,
// also after that one ended; a wait is told all the same.
func TestNoNoticeOfTheEndOfAPane(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	mark("widegroup") // the two ends at the last step must fall in one group
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	log := filepath.Join(home, "warned")
	open := func(name string) string {
		dir := filepath.Join(home, name)
		mustMkdir(t, dir)
		return c.open(request(dir, `until [ -e wait ] || [ -e end ]; do sleep 0.02; done
[ -e end ] || printf '\033]7501;state=blocked\033\\'; until [ -e end ]; do sleep 0.02; done`))
	}
	end := func(name, id string) {
		t.Helper()
		touch(t, filepath.Join(home, name, "end"))
		if m := c.until(protocol.TypeExited); m.ID != id {
			t.Fatalf("exited: %+v", m)
		}
	}
	watch := func(id string) { c.send(protocol.Msg{Type: protocol.TypeWatch, ID: protocol.WatchID, Text: id}) }

	focus, beside, hidden := open("focus"), open("beside"), open("hidden")
	c.send(split(focus, beside))
	watch(focus)
	touch(t, filepath.Join(home, "beside", "wait"))
	want := "--app-name=Palco|--|Palco|beside: precisa de você|\n"
	if got := readFile(t, log); got != want {
		t.Fatalf("warned %q", got)
	}
	end("focus", focus)
	end("beside", beside)
	end("hidden", hidden)
	want += "--app-name=Palco|--|Palco|hidden: terminou|\n"
	waitFor(t, "the warning", func() bool { return strings.HasSuffix(readFile(t, log), "terminou|\n") })

	// Looking at none, both are told.
	one, two := open("one"), open("two")
	c.send(split(one, two))
	watch("")
	c.layout(one) // the messages before were handled
	end("one", one)
	end("two", two)
	want += "--app-name=Palco|--|Palco|2 sessões terminaram|\n"
	waitFor(t, "one warning for the two", func() bool { return strings.HasSuffix(readFile(t, log), "terminaram|\n") })
	if got := warnings(t, log); got != want {
		t.Errorf("warned %q", got)
	}
}
