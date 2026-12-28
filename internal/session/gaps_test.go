package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// openSlow sends an open and returns once its program runs, with the session
// still not registered.
func openSlow(t *testing.T, c *screen, home, script string) {
	t.Helper()
	m := request(home, `echo $$ > pid; `+script)
	m.Emulator = "slow"
	c.send(m)
	readFile(t, filepath.Join(home, "pid"))
}

func TestSIGTERMWaitsForAnOpenInFlight(t *testing.T) {
	home := newHome(t)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	openSlow(t, c, home, `trap '' HUP; sleep 30`)
	other := connect(t)
	if err := d.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the process to start leaving", func() bool {
		_, err := os.Stat(filepath.Join(home, ".palco", "palco.sock"))
		return errors.Is(err, os.ErrNotExist)
	})
	other.send(request(home, "cat"))
	if m := other.until(protocol.TypeError); !strings.Contains(m.Text, "leaving") {
		t.Errorf("open while leaving: %q", m.Text)
	}
	select {
	case err := <-d.done:
		t.Fatalf("left with an open in flight: %v", err)
	default:
	}
	touch(t, filepath.Join(home, "release"))
	if err := d.wait(t); err != nil {
		t.Fatal(err)
	}
	gone(t, filepath.Join(home, "pid"))
}

func TestOpenOfAReplacedScreenReachesTheNewOne(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	first := connect(t)
	openSlow(t, first, home, "printf born; cat")
	second := connect(t)
	first.until(protocol.TypeReplaced)
	touch(t, filepath.Join(home, "release"))
	m := second.until(protocol.TypeSessions)
	if len(m.Sessions) != 1 {
		t.Fatalf("sessions: %+v", m.Sessions)
	}
	second.show(m.Sessions[0].ID)
	second.frame(contains("born"))
}

func TestExitedCarriesTheLastFrame(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	for range 20 { // never shown
		c.open(request(home, "echo oops; exit 3"))
		m := c.until(protocol.TypeExited)
		if m.Code != 3 || m.Frame == nil || !contains("oops")(*m.Frame) {
			t.Fatalf("exited: %+v", m)
		}
	}
}

func TestSessionListCarriesNoArguments(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)

	m := request(home, "cat")
	m.Argv = []string{strings.Repeat("p", 1<<20)}
	c.send(m)
	if e := c.until(protocol.TypeError); len(e.Text) > 8192 {
		t.Errorf("error of %d bytes", len(e.Text))
	}

	big := strings.Repeat("secret", 16<<10)
	for range 6 { // 9 MiB of arguments in all
		m := request(home, "cat")
		for range 15 {
			m.Argv = append(m.Argv, big)
		}
		c.open(m)
	}
	list := connect(t).listed
	if len(list) != 6 {
		t.Fatalf("%d sessions", len(list))
	}
	for _, s := range list {
		if s.Program != "/bin/sh" || s.Dir != home {
			t.Errorf("listed %.40q in %q", s.Program, s.Dir)
		}
	}
}

// Criterion 4: a child that ignores SIGHUP does not outlive the program.
func TestExitKillsWhatIsLeftOfTheGroup(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.open(request(home, `trap '' HUP; echo $$ > pid; sleep 30 & exit 0`))
	c.until(protocol.TypeExited)
	gone(t, filepath.Join(home, "pid"))
}

// Criterion 9: replies the program is not reading block neither side.
func TestPasteWhileTheProgramOnlyAsks(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `stty raw -echo; printf READY; while [ ! -e go ]; do sleep 0.02; done
i=0; while [ $i -lt 20000 ]; do i=$((i+1)); printf '\033[6n'; done; : > done; cat >/dev/null`))
	c.show(id)
	c.frame(contains("READY"))
	c.send(protocol.Msg{Type: protocol.TypePaste, ID: id, Text: string(make([]byte, 1<<20))})
	c.send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version})
	c.until(protocol.TypeSessions)
	touch(t, filepath.Join(home, "go"))
	waitFor(t, "the program to finish asking", exists(filepath.Join(home, "done")))
}

// Criterion 10: at most one frame each 16 ms.
func TestFramesAreRateLimited(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `i=0; while [ $i -lt 500 ]; do i=$((i+1)); echo tick$i; sleep 0.002; done; echo LAST; cat`))
	start := time.Now()
	c.show(id)
	frames := 1
	for !contains("LAST")(*c.until(protocol.TypeFrame).Frame) {
		frames++
	}
	if limit := int(time.Since(start)/(16*time.Millisecond)) + 2; frames > limit {
		t.Errorf("%d frames, at most %d expected", frames, limit)
	}
}

// A replaced screen does not come back with a hello it had already sent.
func TestReplacedScreenCannotTakeBack(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	open := request(home, `echo $$ > pid; printf kept; cat`)
	open.Emulator = "slow"
	var lines []byte
	for _, m := range []protocol.Msg{{Type: protocol.TypeHello}, open, {Type: protocol.TypeHello}} {
		line, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(append(lines, line...), '\n')
	}
	// One write, so the second hello is already read when the screen changes.
	if _, err := rawDial(t, home).Write(lines); err != nil {
		t.Fatal(err)
	}
	readFile(t, filepath.Join(home, "pid"))
	second := connect(t)
	touch(t, filepath.Join(home, "release"))
	id := second.until(protocol.TypeSessions).Sessions[0].ID
	for range 20 { // the stale hello is handled right after the open
		second.send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version})
		second.until(protocol.TypeSessions)
	}
	second.show(id)
	second.frame(contains("kept"))
}

// The last frame shows the end of the output, whatever the view was held at.
func TestExitedShowsTheEndOfTheOutput(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)

	c.open(request(home, `printf '\033[?2026hFINALTEXT'; exit 3`))
	if m := c.until(protocol.TypeExited); m.Frame == nil || !contains("FINALTEXT")(*m.Frame) {
		t.Errorf("synchronized output left on: %+v", m.Frame)
	}

	id := c.open(request(home, `seq 1 100; printf READY; while [ ! -e go ]; do sleep 0.02; done; printf '\nLAST\033]0;unfinished'`))
	c.show(id)
	c.frame(contains("READY"))
	c.send(protocol.Msg{Type: protocol.TypeScroll, ID: id, Delta: 10})
	c.frame(func(f terminal.Frame) bool { return f.ScrollOffset == 10 })
	touch(t, filepath.Join(home, "go"))
	for {
		m := c.recv()
		if m.Type != protocol.TypeExited {
			continue
		}
		if m.Frame == nil || m.Frame.ScrollOffset != 0 || !contains("LAST")(*m.Frame) {
			t.Errorf("scrolled back: %+v", m.Frame)
		}
		break
	}
}

// A last frame over the message limit is left out; the end still arrives.
func TestExitedLeavesOutAFrameTooLarge(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	// Three colors in every cell, so that a small screen passes the limit
	// quickly: the race detector makes a larger one slow.
	m := request(home, `awk 'BEGIN{for(i=0;i<400;i++){if(i)printf "\n";for(j=0;j<499;j++)printf "\033[4;38;2;%d;%d;200;48;2;%d;%d;200;58;2;%d;%d;200mX",100+i%100,100+j%100,100+j%100,100+i%100,100+i%100,100+j%100}}'; exit 3`)
	m.Cols, m.Rows = 500, 400
	id := c.open(m)
	if x := c.until(protocol.TypeExited); x.ID != id || x.Code != 3 || x.Frame != nil {
		t.Fatalf("id %q code %d, frame sent %v", x.ID, x.Code, x.Frame != nil)
	}
}
