package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/protocol"
)

// A CLI that leaves before the process is told to end is not recorded as ended:
// the computer is turning off.
func TestEndBeforeShutdownIsInterrupted(t *testing.T) {
	for _, code := range []string{"0", "143"} {
		t.Run(code, func(t *testing.T) {
			home := newHome(t)
			if err := os.WriteFile(filepath.Join(home, "slowend"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			d := spawn(t)
			waitSocket(t, home)
			c := connect(t)
			c.start(request(home, "exit "+code))
			c.skipTo("exited")
			d.stop(t)
			spawn(t)
			waitSocket(t, home)
			c = connect(t)
			c.history("", func(e []protocol.HistoryEntry) bool { return results(e) == "interrompida" })
		})
	}
}

const thread = "11111111-2222-4333-8444-555555555555"

// The whole way of a session of Claude Code opened by an alias: what is kept, the
// restart and the command line it is opened again with.
func TestResume(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		home := newHome(t)
		d := spawn(t)
		waitSocket(t, home)
		c := connect(t)
		o.program("claude")
		o.start("alias cx='claude --model SECRETMODEL'")
		m := o.open("cx", "SECRETARG")
		id := c.start(m)
		o.got()
		report := func(thread string, used int) {
			if err := Report(protocol.Msg{ID: id, Thread: thread, Used: used, Window: 100}); err != nil {
				t.Fatal(err)
			}
		}
		file := filepath.Join(home, ".palco", "history.jsonl")
		kept := func(want string) {
			waitFor(t, want+" in the history", func() bool { return strings.Contains(lastLine(t, file), want) })
		}
		report(thread, 0) // nothing answered yet
		report(thread, 10)
		kept(`"thread":"` + thread + `"`)
		// A conversation that changed and has no answer is not kept, nor the one
		// before it: then the new one.
		other := strings.Replace(thread, "1", "9", 1)
		report(other, 0)
		waitFor(t, "the thread dropped", func() bool { return !strings.Contains(lastLine(t, file), `"thread"`) })
		report(other, 10)
		kept(`"thread":"` + other + `"`)
		first := lastLine(t, file)
		for _, want := range []string{`"run":"cx"`, `"dir":"` + o.dir + `"`, `"gen":`} {
			if !strings.Contains(first, want) {
				t.Errorf("no %s in %s", want, first)
			}
		}
		if data := readFile(t, file); strings.Contains(data, "SECRET") {
			t.Errorf("arguments in the file:\n%s", data)
		}

		d.stop(t)
		d = spawn(t)
		waitSocket(t, home)
		c = connect(t)
		past := c.past()
		if len(past) != 1 || past[0].ID != id || !past[0].Resumable || past[0].CLI != "Claude Code" {
			t.Fatalf("past %+v", past)
		}
		if len(c.listed) != 0 {
			t.Errorf("opened on its own: %+v", c.listed)
		}
		// The alias is read again, and may say otherwise by now.
		if err := os.Remove(filepath.Join(o.dir, "got")); err != nil {
			t.Fatal(err)
		}
		o.start("alias cx='claude --verbose'")
		resume := protocol.Msg{Type: protocol.TypeResume, ID: id, Cols: 80, Rows: 24, Env: m.Env}
		c.send(resume)
		c.send(resume) // twice opens once
		opened := c.skipTo(protocol.TypeOpened)
		if opened.Text != id {
			t.Errorf("opened %+v", opened)
		}
		argv := o.got()
		if n := len(argv); n != 6 || argv[1] != "--settings" || argv[3] != "--verbose" || argv[4] != "--resume" || argv[5] != other {
			t.Errorf("ran %q", argv)
		}
		kept(`"resumed":true`)
		for _, m := range []protocol.Msg{resume, {Type: protocol.TypeResume, ID: opened.ID}} {
			c.send(m)
			if got := c.skipTo(protocol.TypeError); !strings.Contains(got.Text, "não está mais na lista") && got.ID != id {
				t.Errorf("error %+v", got)
			}
		}
		// Stopped again, what was opened again is what is listed, with its
		// conversation from the start.
		d.stop(t)
		spawn(t)
		waitSocket(t, home)
		if past := connect(t).past(); len(past) != 1 || past[0].ID != opened.ID || !past[0].Resumable {
			t.Errorf("past %+v", past)
		}
	})
}

// A folder or program that is gone is said, and the entry stays; what the file
// says is run only as an open would run it.
func TestResumeRefused(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	started := time.Now().UnixMilli()
	entry := func(id, dir, run, thread string, gen int) string {
		b, err := json.Marshal(history.Entry{ID: id, CLI: "Codex", Project: "p", Started: started, Dir: dir, Run: run, Thread: thread, Gen: int64(gen)})
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	marker := filepath.Join(home, "ran")
	writeScript(t, filepath.Join(home, "codex"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+marker+".t\"; mv \""+marker+".t\" \""+marker+"\"; exec sleep 100\n")
	codex := filepath.Join(home, "codex")
	lines := entry("older", home, codex, thread, 1) +
		entry("nodir", "/no/such/folder", codex, thread, 2) +
		entry("noprog", home, "no-such-program", thread, 2) +
		entry("badid", home, codex, "x; touch "+marker, 2) +
		entry("args", home, "/bin/sh -c id", thread, 3) +
		entry("relative", "tmp", codex, thread, 3) +
		`{"id":"old","cli":"Codex","started":1}` + "\n"
	if err := os.WriteFile(filepath.Join(home, ".palco", "history.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	var ids []string
	for _, p := range c.past() {
		ids = append(ids, p.ID)
		if p.ID == "badid" && p.Resumable {
			t.Error("a forged identifier counts")
		}
	}
	if got := strings.Join(ids, ","); got != "badid,nodir,noprog,older" {
		t.Fatalf("past %s", got)
	}
	open := func(id string) protocol.Msg {
		return protocol.Msg{Type: protocol.TypeResume, ID: id, Cols: 80, Rows: 24, Env: []string{"PATH=/usr/bin:/bin", "SHELL=/bin/sh"}}
	}
	for id, want := range map[string]string{"nodir": "a pasta não existe mais", "noprog": "no-such-program"} {
		c.send(open(id))
		if got := c.skipTo(protocol.TypeError); got.ID != id || !strings.Contains(got.Text, want) {
			t.Errorf("%s: %+v", id, got)
		}
	}
	// Without a conversation it opens a new one, with nothing added.
	c.send(open("badid"))
	c.skipTo(protocol.TypeOpened)
	if got := readFile(t, marker); strings.Contains(got, "resume") || strings.Contains(got, "touch") {
		t.Errorf("ran with %q", got)
	}
}

// Codex: the identifier is the one of the file of the conversation, once it has
// an answer, and it comes back as "resume <id>".
func TestResumeCodex(t *testing.T) {
	home := newHome(t)
	const id = "019a0000-0000-7000-8000-000000000001"
	ms, err := strconv.ParseInt("019a00000000", 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	day := filepath.Join(home, ".codex", "sessions", time.UnixMilli(ms).Format("2006/01/02"))
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	rollout := `{"type":"event_msg","payload":{"type":"token_count","info":{"model_context_window":100,"last_token_usage":{"total_tokens":10}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(day, "rollout-x-"+id+".jsonl"), []byte(rollout), 0o600); err != nil {
		t.Fatal(err)
	}
	codex := filepath.Join(home, "codex")
	writeScript(t, codex, "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$HOME/got.t\"; mv \"$HOME/got.t\" \"$HOME/got\"\n"+
		"printf '\\033]0;codex | "+id[:29]+"... | Topic\\007'; exec sleep 100\n")
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	m := request(home, "")
	m.Argv = []string{codex, "--", "SECRET"}
	m.Env = append(m.Env, "HOME="+home)
	first := c.start(m)
	file := filepath.Join(home, ".palco", "history.jsonl")
	waitFor(t, "the thread", func() bool { return strings.Contains(lastLine(t, file), `"thread":"`+id+`"`) })
	d.stop(t)
	spawn(t)
	waitSocket(t, home)
	c = connect(t)
	if err := os.Remove(filepath.Join(home, "got")); err != nil {
		t.Fatal(err)
	}
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: first, Cols: 80, Rows: 24, Env: m.Env})
	c.skipTo(protocol.TypeOpened)
	argv := strings.Split(strings.TrimSpace(readFile(t, filepath.Join(home, "got"))), "\n")
	if n := len(argv); n < 4 || argv[0] != "-c" || argv[n-2] != "resume" || argv[n-1] != id {
		t.Errorf("ran %q", argv)
	}
}

// past reads lists until one has the sessions of before the restart.
func (c *screen) past() []protocol.HistoryEntry {
	c.t.Helper()
	for {
		if m := c.skipTo(protocol.TypeSessions); len(m.Past) > 0 {
			return m.Past
		}
	}
}

func lastLine(t *testing.T, path string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(readFile(t, path)), "\n")
	return lines[len(lines)-1]
}

// A folder that is not the owner's, or that now leads elsewhere than when it was
// recorded, is opened only once confirmed.
func TestResumeDoubtfulFolder(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	mustMkdir(t, filepath.Join(home, "other"))
	if err := os.Symlink(filepath.Join(home, "other"), filepath.Join(home, "moved")); err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(home, "prog")
	writeScript(t, prog, "#!/bin/sh\nexec sleep 100\n")
	var lines []byte
	for id, dir := range map[string]string{"moved": filepath.Join(home, "moved"), "notmine": "/usr"} {
		b, err := json.Marshal(history.Entry{ID: id, CLI: "prog", Project: "p", Started: time.Now().UnixMilli(), Dir: dir, Run: prog, Gen: 1})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(append(lines, b...), '\n')
	}
	if err := os.WriteFile(filepath.Join(home, ".palco", "history.jsonl"), lines, 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.past()
	for id, dir := range map[string]string{"moved": filepath.Join(home, "moved"), "notmine": "/usr"} {
		open := protocol.Msg{Type: protocol.TypeResume, ID: id, Cols: 80, Rows: 24}
		c.send(open)
		for {
			m := c.recv()
			if m.Type == protocol.TypeOpened {
				t.Fatalf("%s opened without asking", id)
			}
			if m.Type == protocol.TypeError {
				if m.ID != id || !strings.Contains(m.Text, dir) {
					t.Fatalf("%s: %+v", id, m)
				}
				break
			}
		}
	}
}

// Confirmed, the folder is opened; one of the owner that is no link, such as one
// reached through a link when it was recorded, asks nothing.
func TestResumeConfirmed(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, "real"))
	linked := filepath.Join(home, "linked")
	if err := os.Symlink(filepath.Join(home, "real"), linked); err != nil {
		t.Fatal(err)
	}
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	first := c.start(request(linked, "cat"))
	d.stop(t)
	d = spawn(t)
	waitSocket(t, home)
	c = connect(t)
	if past := c.past(); len(past) != 1 || past[0].Dir != linked {
		t.Fatalf("past %+v", past)
	}
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: first, Cols: 80, Rows: 24})
	second := c.skipTo(protocol.TypeOpened).ID
	d.stop(t)
	if err := os.Remove(linked); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, linked); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c = connect(t)
	c.past()
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: second, Cols: 80, Rows: 24})
	// The link and where it leads now.
	if m := c.skipTo(protocol.TypeError); m.Code != protocol.ConfirmFolder || !strings.HasSuffix(m.Text, linked+" → "+home) {
		t.Fatalf("%+v", m)
	}
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: second, Cols: 80, Rows: 24, Confirmed: true})
	c.skipTo(protocol.TypeOpened)
}

// What was not opened again nor dismissed stays through the next restarts, the
// newest ones only.
func TestPastStaysUntilDismissed(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	var lines []byte
	add := func(id string, age time.Duration, gen int64) {
		b, err := json.Marshal(history.Entry{ID: id, CLI: "cat", Project: "p", Started: time.Now().Add(-age).UnixMilli(), Dir: home, Run: "cat", Gen: gen})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(append(lines, b...), '\n')
	}
	add("a", time.Hour, 1)
	add("b", 2*time.Hour, 1)
	add("c", 3*time.Hour, 2)
	for i := range 25 {
		add("z"+strconv.Itoa(100+i), 48*time.Hour+time.Duration(i)*time.Minute, 2)
	}
	if err := os.WriteFile(filepath.Join(home, ".palco", "history.jsonl"), lines, 0o600); err != nil {
		t.Fatal(err)
	}
	ids := func(past []protocol.HistoryEntry) string {
		var all []string
		for _, p := range past {
			all = append(all, p.ID)
		}
		return strings.Join(all, ",")
	}
	d := spawn(t)
	waitSocket(t, home)
	c := connect(t)
	past := c.past()
	if len(past) != 20 || !strings.HasPrefix(ids(past), "a,b,c,z100,") {
		t.Fatalf("past %s", ids(past))
	}
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: "a", Cols: 80, Rows: 24, Env: []string{"PATH=/usr/bin:/bin"}})
	c.skipTo(protocol.TypeOpened)
	c.send(protocol.Msg{Type: protocol.TypeClose, ID: "b"}) // dismissed
	// The history says it: a list may have come before what it tells was written.
	written := func(id, what string) bool {
		for line := range strings.SplitSeq(readFile(t, filepath.Join(home, ".palco", "history.jsonl")), "\n") {
			if strings.Contains(line, `"id":"`+id+`"`) && strings.Contains(line, what) {
				return true
			}
		}
		return false
	}
	waitFor(t, "a resumed and b ended", func() bool {
		return written("a", `"resumed":true`) && written("b", `"result":"encerrada"`)
	})
	d.stop(t)
	spawn(t)
	waitSocket(t, home)
	got := ids(connect(t).past())
	// The one opened again is listed by its new session, newest of all.
	if strings.Contains(","+got+",", ",a,") || strings.Contains(got, ",b,") || !strings.Contains(got, ",c,z100,") {
		t.Errorf("past %s", got)
	}
}

// A conversation the CLI refuses at once comes back to the list.
func TestRefusedResumeComesBack(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	claude := filepath.Join(home, "claude")
	writeScript(t, claude, "#!/bin/sh\necho 'No conversation found'; exit 1\n")
	b, err := json.Marshal(history.Entry{ID: "old", CLI: "Claude Code", Project: "p", Started: time.Now().UnixMilli(), Dir: home, Run: claude, Thread: thread, Gen: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".palco", "history.jsonl"), append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.past()
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: "old", Cols: 80, Rows: 24})
	c.skipTo(protocol.TypeExited)
	if past := c.past(); past[0].ID != "old" || !past[0].Resumable {
		t.Errorf("past %+v", past)
	}
	waitFor(t, "the entry back on disk", func() bool {
		line := lastLine(t, filepath.Join(home, ".palco", "history.jsonl"))
		return strings.Contains(line, `"id":"old"`) && !strings.Contains(line, `"resumed"`)
	})
}

// A session open for weeks is listed like any other.
func TestPastOfAnOldSession(t *testing.T) {
	home := newHome(t)
	mustMkdir(t, filepath.Join(home, ".palco"))
	b, err := json.Marshal(history.Entry{ID: "weeks", CLI: "cat", Project: "p", Started: time.Now().Add(-40 * 24 * time.Hour).UnixMilli(), Dir: home, Run: "cat", Gen: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".palco", "history.jsonl"), append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	c.send(protocol.Msg{Type: protocol.TypeHello, Protocol: protocol.Version})
	for range 2 { // the reply, and the one the past comes in
		if m := c.skipTo(protocol.TypeSessions); len(m.Past) == 1 && m.Past[0].ID == "weeks" {
			return
		}
	}
	t.Error("not listed")
}
