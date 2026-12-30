package session

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
)

var aliasShells = map[string]string{"zsh": ".zshrc", "bash": ".bashrc"}

// eachShell runs f with every shell whose aliases are read. The owner of the
// test is a folder with its own start file and programs.
func eachShell(t *testing.T, f func(t *testing.T, o aliasOwner)) {
	for name, rc := range aliasShells {
		t.Run(name, func(t *testing.T) {
			shell, err := exec.LookPath(name)
			if err != nil {
				t.Skip(err)
			}
			o := aliasOwner{t: t, dir: t.TempDir(), shell: shell, rc: rc}
			mustMkdir(t, filepath.Join(o.dir, "bin"))
			f(t, o)
		})
	}
}

type aliasOwner struct {
	t              *testing.T
	dir, shell, rc string
}

func (o aliasOwner) start(lines ...string) {
	o.t.Helper()
	writeScript(o.t, filepath.Join(o.dir, o.rc), strings.Join(lines, "\n")+"\n")
}

// program writes a program that says how it was called and stays.
func (o aliasOwner) program(name string) {
	o.t.Helper()
	writeScript(o.t, filepath.Join(o.dir, "bin", name),
		"#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > '"+o.dir+"/got.t'\nmv '"+o.dir+"/got.t' '"+o.dir+"/got'\nexec sleep 100\n")
}

func (o aliasOwner) open(argv ...string) protocol.Msg {
	m := request(o.dir, "")
	m.Argv = argv
	m.Env = []string{"PATH=" + o.dir + "/bin:/usr/bin:/bin", "HOME=" + o.dir, "ZDOTDIR=" + o.dir, "SHELL=" + o.shell}
	return m
}

func (o aliasOwner) got() []string {
	o.t.Helper()
	return strings.Split(strings.TrimSuffix(readFile(o.t, filepath.Join(o.dir, "got")), "\n"), "\n")
}

func (o aliasOwner) has(name string) bool { return exists(filepath.Join(o.dir, name))() }

func aliasScreen(t *testing.T) (*screen, string) {
	t.Helper()
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	return connect(t), home
}

func refused(t *testing.T, c *screen, m protocol.Msg, want ...string) {
	t.Helper()
	c.send(m)
	got := c.until(protocol.TypeError)
	for _, w := range want {
		if got.ID != "" || !strings.Contains(got.Text, w) {
			t.Errorf("%q: refused with %q, want %q", m.Argv, got.Text, w)
		}
	}
}

// Criteria 1 and 2.
func TestAliasOpensWhatItSays(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("claude")
		o.start(`alias my-claude="claude --one 'two words' ~/x"`)
		c.send(o.open("my-claude", "extra", "$HOME;"))
		id := c.until(protocol.TypeOpened).ID
		list := c.until(protocol.TypeSessions).Sessions
		if len(list) != 1 || list[0].ID != id || list[0].Program != "claude" {
			t.Errorf("listed %+v", list)
		}
		got := o.got()
		// The options of a session opened directly come first.
		if len(got) != 8 || got[1] != "--settings" || !strings.Contains(got[2], "statusline") {
			t.Fatalf("called as %q", got)
		}
		if want := "--one|two words|" + o.dir + "/x|extra|$HOME;"; strings.Join(got[3:], "|") != want {
			t.Errorf("args %q, want %q", got[3:], want)
		}
	})
}

// Criterion 4.
func TestAliasOfAliasHasNoLoop(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("tool")
		o.start(`alias a='b --a'`, `alias b='tool --b'`, `alias tool='tool --self'`,
			`alias x='y'`, `alias y='x'`)
		c.open(o.open("a", "--z"))
		if got := strings.Join(o.got()[1:], " "); got != "--self --b --a --z" {
			t.Errorf("args %q", got)
		}
		refused(t, c, o.open("x"), `"x"`, "não está no PATH")
	})
}

// Criterion 3.
func TestProgramInPathIsNotAsked(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("tool")
		o.start(`: > "`+o.dir+`/asked"`, `alias tool='tool --aliased'`)
		c.open(o.open("tool"))
		if got := o.got(); len(got) != 1 || o.has("asked") {
			t.Errorf("called as %q, asked %v", got, o.has("asked"))
		}
	})
}

// Criteria 5 and 8.
func TestAliasRefusals(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("tool")
		o.start(`alias both='tool; tool'`, `alias env='A=1 tool'`, `alias inner='both -x'`,
			`alias gone='no-such-program'`, `fn() { tool; }`)
		refused(t, c, o.open("both"), "recursos do shell", "sessão de shell")
		refused(t, c, o.open("inner"), "recursos do shell")
		refused(t, c, o.open("gone"), `"no-such-program"`, "não está no PATH")
		refused(t, c, o.open("fn"), "não encontrado", "funções do shell só rodam numa sessão de shell")
		m := o.open("both")
		m.Env[len(m.Env)-1] = "SHELL=/bin/sh"
		refused(t, c, m, "não encontrado", "zsh e do bash")
		if o.has("got") {
			t.Error("something ran")
		}
	})
}

// Criterion 6.
func TestAliasNameIsNeverCode(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.start(`alias ok='true'`)
		for _, name := range []string{
			"a;touch pwned", "$(touch pwned)", "`touch pwned`", "x]};touch pwned;#", "a[$(touch pwned)]",
			"@", "*", "-x", "two words", "'", `\`,
		} {
			refused(t, c, o.open(name), "não encontrado")
		}
		if o.has("pwned") {
			t.Error("the name ran")
		}
	})
}

// Criterion 7.
func TestAliasWithAHostileStartFile(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("tool")
		alias := `alias t='tool'`
		pid := filepath.Join(o.dir, "pid")
		for name, lines := range map[string][]string{
			"noise":    {`echo hello; echo oops >&2; printf 'x\0y'`, alias},
			"reads":    {`read line`, `read line </dev/tty`, alias},
			"leftover": {`sleep 100 & echo $! > "` + pid + `"`, alias},
		} {
			o.start(lines...)
			_ = os.Remove(filepath.Join(o.dir, "got"))
			began := time.Now()
			c.send(o.open("t"))
			c.until(protocol.TypeOpened)
			o.got()
			if d := time.Since(began); d > 2*time.Second {
				t.Errorf("%s: took %v", name, d)
			}
		}
		dead := func() {
			n := strings.TrimSpace(readFile(t, pid))
			waitFor(t, "process "+n+" to end", func() bool {
				stat, err := os.ReadFile("/proc/" + n + "/stat")
				return err != nil || strings.Contains(string(stat), ") Z ")
			})
			_ = os.Remove(pid)
		}
		dead()
		for name, c2 := range map[string]struct{ line, want string }{
			"slow":  {`echo $$ > "` + pid + `"; sleep 100`, "não respondeu"},
			"exits": {`exit 3`, "falhou ao iniciar"},
			"flood": {`echo $$ > "` + pid + `"; while :; do echo y; done`, "não respondeu"},
		} {
			o.start(c2.line, alias)
			began := time.Now()
			m := o.open("t")
			c.send(m)
			got := c.until(protocol.TypeError)
			if d := time.Since(began); d > 13*time.Second || !strings.Contains(got.Text, c2.want) {
				t.Errorf("%s: %v, %q", name, d, got.Text)
			}
			if name != "exits" {
				dead()
			}
		}
	})
}

// Criterion 9.
func TestAliasHoldsNothingAndIsNotKept(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, home := aliasScreen(t)
		o.program("tool")
		o.start(`sleep 1`, `alias t='tool --SECRET'`)
		id := c.open(request(home, "cat"))
		c.show(id)
		began := time.Now()
		c.send(o.open("t"))
		c.send(protocol.Msg{Type: protocol.TypePaste, ID: id, Text: "typed\n"})
		c.frame(contains("typed"))
		if d := time.Since(began); d > 700*time.Millisecond {
			t.Errorf("the screen waited %v", d)
		}
		c.until(protocol.TypeOpened)
		o.got()
		err := filepath.WalkDir(filepath.Join(home, ".palco"), func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			data, err := os.ReadFile(path)
			if strings.Contains(string(data), "SECRET") {
				t.Error("kept in " + path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// started waits for the shell to have written its pid, with room for a busy
// machine.
func started(t *testing.T, pid string) {
	t.Helper()
	for end := time.Now().Add(time.Minute); !exists(pid)() && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond) // poll interval
	}
	readFile(t, pid)
}

// Criteria 7 and 9: the background process does not wait for the shell to
// leave, and it does not stay because of an alias that did not open.
func TestAliasAndLeaving(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		home := newHome(t)
		mark("patient")
		pid := filepath.Join(o.dir, "pid")
		o.start(`echo $$ > "` + pid + `"; sleep 100`)
		d := spawn(t)
		waitSocket(t, home)
		c := connect(t)
		c.send(o.open("t"))
		started(t, pid)
		began := time.Now()
		if err := d.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := d.wait(t); err != nil {
			t.Fatal(err)
		}
		// Well under the time the shell is given, a minute in this process: it was
		// not waited for.
		if took := time.Since(began); took > aliasWithin-time.Second {
			t.Errorf("left after %v", took)
		}
		gone(t, pid)

		_ = os.Remove(pid)
		// The next one gives the shell the usual time, so that it leaves soon.
		_ = os.Remove(filepath.Join(home, "patient"))
		c = connect(t) // starts a process, which leaves once nothing holds it
		c.send(o.open("t"))
		readFile(t, pid)
		_ = c.Close() // newHome waits for it to leave
	})
}

// A shell that takes some seconds to start, as one with many plugins, is waited
// for.
func TestAliasOfASlowShell(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		c, _ := aliasScreen(t)
		o.program("tool")
		o.start(`sleep 4`, `alias slow-tool='tool'`)
		c.send(o.open("slow-tool"))
		c.until(protocol.TypeOpened)
		waitFor(t, "the program", func() bool { return o.has("got") })
	})
}

// Ending every session, or cancelling, drops an open that waits for the shell:
// the shell ends at once and nothing opens afterwards.
// Nothing here is timed: the shell would take longer to answer than any wait of
// the test, so what ends it is the cancel.
func TestAliasCancelled(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		home := newHome(t)
		mark("patient")
		pid := filepath.Join(o.dir, "pid")
		o.program("tool")
		o.start(`echo $$ > "`+pid+`"; sleep 100`, `alias t='tool'`)
		d := spawn(t)
		waitSocket(t, home)
		c := connect(t)
		c.send(o.open("t"))
		started(t, pid)
		c.send(protocol.Msg{Type: protocol.TypeCancel})
		c.until(protocol.TypeCancel) // confirmed at once; the open answers after
		if got := c.until(protocol.TypeError); got.ID != "" || got.Text != protocol.Cancelled {
			t.Errorf("answered %+v", got)
		}
		gone(t, pid)

		_ = os.Remove(pid)
		c.send(o.open("t"))
		started(t, pid)
		if n, err := EndAll(); n != 0 || err != nil {
			t.Errorf("ended %d: %v", n, err)
		}
		if err := d.wait(t); err != nil {
			t.Fatal(err)
		}
		gone(t, pid)
		if o.has("got") {
			t.Error("the program opened")
		}
	})
}
