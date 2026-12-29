package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
)

// fakeNotifiers takes every warning of the test process away from the system.
// With HOME/notify and HOME/sound, which log how they were run, they are those;
// with HOME/mute there is nothing to warn with; else the warning goes nowhere.
func fakeNotifiers() {
	home := os.Getenv("HOME")
	platform.PowerShell, platform.NotifySend, platform.SoundPlayers = "", "/bin/true", nil
	switch {
	case marked("notify"):
		platform.NotifySend = filepath.Join(home, "notify")
		platform.SoundPlayers = [][]string{{filepath.Join(home, "sound")}}
	case marked("mute"):
		platform.NotifySend = ""
	}
}

func fakeWarnings(t *testing.T, home string) {
	t.Helper()
	writeScript(t, filepath.Join(home, "notify"), "#!/bin/sh\nprintf '%s|' \"$@\" >> \"$HOME/warned\"; echo >> \"$HOME/warned\"\n")
	writeScript(t, filepath.Join(home, "sound"), "#!/bin/sh\necho sound >> \"$HOME/warned\"\n")
}

// blocked opens a program that says it waits, leaves it, and waits again each
// time the folder has a file named more.
const blocked = `b() { printf '\033]7501;state=blocked:msg=U0VDUkVU\033\\'; }
w() { printf '\033]7501;state=working\033\\'; }
b; sleep 0.2; b
while [ ! -e more ]; do sleep 0.05; done
w; sleep 0.2; b; cat`

// One warning for each time a session starts to wait, with the window closed
// too, with the project and the fixed text only, as the settings say then.
func TestNotice(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	name := `a "b" $(touch pwned); c`
	dir := filepath.Join(home, name)
	mustMkdir(t, dir)
	c.start(request(dir, blocked))
	_ = c.Close() // no window
	log := filepath.Join(home, "warned")
	said := "--app-name=Palco|--|Palco|" + name + ": precisa de você|\n"
	if got := readFile(t, log); got != said {
		t.Fatalf("warned %q, want %q", got, said)
	}
	settings := filepath.Join(home, ".palco", "config.toml")
	if err := os.WriteFile(settings, []byte("notificacao = \"som\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "more"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the sound", func() bool { return strings.HasSuffix(readFile(t, log), "sound\n") })
	if got := readFile(t, log); got != said+"sound\n" {
		t.Errorf("warned %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Error("the name of the folder ran")
	}
}

// A warning that cannot be given is told once, also to a window that comes
// later, and the sessions go on.
func TestNoticeFails(t *testing.T) {
	home := newHome(t)
	if err := os.WriteFile(filepath.Join(home, "mute"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	first := c.start(request(home, blocked))
	if m := c.skipTo(protocol.TypeWarning); m.Text != msgNoNotice {
		t.Fatalf("warning %q", m.Text)
	}
	if err := os.WriteFile(filepath.Join(home, "more"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.start(request(home, blocked))
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: first})
	for {
		m := c.recv()
		if m.Type == protocol.TypeWarning {
			t.Fatalf("told again: %q", m.Text)
		}
		if m.Type == protocol.TypeExited {
			return
		}
	}
}

// Criteria 17 to 19: the end is told of a session not looked at, several as one,
// and it is turned off apart from "needs you".
func TestNoticeOfTheEnd(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	log := filepath.Join(home, "warned")
	dir := filepath.Join(home, "loja")
	mustMkdir(t, dir)
	const done = `printf '\033]7501;state=working\033\\'; while [ ! -e go ]; do sleep 0.05; done
printf '\033]7501;state=done\033\\'; sleep 0.05; printf '\033]7501;state=working\033\\'
printf '\033]7501;state=done\033\\'; cat`
	codex := filepath.Join(home, "codex")
	writeScript(t, codex, "#!/bin/sh\n"+done+"\n")
	open := func(argv ...string) string {
		m := request(dir, "")
		m.Argv = argv
		return c.start(m)
	}
	seen := open(codex)
	c.send(protocol.Msg{Type: protocol.TypeWatch, ID: protocol.WatchID, Text: seen})
	release := func() {
		if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The one looked at says nothing; the other, done twice in a row, warns once.
	open(codex)
	release()
	want := "--app-name=Palco|--|Palco|loja: terminou|\n"
	if got := readFile(t, log); got != want {
		t.Fatalf("warned %q", got)
	}
	// Looked away, three that exit at once are one warning.
	c.send(protocol.Msg{Type: protocol.TypeWatch, ID: protocol.WatchID})
	for range 3 {
		open("/bin/sh", "-c", "sleep 0.1")
	}
	want += "--app-name=Palco|--|Palco|3 sessões terminaram|\n"
	waitFor(t, "one warning for the three", func() bool { return strings.HasSuffix(readFile(t, log), "terminaram|\n") })
	if got := readFile(t, log); got != want {
		t.Errorf("warned %q", got)
	}
	// Turned off, the end says nothing and a wait still does.
	settings := filepath.Join(home, ".palco", "config.toml")
	if err := os.WriteFile(settings, []byte("avisar_ao_terminar = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	open("/bin/sh", "-c", "exit 0")
	open("/bin/sh", "-c", `sleep 1; printf '\033]7501;state=blocked\033\\'; cat`)
	want += "--app-name=Palco|--|Palco|loja: precisa de você|\n"
	waitFor(t, "the wait", func() bool { return strings.HasSuffix(readFile(t, log), "você|\n") })
	if got := readFile(t, log); got != want {
		t.Errorf("warned %q", got)
	}
}

// A program that goes back and forth does not warn each time, and the last wait
// is still told if it lasts.
func TestNoticeOfAFlappingSession(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	const flap = `b() { printf '\033]7501;state=blocked\033\\'; sleep 0.05; }
w() { printf '\033]7501;state=working\033\\'; sleep 0.05; }
b; w; b; w; b; w; b; cat`
	c.start(request(home, flap))
	log := filepath.Join(home, "warned")
	count := func() int { return strings.Count(readFile(t, log), "precisa de você") }
	waitFor(t, "the last wait", func() bool { return count() >= 2 })
	<-time.After(1500 * time.Millisecond) // more than another interval
	if got := count(); got != 2 {
		t.Errorf("%d warnings", got)
	}
}

// warnings is the log once nothing more is on its way.
func warnings(t *testing.T, log string) string {
	t.Helper()
	<-time.After(1200 * time.Millisecond) // more than the group and the retries of the test
	data, _ := os.ReadFile(log)
	return string(data)
}

func TestNoNoticeOfWhatTheOwnerCloses(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.start(request(home, "cat"))
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: id})
	c.skipTo(protocol.TypeExited)
	if got := warnings(t, filepath.Join(home, "warned")); got != "" {
		t.Errorf("warned %q", got)
	}
}

// A session that ends one answer after another warns once, also when they are
// too far apart to be told together.
func TestNoticeOfTheEndOncePerSession(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	codex := filepath.Join(home, "codex")
	writeScript(t, codex, `#!/bin/sh
s() { printf '\033]7501;state=%s\033\\' "$1"; }
s working; sleep 0.1; s done; sleep 0.8; s working; sleep 0.1; s done; : > twice; exec sleep 100
`)
	m := request(home, "")
	m.Argv = []string{codex}
	c.start(m)
	waitFor(t, "the second end", exists(filepath.Join(home, "twice")))
	if got := warnings(t, filepath.Join(home, "warned")); strings.Count(got, "terminou") != 1 {
		t.Errorf("warned %q", got)
	}
}

// A warning that fails is tried again, holding back no other; after a while it
// is given up and said.
func TestNoticeIsTriedAgain(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	// Fails while HOME/down exists.
	writeScript(t, filepath.Join(home, "notify"), `#!/bin/sh
for a; do last=$a; done
echo "$last" >> "$HOME/tried"
[ -e "$HOME/down" ] && exit 1
echo "$last" >> "$HOME/warned"
`)
	if err := os.WriteFile(filepath.Join(home, "down"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.start(request(home, `printf '\033]7501;state=blocked\033\\'; cat`))
	tried := filepath.Join(home, "tried")
	waitFor(t, "two tries", func() bool { return strings.Count(readFile(t, tried), "\n") >= 2 })
	if err := os.Remove(filepath.Join(home, "down")); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "warned")
	waitFor(t, "the warning", exists(log))
	if got := warnings(t, log); strings.Count(got, "\n") != 1 {
		t.Errorf("warned %q", got)
	}
	// Down for good: given up, and the screen hears it then only.
	if err := os.WriteFile(filepath.Join(home, "down"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.start(request(home, `printf '\033]7501;state=blocked\033\\'; cat`))
	if m := c.skipTo(protocol.TypeWarning); m.Text != msgNoNotice {
		t.Errorf("warning %q", m.Text)
	}
}

// What hangs while warning does not outlive the process.
func TestHungNoticeDiesWithTheProcess(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	writeScript(t, filepath.Join(home, "notify"), "#!/bin/sh\necho $$ > \"$HOME/hung.t\"; mv \"$HOME/hung.t\" \"$HOME/hung\"; sleep 100\n")
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.start(request(home, `printf '\033]7501;state=blocked\033\\'; cat`))
	readFile(t, filepath.Join(home, "hung"))
	start := time.Now()
	d.stop(t)
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("leaving took %v", took)
	}
	gone(t, filepath.Join(home, "hung"))
}

// hung makes every warning hang, and returns once one is on its way, of a session
// that then ends by itself after the given seconds.
func hung(t *testing.T, home string, c *screen, seconds string) {
	t.Helper()
	writeScript(t, filepath.Join(home, "notify"), "#!/bin/sh\n: > \"$HOME/hanging\"; sleep 100\n")
	c.start(request(home, `printf '\033]7501;state=blocked\033\\'; sleep `+seconds))
	waitFor(t, "the warning", exists(filepath.Join(home, "hanging")))
}

func leaves(t *testing.T, d *daemon, within time.Duration) {
	t.Helper()
	start := time.Now()
	if err := d.wait(t); err != nil || time.Since(start) > within {
		t.Errorf("left after %v: %v", time.Since(start), err)
	}
}

// --encerrar-tudo does not wait for a warning, so that the next palco starts a
// new process; an end that was still to be written is.
func TestEndAllLeavesAtOnce(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	if err := os.WriteFile(filepath.Join(home, "slowend"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	hung(t, home, c, "0.3")
	c.skipTo(protocol.TypeExited) // its end waits to be written
	if _, err := EndAll(); err != nil {
		t.Fatal(err)
	}
	leaves(t, d, 2*time.Second)
	if line := lastLine(t, filepath.Join(home, ".palco", "history.jsonl")); !strings.Contains(line, `"result":"ok"`) {
		t.Errorf("last line %s", line)
	}
}

// With nothing left and no window, a warning on its way is waited for a moment
// only.
func TestIdleProcessDoesNotWaitLong(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	hung(t, home, c, "0.3")
	_ = c.Close()
	leaves(t, d, 3*time.Second)
}

// The end is told soon, and the next warning of an end waits for groupEvery
// since the last one, with all that finished meanwhile.
func TestNoticeOfTheEndIsSpaced(t *testing.T) {
	if groupWait > 2*time.Second || groupEvery != 10*time.Second {
		t.Errorf("waits %v, then %v", groupWait, groupEvery)
	}
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	log := filepath.Join(home, "warned")
	count := func(n int) func() bool {
		return func() bool { data, _ := os.ReadFile(log); return strings.Count(string(data), "\n") >= n }
	}
	c.start(request(home, "exit 0"))
	waitFor(t, "the first", count(1))
	first := time.Now()
	c.start(request(home, "exit 0"))
	c.start(request(home, "exit 0"))
	waitFor(t, "the second", count(2))
	// The daemon of the test has 1.5 s.
	if gap := time.Since(first); gap < time.Second {
		t.Errorf("the next one came after %v", gap)
	}
	if got := warnings(t, log); !strings.Contains(got, "2 sessões terminaram") || strings.Count(got, "\n") != 2 {
		t.Errorf("warned %q", got)
	}
}

// A warning that failed is not sent once it no longer holds: here the session
// stopped waiting before the next try.
func TestStaleNoticeIsNotSentAgain(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	writeScript(t, filepath.Join(home, "notify"), `#!/bin/sh
case "$*" in *sentinel*) : > "$HOME/drained"; exit 0 ;; esac
echo >> "$HOME/tried"
[ -e "$HOME/up" ] || exit 1
echo sent >> "$HOME/warned"
`)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.start(request(home, `printf '\033]7501;state=blocked\033\\'; while [ ! -e go ]; do sleep 0.02; done
printf '\033]7501;state=working\033\\'; cat`))
	readFile(t, filepath.Join(home, "tried"))
	touch(t, filepath.Join(home, "go"))
	c.state(id, func(s protocol.SessionInfo) bool { return s.State == "working" })
	// An attempt decided while it waited may still be on its way. Warnings are
	// given one at a time and in order: once that of another session is given,
	// none is, and the ones to come see it working.
	sentinel := filepath.Join(home, "sentinel")
	mustMkdir(t, sentinel)
	c.start(request(sentinel, `printf '\033]7501;state=blocked\033\\'; cat`))
	waitFor(t, "the queue", exists(filepath.Join(home, "drained")))
	touch(t, filepath.Join(home, "up"))
	if got := warnings(t, filepath.Join(home, "warned")); got != "" {
		t.Errorf("warned %q", got)
	}
}

// R38: with "nada" nothing is said, neither of a wait nor of an end.
func TestNoticeNone(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	mustMkdir(t, filepath.Join(home, ".palco"))
	if err := os.WriteFile(filepath.Join(home, ".palco", "config.toml"), []byte("notificacao = \"nada\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.start(request(home, `printf '\033]7501;state=blocked\033\\'; : > blocked; cat`))
	c.start(request(home, "exit 0"))
	waitFor(t, "the wait", exists(filepath.Join(home, "blocked")))
	c.skipTo(protocol.TypeExited)
	if got := warnings(t, filepath.Join(home, "warned")); got != "" {
		t.Errorf("warned %q", got)
	}
}

// A session only shown is not looked at: the window says so, and until it does,
// as on the overview it opens on, or in a window that just took over, the end is
// told.
func TestNoticeOfASessionShownButNotWatched(t *testing.T) {
	home := newHome(t)
	fakeWarnings(t, home)
	spawn(t)
	waitSocket(t, home)
	first := connect(t)
	id := first.start(request(home, "while [ ! -e go ]; do sleep 0.02; done"))
	first.send(protocol.Msg{Type: protocol.TypeWatch, ID: protocol.WatchID, Text: id})
	c := connect(t) // takes over, as after a reconnection
	c.show(id)
	c.skipTo(protocol.TypeFrame)
	touch(t, filepath.Join(home, "go"))
	if got := warnings(t, filepath.Join(home, "warned")); !strings.Contains(got, "terminou") {
		t.Errorf("warned %q", got)
	}
}
