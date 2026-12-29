package provider

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The notify of the owner is his: Palco passes none, whatever he has.
func TestLaunchCodex(t *testing.T) {
	env := []string{"HOME=/h"}
	on := LaunchOptions{Self: "/p", SessionID: "S", Extras: true, Tasks: true}
	const tasks = "tools.update_plan.enabled=true"
	short := on
	short.Tasks = false
	for name, c := range map[string]struct {
		o    LaunchOptions
		argv []string
		want []string // what is added
	}{
		"all":        {on, []string{"codex", "--model", "a b"}, []string{"-c", titleTasks, "-c", tasks}},
		"no tasks":   {short, []string{"codex"}, []string{"-c", titleShort}},
		"his notify": {on, []string{"codex", "-c", `notify=["x"]`}, []string{"-c", titleTasks, "-c", tasks}},
		"his title":  {on, []string{"codex", `--config=tui.terminal_title=[]`}, []string{"-c", tasks}},
		"joined":     {on, []string{"codex", "-ctools.update_plan.enabled=false"}, []string{"-c", titleTasks}},
		"after --":   {short, []string{"codex", "--", "-c", "tui=1"}, []string{"-c", titleShort}},
	} {
		argv, got := Launch(Codex, c.argv, env, c.o)
		want := slices.Concat(c.argv[:1], c.want, c.argv[1:])
		if !slices.Equal(argv, want) || !slices.Equal(got, env) {
			t.Errorf("%s: %q, env %q", name, argv, got)
		}
		if !Titled(c.argv, argv) != (name == "his title") {
			t.Errorf("%s: titled %v", name, Titled(c.argv, argv))
		}
	}
	off := on
	off.Extras = false
	if argv, _ := Launch(Codex, []string{"codex"}, env, off); len(argv) != 1 {
		t.Errorf("off: %q", argv)
	}
}

func TestLaunchClaudeTasks(t *testing.T) {
	on := LaunchOptions{Self: "/p", SessionID: "S", Dir: t.TempDir(), Extras: true, Tasks: true, Owned: mine}
	argv, env := Launch(Claude, []string{"claude"}, []string{"HOME=" + t.TempDir()}, on)
	var settings struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal([]byte(argv[2]), &settings); err != nil {
		t.Fatal(err)
	}
	post := settings.Hooks["PostToolUse"]
	if len(post) != 1 || post[0].Matcher != "TaskCreate|TaskUpdate" || post[0].Hooks[0].Command != "'/p' hook" {
		t.Errorf("hooks %q", argv[2])
	}
	start := settings.Hooks["SessionStart"]
	if len(start) != 1 || start[0].Matcher != "" || start[0].Hooks[0].Command != "'/p' hook" {
		t.Errorf("session start hook %q", argv[2])
	}
	if !slices.Contains(env, todoEnv+"=1") {
		t.Errorf("env %q", env)
	}
	_, env = Launch(Claude, []string{"claude"}, []string{todoEnv + "=0"}, on)
	if slices.Contains(env, todoEnv+"=1") {
		t.Errorf("the owner's value was replaced: %q", env)
	}
	on.Tasks = false
	argv, env = Launch(Claude, []string{"claude"}, nil, on)
	if strings.Contains(argv[2], "hooks") || slices.Contains(env, todoEnv+"=1") {
		t.Errorf("tasks off: %q %q", argv[2], env)
	}
}

func TestParseTaskHook(t *testing.T) {
	for in, want := range map[string]TaskChange{
		`{"session_id":"s","tool_name":"TaskCreate","tool_input":{"subject":"alpha"},"tool_response":{"task":{"id":"1","subject":"alpha"}}}`: {Session: "s", ID: "1", Title: "alpha", Created: true},
		// The sample of the proof: without an identifier nothing is matched.
		`{"tool_name":"TaskCreate","tool_input":{"subject":"alpha"},"tool_response":{"task":{}}}`:                                                     {Title: "alpha", Created: true},
		`{"tool_name":"TaskUpdate","tool_input":{"taskId":"1","status":"completed"},"tool_response":{"success":true,"taskId":"1","statusChange":{}}}`: {ID: "1", Status: "completed"},
		`{"session_id":"s","hook_event_name":"SessionStart","source":"clear"}`:                                                                        {Session: "s", Source: "clear"},
	} {
		if got, ok := ParseTaskHook([]byte(in)); !ok || got != want {
			t.Errorf("%s: %+v %v", in, got, ok)
		}
	}
	for _, in := range []string{``, `{`, `{"tool_name":"Bash"}`, `{"hook_event_name":"SessionStart"}`,
		`{"tool_name":"TaskUpdate","tool_input":{"taskId":"1","status":"completed"},"tool_response":{"success":false}}`} {
		if _, ok := ParseTaskHook([]byte(in)); ok {
			t.Errorf("%q told a change", in)
		}
	}
}
