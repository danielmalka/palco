package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeClaude records its arguments, then does what the statusline tests need.
func fakeClaude(t *testing.T, home, script string) string {
	t.Helper()
	path := filepath.Join(home, "claude")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$HOME/argv\"\n" + script + "\nprintf STARTED; exec sleep 100\n"
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// The whole way: palco passes its statusline for the session, the program runs
// it with what Claude Code writes, and the card and the header say it.
func TestModelAndContextEndToEnd(t *testing.T) {
	home := newHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "config"))
	settings := filepath.Join(home, "config", "settings.json")
	own := `{"statusLine":{"type":"command","command":"cat > \"$HOME/got\"; printf '\\033[32mmine\\033[0m\\nsecond'","padding":1}}`
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	input := `{"session_name":"Example topic","workspace":{"project_dir":"` + home + `"},` +
		`"model":{"display_name":"Example"},"context_window":{"context_window_size":200000,"used_percentage":34}}` + "\n"
	if err := os.WriteFile(filepath.Join(home, "input"), []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	// $2 is the value of --settings; its command is what Claude Code would run.
	claude := fakeClaude(t, home, `cmd=$(printf '%s' "$2" | sed 's/.*"command":"\([^"]*\)".*/\1/')
sh -c "$cmd" < "$HOME/input" > "$HOME/line"; echo $? > "$HOME/code"`)

	w := run(t, home, false, "--", claude, "--model", "x y")
	w.see("STARTED")
	for _, want := range []string{"Example", "Example topic", "ctx ███░░░░░ 34% 68k/200k", "ctx ███░░░░░ 34%"} {
		w.see(want)
	}
	argv := strings.Split(strings.TrimSuffix(read(t, home, "argv"), "\n"), "\n")
	if len(argv) != 4 || argv[0] != "--settings" || !strings.Contains(argv[1], `"padding":1`) ||
		argv[2] != "--model" || argv[3] != "x y" {
		t.Errorf("argv %q", argv)
	}
	if got := read(t, home, "got"); got != input {
		t.Errorf("the owner's statusline read %q", got)
	}
	if got := read(t, home, "line"); got != "\x1b[32mmine\x1b[0m\nsecond" {
		t.Errorf("the line is %q", got)
	}
	if got := read(t, home, "config/settings.json"); got != own {
		t.Errorf("settings changed to %q", got)
	}
	w.typed("\x1dq")
	w.exit(0)
}

func read(t *testing.T, home, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestOwnerStatuslineThatFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// A background process that takes the connection and never reads.
	if err := os.Mkdir(filepath.Join(home, ".palco"), 0o700); err != nil {
		t.Fatal(err)
	}
	hung, err := net.Listen("unix", filepath.Join(home, ".palco", "palco.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hung.Close() })
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("PALCO_SESSION", "id")
	t.Setenv("PALCO_CHAINED", "")
	limit := ownerLimit
	ownerLimit = 500 * time.Millisecond
	t.Cleanup(func() { ownerLimit = limit })
	for _, c := range []struct {
		name, command, out string
		code               int
	}{
		{"none", "", "", 0},
		// Larger than what the socket holds: the report gives up, the line goes on.
		{"huge name", `wc -c >/dev/null; echo ok`, "ok\n", 0},
		{"succeeds", `cat`, `{"model":{}}`, 0},
		{"fails", `echo partial; exit 3`, "partial\n", 3},
		{"missing", `/no/such/statusline`, "", 127},
		// The shell and what it started are both stopped.
		{"slow", `sleep 30; echo late`, "", 1},
		{"leaves a child", `sleep 30 & echo done`, "done\n", 0},
		{"names itself", `echo "$PALCO_CHAINED"`, "1\n", 0},
	} {
		settings := `{}`
		if c.command != "" {
			quoted, err := json.Marshal(c.command)
			if err != nil {
				t.Fatal(err)
			}
			settings = `{"statusLine":{"type":"command","command":` + string(quoted) + `}}`
		}
		if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PALCO_CHAINED", "")
		var out bytes.Buffer
		start := time.Now()
		input := `{"model":{}}`
		if c.name == "huge name" {
			input = `{"session_name":"` + strings.Repeat("n", 4<<20) + `"}`
		}
		code := statusline(nil, strings.NewReader(input), &out, io.Discard)
		if took := time.Since(start); code != c.code || out.String() != c.out || took > 5*time.Second {
			t.Errorf("%s: exit %d, %q, after %s", c.name, code, out.String(), took)
		}
	}
}
