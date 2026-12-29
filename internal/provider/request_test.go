package provider

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const bashAsk = `{"hook_event_name":"PermissionRequest","session_id":"s","transcript_path":"/tmp/t.jsonl","cwd":"/tmp/example","tool_name":"Bash","tool_input":{"command":"touch example.txt","description":"Create example file"}}`
const editAsk = `{"hook_event_name":"PermissionRequest","session_id":"s","cwd":"/tmp/example","tool_name":"Edit","tool_input":{"file_path":"/tmp/example/a.md","old_string":"line one\n","new_string":"line one\nline two\n","replace_all":false}}`

func TestParseRequestHook(t *testing.T) {
	r, ok := ParseRequestHook([]byte(bashAsk))
	if !ok || r.Kind != "command" || r.Command != "touch example.txt" || r.Summary != "Create example file" || r.Dir != "/tmp/example" || r.Key == "" {
		t.Fatalf("bash: %v %+v", ok, r)
	}
	r, ok = ParseRequestHook([]byte(editAsk))
	if !ok || r.Kind != "edit" || len(r.Files) != 1 || r.Summary != "" {
		t.Fatalf("edit: %v %+v", ok, r)
	}
	f := r.Files[0]
	if f.Path != "/tmp/example/a.md" || !slices.Equal(f.Lines, []string{"+line two"}) || f.Added != 1 || f.Removed != 0 || f.RemovedUnknown || f.All {
		t.Fatalf("edit file: %+v", f)
	}
	r, _ = ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Edit","tool_input":{"file_path":"/a","old_string":"a\nb\nc","new_string":"a\nB\nc","replace_all":true}}`))
	if f := r.Files[0]; !slices.Equal(f.Lines, []string{"-b", "+B"}) || f.Added != 1 || f.Removed != 1 || !f.All {
		t.Fatalf("replace: %+v", f)
	}
	r, _ = ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Write","tool_input":{"file_path":"/a","content":"x\ny\n"}}`))
	if f := r.Files[0]; !slices.Equal(f.Lines, []string{"+x", "+y"}) || f.Added != 2 || !f.RemovedUnknown {
		t.Fatalf("write: %+v", f)
	}
	r, ok = ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"WebFetch","tool_input":{"url":"x"},"transcript_path":"/t"}`))
	if !ok || r.Kind != "other" || r.Tool != "WebFetch" || r.Command != "" || r.Files != nil {
		t.Fatalf("other: %v %+v", ok, r)
	}
	// A tool that is known with an input of another form shows no data.
	r, ok = ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":7}}`))
	if !ok || r.Kind != "other" || r.Command != "" {
		t.Fatalf("odd bash: %v %+v", ok, r)
	}
	// In a subagent the transcript is of the main agent.
	r, _ = ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","agent_id":"a","transcript_path":"/t","tool_name":"Bash","tool_input":{"command":"ls"}}`))
	if r.Transcript != "" {
		t.Fatalf("subagent transcript: %q", r.Transcript)
	}
	for _, bad := range []string{"", "{", "[]", `{"hook_event_name":"PostToolUse","tool_name":"Bash"}`, `{"hook_event_name":"PermissionRequest"}`} {
		if _, ok := ParseRequestHook([]byte(bad)); ok {
			t.Errorf("%q read as a request", bad)
		}
	}
}

func TestParseAnsweredHook(t *testing.T) {
	asked, _ := ParseRequestHook([]byte(bashAsk))
	ran := `{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"description":"Create example file","command":"touch example.txt"},"tool_response":{}}`
	if key, ok := ParseAnsweredHook([]byte(ran)); !ok || key != asked.Key {
		t.Fatalf("answered %v %q, asked %q", ok, key, asked.Key)
	}
	if key, _ := ParseAnsweredHook([]byte(strings.Replace(ran, "touch example.txt", "touch other", 1))); key == asked.Key {
		t.Fatal("another command answers the request")
	}
	if _, ok := ParseAnsweredHook([]byte(bashAsk)); ok {
		t.Fatal("a request is not an answer")
	}
}

func TestLastSaid(t *testing.T) {
	said := func(text string) string {
		return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + text + `"}]}}`
	}
	tool := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}`
	result := `{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}`
	owner := `{"type":"user","message":{"role":"user","content":"do it"}}`
	side := `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"side"}]}}`
	for _, c := range []struct {
		lines []string
		want  string
	}{
		{[]string{said("first"), said("second"), tool, result, side, tool}, "second"},
		{[]string{said("old turn"), owner, tool}, ""},
		{[]string{said("old"), `{"type":"user","message":{"content":[{"type":"text","text":"new"}]}}`}, ""},
		{[]string{said("kept"), "{broken"}, "kept"},
		{nil, ""},
	} {
		if got := LastSaid([]byte(strings.Join(c.lines, "\n"))); got != c.want {
			t.Errorf("%v: %q, want %q", c.lines, got, c.want)
		}
	}
}

func TestLaunchApprovalHooks(t *testing.T) {
	o := LaunchOptions{Self: "/bin/palco", SessionID: "id", Dir: "/", Extras: true, Owned: func(...string) bool { return true }}
	settings := func(argv []string) map[string]any {
		var s struct{ Hooks map[string]any }
		out, _ := Launch(Claude, argv, nil, o)
		if len(out) < 3 || out[1] != "--settings" {
			t.Fatalf("no settings: %v", out)
		}
		if err := json.Unmarshal([]byte(out[2]), &s); err != nil {
			t.Fatal(err)
		}
		return s.Hooks
	}
	for _, tasks := range []bool{false, true} {
		o.Tasks = tasks
		h := settings([]string{"claude"})
		if h["PermissionRequest"] == nil || h["PostToolUse"] == nil {
			t.Fatalf("tasks %v: hooks %v", tasks, h)
		}
		out, _ := Launch(Claude, []string{"claude"}, nil, o)
		if !Asks([]string{"claude"}, out) {
			t.Fatal("Asks is false")
		}
		for _, skip := range [][]string{
			{"claude", "--dangerously-skip-permissions"},
			{"claude", "--permission-mode", "bypassPermissions"},
			{"claude", "--permission-mode=bypassPermissions"},
		} {
			h := settings(skip)
			if h["PermissionRequest"] != nil {
				t.Fatalf("%v: approval hook added", skip)
			}
			out, _ := Launch(Claude, skip, nil, o)
			raw := out[2]
			if tasks != (h["PostToolUse"] != nil) || tasks && !strings.Contains(raw, "TaskCreate|TaskUpdate") || Asks(skip, out) {
				t.Fatalf("%v: %v", skip, h)
			}
		}
	}
	o.Extras = false
	if out, _ := Launch(Claude, []string{"claude"}, nil, o); Asks([]string{"claude"}, out) || len(out) != 1 {
		t.Fatalf("without extras: %v", out)
	}
}

func TestAnsweredAlsoWhenFailedOrDenied(t *testing.T) {
	asked, _ := ParseRequestHook([]byte(bashAsk))
	for _, event := range []string{"PostToolUseFailure", "PermissionDenied"} {
		in := `{"hook_event_name":"` + event + `","tool_name":"Bash","tool_input":{"command":"touch example.txt","description":"Create example file"},"error":"x"}`
		if key, ok := ParseAnsweredHook([]byte(in)); !ok || key != asked.Key {
			t.Errorf("%s: %v %q", event, ok, key)
		}
		out, _ := Launch(Claude, []string{"claude"}, nil, LaunchOptions{Self: "/p", Dir: "/", Extras: true, Owned: func(...string) bool { return true }})
		if !strings.Contains(out[2], `"`+event+`"`) {
			t.Errorf("no hook of %s: %s", event, out[2])
		}
	}
}

func TestFailedTaskToolChangesNoTask(t *testing.T) {
	for _, event := range answeredEvents[1:] {
		if c, ok := ParseTaskHook([]byte(`{"hook_event_name":"` + event + `","tool_name":"TaskCreate","tool_input":{"subject":"a"}}`)); ok {
			t.Errorf("%s: %+v", event, c)
		}
	}
}

func TestRequestSaysHowItRuns(t *testing.T) {
	r, _ := ParseRequestHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls","dangerouslyDisableSandbox":true,"run_in_background":true,"timeout":5,"odd":1}}`))
	notes := strings.Join(r.Notes, "\n")
	for _, want := range []string{"fora da proteção", "segundo plano", "odd"} {
		if !strings.Contains(notes, want) {
			t.Errorf("no %q in %q", want, notes)
		}
	}
}

// What the owner types is never taken for the hooks of Palco.
func TestAsksIgnoresWhatTheCommandLineSays(t *testing.T) {
	o := LaunchOptions{Self: "/p", Dir: "/", Extras: true, Owned: func(...string) bool { return true }}
	given := []string{"claude", `procure "PermissionRequest" no código`}
	out, _ := Launch(Claude, given, nil, o)
	if !Asks(given, out) {
		t.Error("a prompt with the word turns the requests off")
	}
	// Words alone, with no hook of Palco added, turn nothing on.
	for _, argv := range [][]string{
		{"claude", `"PermissionRequest"`},
		{"claude", "--settings", `{"hooks":{"PermissionRequest":[]}}`},
	} {
		if Asks([]string{"claude"}, argv) && len(argv) == 2 {
			t.Errorf("%q", argv)
		}
		if Asks(argv, argv) {
			t.Errorf("of the owner: %q", argv)
		}
	}
}
