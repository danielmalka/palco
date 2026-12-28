package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// state reads messages until the list says that of id ok accepts.
func (c *screen) state(id string, ok func(protocol.SessionInfo) bool) {
	c.t.Helper()
	for {
		for _, s := range c.until(protocol.TypeSessions).Sessions {
			if s.ID == id && ok(s) {
				return
			}
		}
	}
}

// step lets the program go past one "wait name".
func step(t *testing.T, home, name string) { t.Helper(); touch(t, filepath.Join(home, name)) }

// claude opens a script named claude, which is what makes it one.
func (c *screen) claude(home, script string) string {
	c.t.Helper()
	path := filepath.Join(home, "claude")
	writeScript(c.t, path, "#!/bin/sh\nwait_for() { while [ ! -e \"$1\" ]; do sleep 0.02; done; }\n"+script+"\nexec sleep 100\n")
	m := request(home, "")
	m.Argv = []string{path}
	return c.open(m)
}

func TestStateAndTopicOfASessionNotShown(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.claude(home, `wait_for one; printf '\033]0;\342\234\263 Example\033\\\033]7501;state=working\033\\'
wait_for two; printf '\033]0;\342\240\202 Example\033\\'; : > spun
wait_for three; printf '\033]7501;state=idle\033\\\033]0;\342\234\263 Ex\302\233am\342\200\256ple %05000d\033\\' 7`)
	step(t, home, "one")
	c.state(id, func(s protocol.SessionInfo) bool { return s.State == "working" && s.Busy && s.Topic == "Example" })
	step(t, home, "two")
	waitFor(t, "the symbol to turn", exists(filepath.Join(home, "spun")))
	waitFor(t, "the output to be read", func() bool { c.peek(id); return true })
	// Only the symbol changed: nothing but the answers to the peeks arrives.
	c.send(protocol.Msg{Type: protocol.TypePeek, ID: id})
	c.next(protocol.TypePeek)
	step(t, home, "three")
	list := c.next(protocol.TypeSessions).Sessions
	if len(list) != 1 || list[0].State != "idle" || list[0].Busy || len(list[0].Topic) > maxTopic ||
		!strings.HasPrefix(list[0].Topic, "Ex") || strings.ContainsAny(list[0].Topic, "\x1b\u009b\u202e") {
		t.Errorf("listed %+v", list)
	}
	// The next window is told what is already known.
	if c = connect(t); len(c.listed) != 1 || c.listed[0].State != "idle" {
		t.Errorf("listed %+v", c.listed)
	}
}

// A program that changes state without pause fills no queue: the window stays
// connected and ends up with the last one.
func TestStateFlood(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.claude(home, `wait_for go; i=0
while [ $i -lt 3000 ]; do printf '\033]7501;state=working\033\\'; printf '\033]7501;state=idle\033\\'; i=$((i+1)); done
printf '\033]7501;state=done\033\\'; : > done`)
	step(t, home, "go")
	waitFor(t, "the flood", func() bool { _, err := os.Stat(filepath.Join(home, "done")); return err == nil })
	c.state(id, func(s protocol.SessionInfo) bool { return s.State == "done" })
}
