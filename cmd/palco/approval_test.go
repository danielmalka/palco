package main

import (
	"bytes"
	"encoding/base64"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The hook says nothing and exits 0, whatever it gets and with no background
// process to tell, and soon: its output could answer the question.
func TestPermissionHookSaysNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PALCO_SESSION", "s")
	save(t, filepath.Join(home, "t.jsonl"), "{}")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, errs := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = write, write
	defer func() { os.Stdout, os.Stderr = out, errs }()
	start := time.Now()
	for _, input := range []string{
		"", "{", `{"hook_event_name":"PermissionRequest"}`,
		`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"},"transcript_path":"` + home + `/t.jsonl"}`,
		`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"},"transcript_path":"` + home + `"}`,
		`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"},"transcript_path":"/nowhere"}`,
		`{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}`,
	} {
		if code := hook(strings.NewReader(input)); code != 0 {
			t.Errorf("%q: %d", input, code)
		}
	}
	took := time.Since(start)
	_ = write.Close()
	var said bytes.Buffer
	_, _ = said.ReadFrom(read)
	if said.Len() > 0 || took > 500*time.Millisecond {
		t.Errorf("said %q in %v", said.String(), took)
	}
}

// The whole way of an approval of Claude Code: the hook tells the request, the
// overview opens it, Enter goes to the session and nothing typed reaches the
// program, and nothing of it is written anywhere.
func TestApprovalEndToEnd(t *testing.T) {
	home := newHome(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "config"))
	transcript := filepath.Join(home, "config", "t.jsonl")
	save(t, transcript, `{"type":"assistant","message":{"content":[{"type":"text","text":"PHRASEMARK vou criar o arquivo."}]}}`+"\n")
	asked := `{"hook_event_name":"PermissionRequest","session_id":"s","cwd":"/tmp/example","transcript_path":"` + transcript +
		`","tool_name":"Bash","tool_input":{"command":"touch COMMANDMARK.txt"}}`
	note := base64.StdEncoding.EncodeToString([]byte("Bash: touch"))
	claude := filepath.Join(home, "claude")
	// It asks, and records every byte it is given.
	if err := os.WriteFile(claude, []byte(`#!/bin/sh
cmd=$(printf '%s' "$2" | sed 's/.*"command":"\([^"]*hook\)".*/\1/')
printf '%s' '`+asked+`' | sh -c "$cmd" >> "$HOME/said" 2>&1; echo $? >> "$HOME/codes"
printf '\033]7501;state=blocked:msg=`+note+`\033\\'
printf STARTED; stty raw -echo; exec cat >> "$HOME/got"
`), 0o700); err != nil {
		t.Fatal(err)
	}

	w := run(t, home, false, "--", claude)
	w.see("STARTED")
	if got := read(t, home, "codes") + read(t, home, "said"); got != "0\n" {
		t.Fatalf("code and output %q", got)
	}
	w.typed("\x1dg")
	w.see("PRECISA DE VOCÊ (1)")
	w.typed("\r")
	for _, want := range []string{"quer rodar um comando", "COMMANDMARK.txt", "PHRASEMARK", "aprova-se na sessão"} {
		w.see(want)
	}
	// Nothing on this screen reaches the program.
	w.typed("y1n \t")
	w.typed("\x1b[200~pasted\r\x1b[201~")
	w.typed("\x1b[<0;60;10M\x1b[<0;60;10m")
	time.Sleep(1200 * time.Millisecond) // past the wait for repeats of the Enter
	w.typed("\r\r")                     // the second one is at once: still not the program's
	w.see("STARTED")
	time.Sleep(600 * time.Millisecond)
	w.typed("z")
	waitFor(t, "the program to be typed to", func() bool {
		got, _ := os.ReadFile(filepath.Join(home, "got"))
		return bytes.Contains(got, []byte("z"))
	})
	if got := read(t, home, "got"); got != "z" {
		t.Errorf("the program got %q", got)
	}
	w.typed("\x1dq")
	w.exit(0)

	err := filepath.WalkDir(filepath.Join(home, ".palco"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if bytes.Contains(data, []byte("COMMANDMARK")) || bytes.Contains(data, []byte("PHRASEMARK")) {
			t.Errorf("%s keeps the request", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The whole way of an approval of Codex: the pending call of the file of the
// conversation is shown, and leaves once it has an answer.
func TestCodexApprovalEndToEnd(t *testing.T) {
	home := newHome(t)
	t.Setenv("CODEX_HOME", filepath.Join(home, "cx"))
	rollout := filepath.Join(home, "cx", "sessions", "2026", "12", "28", "rollout-x-"+thread+".jsonl")
	lines := `{"type":"turn_context","payload":{"model":"example-model"}}
{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"Example sentence."}]}}
{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"const r = await tools.exec_command({cmd:\"touch COMMANDMARK.txt\",\"workdir\":\"/tmp/example\",\"sandbox_permissions\":\"require_escalated\",\"justification\":\"JUSTMARK create the file?\"}); text(r.output);\n"}}
`
	save(t, rollout, lines)
	codex := script(t, home, "codex", `printf '\033]0;codex | `+thread[:29]+`... | Example topic\007'
sleep 0.3; printf '\033]7501;state=blocked:app=codex\033\\'`)

	w := run(t, home, false, "--", codex)
	w.see("STARTED")
	w.typed("\x1dg")
	w.see("PRECISA DE VOCÊ (1)")
	waitFor(t, "the request to be read", func() bool {
		s := liveSessions(t)
		return len(s) == 1 && s[0].Requests == 1
	})
	// liveSessions took the screen over: another window.
	w = run(t, home, false)
	w.see("PRECISA DE VOCÊ (1)")
	w.typed("\r")
	for _, want := range []string{"quer rodar um comando", "COMMANDMARK.txt", "JUSTMARK", "na pasta /tmp/example"} {
		w.see(want)
	}
	time.Sleep(time.Second) // past the second reading that follows the first
	// Answered: seen when the screen is opened again.
	save(t, rollout, lines+`{"type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c1","output":"ok"}}`+"\n")
	w.typed("\x1b")
	w.see("PRECISA DE VOCÊ (1)")
	time.Sleep(1200 * time.Millisecond)
	w.typed("\r")
	w.see("pedido já respondido")
	w.typed("\x1dq")
	w.exit(0)
}
