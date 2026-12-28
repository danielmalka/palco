package session

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// Criterion 1.
func TestOpenRunsTheProgramAsAsked(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	m := request(home, `stty raw -echo; printf '\033]11;?\007'; head -c 24 > t; mv t bg; { pwd; echo "$MARK"; stty size; echo "[$HOME]"; } > t; mv t out; cat`)
	m.Env = append(m.Env, "MARK=asked")
	m.Cols, m.Rows, m.Bg = 90, 30, "#102030"
	first := c.open(m)
	if got, want := readFile(t, filepath.Join(home, "out")), home+"\nasked\n30 90\n[]\n"; got != want {
		t.Errorf("program saw %q, want %q", got, want)
	}
	if got := readFile(t, filepath.Join(home, "bg")); !strings.Contains(got, "rgb:1010/2020/3030") {
		t.Errorf("background reply %q", got)
	}
	second := c.open(request(home, "cat"))
	if len(first) < 16 || first == second {
		t.Errorf("identifiers %q and %q", first, second)
	}
}

// Criterion 2.
func TestQueryAnsweredWithoutAScreen(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `stty raw -echo; while [ ! -e go ]; do sleep 0.02; done; printf '\033[6n'; head -c 6 > t; mv t reply; printf after; cat`))
	_ = c.Close()
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(home, "reply")); got != "\x1b[1;1R" {
		t.Fatalf("reply %q", got)
	}
	c = connect(t)
	c.show(id)
	c.frame(contains("after"))
}

// Criterion 3.
func TestShowAgainGivesTheSameFrame(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `seq 1 100; printf '\033[6 qEND'; cat`))
	c.show(id)
	c.frame(contains("END"))
	c.send(protocol.Msg{Type: protocol.TypeScroll, ID: id, Delta: 10})
	before := c.frame(func(f terminal.Frame) bool { return f.ScrollOffset == 10 })
	_ = c.Close()

	c = connect(t)
	c.show(id)
	after := c.frame(func(terminal.Frame) bool { return true })
	if before.CursorShape != terminal.CursorBar || !before.CursorSteady {
		t.Errorf("shape %d steady %v", before.CursorShape, before.CursorSteady)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("before %+v\nafter %+v", before, after)
	}
}

// Criterion 3 and the frame owed after synchronized output is left on.
func TestFrameAfterSynchronizedOutputTimesOut(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `printf '\033[?2026hHELD'; cat`))
	c.show(id)
	c.frame(contains("HELD"))
}

// Criterion 4.
func TestExitCodeAndClose(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)

	id := c.open(request(home, `echo $$ > pid1; sleep 30 & exit 7`))
	if m := c.until(protocol.TypeExited); m.ID != id || m.Code != 7 {
		t.Fatalf("exit: %+v", m)
	}
	gone(t, filepath.Join(home, "pid1"))

	id = c.open(request(home, `echo $$ > pid2; exec sleep 30`))
	readFile(t, filepath.Join(home, "pid2"))
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	if m := c.until(protocol.TypeExited); m.ID != id || m.Code != 128+1 {
		t.Fatalf("close: %+v", m)
	}
	gone(t, filepath.Join(home, "pid2"))

	// Input for an ended session is ignored.
	c.send(protocol.Msg{Type: protocol.TypePaste, ID: id, Text: "x"})
	c.send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version})
	c.until(protocol.TypeSessions)

	id = c.open(request(home, `trap '' HUP; echo $$ > pid3; while :; do sleep 0.05; done`))
	readFile(t, filepath.Join(home, "pid3"))
	start := time.Now()
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	if m := c.until(protocol.TypeExited); m.ID != id || m.Code != 128+9 {
		t.Fatalf("kill: %+v", m)
	}
	if d := time.Since(start); d < 5*time.Second {
		t.Errorf("killed after %v", d)
	}
	gone(t, filepath.Join(home, "pid3"))
}

// Criterion 7.
func TestSecondScreenTakesOver(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	first := connect(t)
	id := first.open(request(home, "printf here; cat"))
	second := connect(t)
	first.until(protocol.TypeReplaced)
	if _, err := first.Recv(); err == nil {
		t.Error("the replaced screen is still connected")
	}
	second.show(id)
	second.frame(contains("here"))
}

// Criterion 9.
func TestLargePasteWithAQueryInTheMiddle(t *testing.T) {
	const size = 1 << 20
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `stty raw -echo; printf READY; dd bs=1 count=1000 of=part 2>/dev/null; printf '\033[6n'; head -c 1047576 > rest; head -c 6 > reply; : > done; cat`))
	c.show(id)
	c.frame(contains("READY"))
	text := strings.Repeat("0123456789abcdef", size/16)
	c.send(protocol.Msg{Type: protocol.TypePaste, ID: id, Text: text})
	waitFor(t, "the program to read the paste", exists(filepath.Join(home, "done")))
	part, err := os.ReadFile(filepath.Join(home, "part"))
	if err != nil {
		t.Fatal(err)
	}
	rest, err := os.ReadFile(filepath.Join(home, "rest"))
	if err != nil {
		t.Fatal(err)
	}
	if string(part)+string(rest) != text {
		t.Errorf("got %d bytes, not the pasted text", len(part)+len(rest))
	}
	if reply := readFile(t, filepath.Join(home, "reply")); !strings.HasPrefix(reply, "\x1b[") {
		t.Errorf("reply %q", reply)
	}
}

// Criterion 10.
func TestSlowScreenDoesNotHoldTheProgram(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	m := request(home, `while [ ! -e go ]; do sleep 0.02; done
i=0; while [ $i -lt 100 ]; do i=$((i+1)); echo tick$i; sleep 0.02; done; seq 1 100000; echo LAST; : > done; cat`)
	m.Cols, m.Rows = 300, 100
	id := c.open(m)
	c.send(protocol.Msg{Type: protocol.TypeShow, ID: id, Cols: 300, Rows: 100})
	c.until(protocol.TypeFrame)
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Nothing is read while the program works.
	waitFor(t, "the program to finish", exists(filepath.Join(home, "done")))
	frames := 1
	for !contains("LAST")(*c.until(protocol.TypeFrame).Frame) {
		frames++
	}
	// Two seconds of output at one frame each 16 ms is over 100 frames.
	if frames > 60 {
		t.Errorf("%d frames queued for a screen that was not reading", frames)
	}
}

// Criterion 11.
func TestPanicEndsOnlyItsSession(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	good := c.open(request(home, "printf good; cat"))
	m := request(home, `echo $$ > pid; while [ ! -e go ]; do sleep 0.02; done; echo BOOM; sleep 30`)
	m.Emulator = "boom"
	bad := c.open(m)
	if err := os.WriteFile(filepath.Join(home, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if e := c.until(protocol.TypeError); e.ID != bad {
		t.Fatalf("error: %+v", e)
	}
	if x := c.until(protocol.TypeExited); x.ID != bad {
		t.Fatalf("exited: %+v", x)
	}
	gone(t, filepath.Join(home, "pid"))
	c.show(good)
	c.frame(contains("good"))
}

// Keys, mouse and the wheel reach the right place.
func TestInputEvents(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, `stty raw -echo; seq 1 100 | sed 's/$/\r/'; printf READY; head -c 1 > key; printf '\033[?1000h\033[?1006hMOUSE'; head -c 9 > wheel; cat`))
	c.show(id)
	c.frame(contains("READY"))
	wheel := &terminal.Mouse{Kind: terminal.MouseWheel, Button: 4}
	c.send(protocol.Msg{Type: protocol.TypeMouse, ID: id, Mouse: wheel})
	c.frame(func(f terminal.Frame) bool { return f.ScrollOffset == 3 })
	c.send(protocol.Msg{Type: protocol.TypeKey, ID: id, Key: &terminal.Key{Code: 'z', Text: "z"}})
	if got := readFile(t, filepath.Join(home, "key")); got != "z" {
		t.Errorf("key %q", got)
	}
	c.frame(contains("MOUSE"))
	c.send(protocol.Msg{Type: protocol.TypeMouse, ID: id, Mouse: wheel})
	waitFor(t, "the wheel", func() bool { data, _ := os.ReadFile(filepath.Join(home, "wheel")); return len(data) == 9 })
	if got := readFile(t, filepath.Join(home, "wheel")); got != "\x1b[<64;1;1" {
		t.Errorf("wheel %q", got)
	}
}
