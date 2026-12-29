package session

import (
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// tell sends a report as Report does, and waits until it was read, so that the
// next one, on another connection, is not taken first.
func tell(t *testing.T, m protocol.Msg) {
	t.Helper()
	nc := rawDial(t, os.Getenv("HOME"))
	defer func() { _ = nc.Close() }()
	m.Type = protocol.TypeReport
	if err := protocol.NewConn(nc).Send(m); err != nil {
		t.Fatal(err)
	}
	if err := nc.(*net.UnixConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	// The process closes once it has read to the end, with no reply.
	if reply, err := io.ReadAll(nc); err != nil || len(reply) != 0 {
		t.Fatalf("reply %q %v", reply, err)
	}
}

// files lists what Palco keeps.
func files(t *testing.T, home string) (names []string) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(home, ".palco"), func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			names = append(names, d.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestReport(t *testing.T) {
	home := newHome(t)
	if err := Report(protocol.Msg{ID: "x"}); err == nil {
		t.Error("a report was sent with no background process")
	}
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.claude(home, `printf '\033]0;\342\234\263 From the title\033\\'`)
	// The first line of the history comes a moment after the session is listed.
	waitFor(t, "the history", exists(filepath.Join(home, ".palco", "history.jsonl")))
	before := files(t, home)
	c.state(id, func(s protocol.SessionInfo) bool {
		return s.Topic == "From the title" && s.Window == 0 && s.Model == ""
	})

	// The session is not shown, and the window is neither replaced nor dropped.
	if err := Report(protocol.Msg{ID: id, Model: "Sonnet", Used: 68000, Window: 200000, Percent: 8, Topic: "From the statusline"}); err != nil {
		t.Fatal(err)
	}
	c.state(id, func(s protocol.SessionInfo) bool {
		return s.Model == "Sonnet" && s.Used == 68000 && s.Window == 200000 && s.Percent == 8 && s.Topic == "From the statusline"
	})

	// What is not one of the fields is not read.
	tell(t, protocol.Msg{ID: "unknown", Model: "other"})
	tell(t, protocol.Msg{ID: id, Background: true, Text: "typed", Argv: []string{"x"},
		Model: "\x1b[31mred\x1b[0m\u202e\n" + strings.Repeat("m", 1<<20), Topic: strings.Repeat("t", 1<<20),
		Used: 5, Window: 4})
	c.state(id, func(s protocol.SessionInfo) bool {
		return strings.HasPrefix(s.Model, "red??m") && len(s.Model) <= maxModel && len(s.Topic) == maxTopic &&
			s.Used == 0 && s.Window == 0 && !s.Background
	})
	for _, m := range []protocol.Msg{{Used: -1, Window: 10}, {Used: 1, Window: -1}, {Used: 1 << 60, Window: 1 << 62},
		{Used: 1, Window: 10, Percent: 101}, {Used: 1, Window: 10, Percent: -1}} {
		m.ID, m.Model = id, "a"
		tell(t, m)
		m.Model = "b"
		tell(t, m)
		c.state(id, func(s protocol.SessionInfo) bool { return s.Model == "b" && s.Used == 0 && s.Window == 0 })
	}

	// Lines that are not messages, or too large, end nothing.
	for _, line := range []string{"not json\n", `{"type":"report","id":"` + id + `","window":1e99}` + "\n",
		strings.Repeat("x", protocol.MaxMessage+2)} {
		nc := rawDial(t, home)
		_, _ = nc.Write([]byte(line))
		_ = nc.Close()
	}
	// Many from many connections, then a long run of them on one, whose order
	// holds.
	for range 200 {
		tell(t, protocol.Msg{ID: id, Model: "burst", Used: 1, Window: 2})
	}
	one := protocol.NewConn(rawDial(t, home))
	defer func() { _ = one.Close() }()
	for i := range 4000 {
		if err := one.Send(protocol.Msg{Type: protocol.TypeReport, ID: id, Model: "burst", Used: i % 3, Window: 2}); err != nil {
			t.Fatal(err)
		}
	}
	if err := one.Send(protocol.Msg{Type: protocol.TypeReport, ID: id, Model: "last"}); err != nil {
		t.Fatal(err)
	}
	c.state(id, func(s protocol.SessionInfo) bool { return s.Model == "last" })
	// A report with no topic gives it back to the title.
	tell(t, protocol.Msg{ID: id})
	c.state(id, func(s protocol.SessionInfo) bool { return s.Model == "" && s.Topic == "From the title" })
	if after := files(t, home); !slices.Equal(before, after) {
		t.Errorf("files %q, were %q", after, before)
	}
}

func TestExtrasOff(t *testing.T) {
	for name, c := range map[string]struct {
		config, warning string
		passed          bool
	}{
		"off":     {"dados_extras = false\n", "", false},
		"invalid": {"dados_extras =\n", "linha 1", true},
	} {
		t.Run(name, func(t *testing.T) {
			home := newHome(t)
			if err := os.MkdirAll(filepath.Join(home, ".palco"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, ".palco", "config.toml"), []byte(c.config), 0o600); err != nil {
				t.Fatal(err)
			}
			spawn(t)
			waitSocket(t, home)
			w := connect(t)
			script := filepath.Join(home, "claude")
			writeScript(t, script, "#!/bin/sh\necho \"$# $PALCO_SESSION\" > \"$HOME/got\"\nexec sleep 100\n")
			m := request(home, "")
			m.Argv = []string{script}
			m.Env = append(m.Env, "HOME="+home)
			w.send(m)
			id := w.until(protocol.TypeOpened).ID
			if c.warning != "" {
				if got := w.next(protocol.TypeError); got.ID != id || !strings.Contains(got.Text, c.warning) {
					t.Errorf("warned %+v", got)
				}
			}
			var got []byte
			waitFor(t, "the program", func() bool {
				got, _ = os.ReadFile(filepath.Join(home, "got"))
				return strings.HasSuffix(string(got), "\n")
			})
			want := "0 \n"
			if c.passed {
				want = "2 " + id + "\n"
			}
			if string(got) != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// A report that arrives while its session is still being opened is kept for it.
func TestReportWhileOpening(t *testing.T) {
	home := newHome(t)
	// The emulator, built after the program starts and before the session is
	// listed, waits for "release".
	touch(t, filepath.Join(home, "slow"))
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	script := filepath.Join(home, "claude")
	writeScript(t, script, "#!/bin/sh\necho \"$PALCO_SESSION\" > \"$HOME/id\"\nexec sleep 100\n")
	m := request(home, "")
	m.Argv = []string{script}
	m.Env = append(m.Env, "HOME="+home)
	c.send(m)
	var id []byte
	waitFor(t, "the program", func() bool {
		id, _ = os.ReadFile(filepath.Join(home, "id"))
		return strings.HasSuffix(string(id), "\n")
	})
	tell(t, protocol.Msg{ID: strings.TrimSpace(string(id)), Model: "early"})
	touch(t, filepath.Join(home, "release"))
	c.until(protocol.TypeOpened)
	c.state(strings.TrimSpace(string(id)), func(s protocol.SessionInfo) bool { return s.Model == "early" })
}

// An open that fails leaves nothing behind.
func TestFailedOpenKeepsNothing(t *testing.T) {
	old := NewEmulator
	t.Cleanup(func() { NewEmulator = old })
	NewEmulator = nil // building it fails, once the program has started
	home := t.TempDir()
	t.Setenv("HOME", home)
	srv := &server{sessions: map[string]*session{}}
	for _, argv := range [][]string{{"/no/such/program"}, {"/bin/sleep", "100"}} {
		m := request(home, "")
		m.Argv = argv
		if err := srv.open(nil, m, nil, nil); err == nil {
			t.Errorf("%q opened", argv)
		}
		if len(srv.early) != 0 || srv.starting != 0 {
			t.Errorf("%q: left %d, %d starting", argv, len(srv.early), srv.starting)
		}
	}
}
