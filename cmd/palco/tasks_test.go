package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const thread = "01a2bc85-9200-7000-8000-000000000001"

func script(t *testing.T, home, name, body string) string {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\nprintf STARTED; exec sleep 100\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func save(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The whole way of Codex: palco passes its options, Codex sets the title and
// says its state, and the card says what the session file does. The notify of
// the owner is left alone.
func TestCodexEndToEnd(t *testing.T) {
	home := newHome(t)
	t.Setenv("CODEX_HOME", filepath.Join(home, "cx"))
	own := `notify = ["sh", "-c", "touch \"$HOME/ran\"", "x"]` + "\n"
	save(t, filepath.Join(home, "cx", "config.toml"), own)
	rollout := filepath.Join(home, "cx", "sessions", "2026", "12", "28", "rollout-x-"+thread+".jsonl")
	save(t, rollout, `{"type":"turn_context","payload":{"model":"example-model"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"model_context_window":200000,"last_token_usage":{"total_tokens":68000}}}}
{"type":"response_item","payload":{"type":"function_call","name":"update_plan","arguments":"{\"plan\":[{\"step\":\"alpha\",\"status\":\"completed\"},{\"step\":\"beta\",\"status\":\"pending\"}]}"}}
`)
	codex := script(t, home, "codex", `printf '%s\n' "$@" > "$HOME/argv"
printf '\033]0;codex | `+thread[:29]+`... | Example topic | Tasks 1/2\007'
printf '\033]7501;state=done:app=codex\033\\'`)

	w := run(t, home, false, "--", codex, "--model", "x y")
	for _, want := range []string{"STARTED", "Example topic", "example-model", "34% 68k/200k", "1/2"} {
		w.see(want)
	}
	argv := strings.Split(strings.TrimSuffix(read(t, home, "argv"), "\n"), "\n")
	if len(argv) != 6 || argv[4] != "--model" || argv[5] != "x y" || strings.Contains(strings.Join(argv, " "), "notify") {
		t.Errorf("argv %q", argv)
	}
	s := liveSessions(t)
	w = run(t, home, false)
	w.see("✓ alpha")
	w.see("○ beta")
	if len(s) != 1 || s[0].Total != 2 || len(s[0].Tasks) != 2 {
		t.Errorf("listed %+v", s)
	}
	if got := read(t, home, "cx/config.toml"); got != own {
		t.Errorf("settings changed to %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, "ran")); err == nil {
		t.Error("palco ran the notify of the owner")
	}
	w.typed("\x1dq")
	w.exit(0)
}

// The conversation that only the title tells is read, with no list of tasks and
// with the notify of the command line.
func TestCodexReadByState(t *testing.T) {
	home := newHome(t)
	t.Setenv("CODEX_HOME", filepath.Join(home, "cx"))
	save(t, filepath.Join(home, "cx", "sessions", "2026", "12", "28", "rollout-x-"+thread+".jsonl"),
		`{"type":"turn_context","payload":{"model":"example-model"}}`)
	// The state comes first, and the title with the conversation after it.
	codex := script(t, home, "codex", `printf '\033]7501;state=idle:app=codex\033\\'; sleep 1
printf '\033]0;codex | `+thread[:29]+`... | Example topic\007'`)
	w := run(t, home, false, "--", codex, "-c", "notify=[]")
	w.see("example-model")
	w.typed("\x1dq")
	w.exit(0)
}

// The hook Palco gives to Claude Code tells the tasks, says nothing and exits 0.
func TestClaudeTasksEndToEnd(t *testing.T) {
	home := newHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "config"))
	create := `{"session_id":"s","tool_name":"TaskCreate","tool_input":{"subject":"alpha"},"tool_response":{"task":{"id":"1","subject":"alpha"}}}`
	done := `{"session_id":"s","tool_name":"TaskUpdate","tool_input":{"taskId":"1","status":"completed"},"tool_response":{"success":true}}`
	claude := script(t, home, "claude", `cmd=$(printf '%s' "$2" | sed 's/.*"command":"\([^"]*hook\)".*/\1/')
for input in '`+create+`' '`+done+`'; do printf '%s' "$input" | sh -c "$cmd" >> "$HOME/said" 2>&1; echo $? >> "$HOME/codes"; done
printf '%s' "$CLAUDE_CODE_ENABLE_TODO_TOOLS" > "$HOME/todo"`)

	w := run(t, home, false, "--", claude)
	w.see("STARTED")
	w.see("1/1")
	if got := read(t, home, "codes") + read(t, home, "said") + read(t, home, "todo"); got != "0\n0\n1" {
		t.Errorf("codes, output and variable %q", got)
	}
	w.typed("\x1dq")
	w.exit(0)
}

// Without the background process, or with input of another form, the hook still
// says nothing and exits 0.
func TestHookNeverFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PALCO_SESSION", "s")
	for _, input := range []string{"", "{", `{"tool_name":"TaskCreate"}`, strings.Repeat("x", 2*maxHook)} {
		if code := hook(strings.NewReader(input)); code != 0 {
			t.Errorf("hook: %d", code)
		}
	}
}
