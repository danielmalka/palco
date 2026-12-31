package session

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/history"
	"github.com/danielmalka/palco/internal/protocol"
)

// Ended sessions opened again from the history: with and without the
// conversation, and never twice.
func TestReopenFromHistory(t *testing.T) {
	home := newHome(t)
	bin := t.TempDir()
	// A program named as Claude Code that writes what it was run with.
	got := filepath.Join(bin, "got")
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho \"$@\" >> "+got+"\nexec sleep 100\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	line := func(id, run, more string, at int) string {
		return `{"id":"` + id + `","cli":"Claude Code","project":"p","title":"t","started":` + strconv.Itoa(at) + `,"result":"ok"` +
			`,"dir":` + strconv.Quote(dir) + `,"run":` + strconv.Quote(run) + more + `}` + "\n"
	}
	claude := filepath.Join(bin, "claude")
	file := filepath.Join(home, ".palco", "history.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	data := line("twin", claude, `,"thread":"`+thread+`"`, 5) + line("talked", claude, `,"thread":"`+thread+`"`, 4) + line("silent", claude, "", 3) +
		line("edited", claude+" -x", "", 2) + line("gone", claude, "", 1) + strings.Replace(line("moved", claude, "", 1), strconv.Quote(dir), `"/nowhere/at/all"`, 1)
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	offered := func(want string) {
		c.history("", func(entries []protocol.HistoryEntry) bool {
			var all []string
			for _, e := range entries {
				if slices.Contains([]string{"talked", "silent", "edited"}, e.ID) {
					all = append(all, e.ID+"="+e.Reopen)
				}
			}
			return strings.Join(all, " ") == want
		})
	}
	offered("talked=resume silent=new edited=lost")

	ask := func(id, how string) protocol.Msg {
		return protocol.Msg{Type: protocol.TypeResume, ID: id, Reopen: how, Cols: 80, Rows: 24, Env: os.Environ()}
	}
	refused := func(id, how, why string) {
		t.Helper()
		c.send(ask(id, how))
		if m := c.skipTo(protocol.TypeError); m.ID != id || !strings.Contains(m.Text, why) {
			t.Fatalf("%s %s: %+v", id, how, m)
		}
	}
	refused("unknown", protocol.ReopenNew, "não está no histórico")
	refused("talked", "other", "inválido")
	refused("silent", protocol.ReopenResume, "não pode ser retomada")
	refused("edited", protocol.ReopenNew, "não foram gravados")
	refused("moved", protocol.ReopenNew, "a pasta não existe mais")

	ran := func(n int) string {
		var lines []string
		waitFor(t, "the program to run", func() bool {
			b, _ := os.ReadFile(got)
			lines = strings.Split(strings.TrimSpace(string(b)), "\n")
			return len(lines) == n && lines[n-1] != ""
		})
		return lines[n-1]
	}
	c.send(ask("talked", protocol.ReopenResume))
	c.send(ask("talked", protocol.ReopenResume)) // twice opens once
	opened := c.skipTo(protocol.TypeOpened)
	if opened.Text != "talked" {
		t.Errorf("opened %+v", opened)
	}
	if argv := ran(1); !strings.HasSuffix(argv, "--resume "+thread) {
		t.Errorf("ran %q", argv)
	}
	offered("talked=busy silent=new edited=lost")
	refused(opened.ID, protocol.ReopenNew, "ainda está aberta")
	refused("talked", protocol.ReopenResume, "já está aberta")
	// The same conversation in another entry of the history.
	refused("twin", protocol.ReopenResume, "já está aberta")

	c.send(ask("talked", protocol.ReopenNew))
	c.skipTo(protocol.TypeOpened)
	if argv := ran(2); strings.Contains(argv, "resume") || strings.Contains(argv, thread) {
		t.Errorf("a new one ran %q", argv)
	}
	// Opened from the history, nothing changed in the line it came from.
	if data := readFile(t, file); strings.Contains(data, `"resumed":true`) || strings.Contains(data, `"result":"interrompida"`) {
		t.Errorf("history:\n%s", data)
	}
}

// The ok to a folder holds for what was shown: changed since, it is asked again.
// Without a question before, it opens nothing.
func TestConfirmedFolderChanged(t *testing.T) {
	home := newHome(t)
	base := t.TempDir()
	linked := filepath.Join(base, "linked")
	for _, d := range []string{"a", "b"} {
		mustMkdir(t, filepath.Join(base, d))
	}
	point := func(to string) {
		_ = os.Remove(linked)
		if err := os.Symlink(filepath.Join(base, to), linked); err != nil {
			t.Fatal(err)
		}
	}
	point("a")
	file := filepath.Join(home, ".palco", "history.jsonl")
	mustMkdir(t, filepath.Dir(file))
	line := `{"id":"old","cli":"cat","project":"p","title":"t","started":1,"result":"ok","dir":` + strconv.Quote(linked) + `,"run":"cat"}` + "\n"
	if err := os.WriteFile(file, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	asked := func(confirmed bool, to string) {
		t.Helper()
		c.send(protocol.Msg{Type: protocol.TypeResume, ID: "old", Reopen: protocol.ReopenNew, Cols: 80, Rows: 24, Confirmed: confirmed})
		if m := c.skipTo(protocol.TypeError); m.Code != protocol.ConfirmFolder || !strings.HasSuffix(m.Text, filepath.Join(base, to)) {
			t.Fatalf("%+v", m)
		}
	}
	asked(true, "a")
	point("b")
	asked(true, "b")
	c.send(protocol.Msg{Type: protocol.TypeResume, ID: "old", Reopen: protocol.ReopenNew, Cols: 80, Rows: 24, Confirmed: true, Env: os.Environ()})
	c.skipTo(protocol.TypeOpened)
}

// The alias is read after the folder was checked, which may take long: a folder
// changed meanwhile opens nothing.
func TestFolderChangedWhileResolving(t *testing.T) {
	eachShell(t, func(t *testing.T, o aliasOwner) {
		home := newHome(t)
		linked := filepath.Join(o.dir, "linked")
		for _, d := range []string{"a", "b"} {
			mustMkdir(t, filepath.Join(o.dir, d))
		}
		if err := os.Symlink(filepath.Join(o.dir, "a"), linked); err != nil {
			t.Fatal(err)
		}
		real, err := filepath.EvalSymlinks(linked)
		if err != nil {
			t.Fatal(err)
		}
		o.start("rm '"+linked+"'; ln -s '"+filepath.Join(o.dir, "b")+"' '"+linked+"'", "alias cx=cat")
		file := filepath.Join(home, ".palco", "history.jsonl")
		mustMkdir(t, filepath.Dir(file))
		line := `{"id":"old","cli":"cat","project":"p","title":"t","started":1,"result":"ok","dir":` + strconv.Quote(linked) +
			`,"real":` + strconv.Quote(real) + `,"run":"cx"}` + "\n"
		if err := os.WriteFile(file, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		spawn(t)
		waitSocket(t, home)
		c := connect(t)
		c.send(protocol.Msg{Type: protocol.TypeResume, ID: "old", Reopen: protocol.ReopenNew, Cols: 80, Rows: 24, Env: o.open("cx").Env})
		if m := c.until(protocol.TypeError); !strings.Contains(m.Text, "mudou enquanto abria") {
			t.Fatalf("%+v", m)
		}
	})
}

// A long path goes to the screen with its end, which names the program.
func TestLongPathKeepsItsEnd(t *testing.T) {
	long := "/" + strings.Repeat("d/", maxFolder) + "claude"
	if got := clipStart(long, maxFolder); len(got) != maxFolder || !strings.HasSuffix(got, "/claude") {
		t.Errorf("%d bytes ending %q", len(got), got[len(got)-10:])
	}
	log, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(history.Entry{ID: "l", Started: 1, Dir: long, Run: long}); err != nil {
		t.Fatal(err)
	}
	e := (&server{history: log}).found("").History[0]
	if !strings.HasSuffix(e.Run, "/claude") || !strings.HasSuffix(e.Dir, "/claude") {
		t.Errorf("sent %q and %q", e.Run[len(e.Run)-10:], e.Dir[len(e.Dir)-10:])
	}
}
