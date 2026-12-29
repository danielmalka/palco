package codexsession

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/provider"
)

func line(typ string, payload map[string]any) string {
	out, _ := json.Marshal(map[string]any{"type": typ, "payload": payload})
	return string(out)
}

func call(id, input string) string {
	return line("response_item", map[string]any{"type": "custom_tool_call", "name": "exec", "call_id": id, "input": input})
}

func answer(id string) string {
	return line("response_item", map[string]any{"type": "custom_tool_call_output", "call_id": id, "output": "x"})
}

func said(text string) string {
	return line("response_item", map[string]any{"type": "message", "role": "assistant", "phase": "commentary",
		"content": []any{map[string]any{"type": "output_text", "text": text}}})
}

func event(typ string) string { return line("event_msg", map[string]any{"type": typ}) }

func pending(t *testing.T, lines ...string) []provider.Request {
	t.Helper()
	path := filepath.Join(t.TempDir(), "r.jsonl")
	var data []byte
	for _, l := range append([]string{line("turn_context", map[string]any{"model": "m"})}, lines...) {
		data = append(data, l+"\n"...)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	return d.Pending
}

const (
	touch = `const r = await tools.exec_command({cmd:"touch example.txt","workdir":"/tmp/example","sandbox_permissions":"require_escalated","justification":"Create the example file?"}); text(r.output);` + "\n"
	patch = `const r = await tools.apply_patch("*** Begin Patch\n*** Update File: /tmp/example/a.md\n@@\n line one\n+line two\n*** End Patch"); text(r);` + "\n"
	bare  = `const r = await tools.exec_command({cmd: 'ls -l', max_output_tokens: 100,}); text(r.output)`
)

func TestPending(t *testing.T) {
	got := pending(t, said("Example sentence."), call("c1", touch), call("c2", patch))
	if len(got) != 2 {
		t.Fatalf("pending: %+v", got)
	}
	a, b := got[0], got[1]
	if a.Kind != provider.RequestCommand || a.Command != "touch example.txt" || a.Dir != "/tmp/example" ||
		a.Summary != "Create the example file?" || a.Key != "c1" {
		t.Errorf("command: %+v", a)
	}
	if b.Kind != provider.RequestEdit || b.Summary != "Example sentence." || len(b.Files) != 1 {
		t.Fatalf("edit: %+v", b)
	}
	if f := b.Files[0]; f.Path != "/tmp/example/a.md" || !slices.Equal(f.Lines, []string{" line one", "+line two"}) || f.Added != 1 || f.Removed != 0 {
		t.Errorf("file: %+v", f)
	}
	if got := pending(t, call("c1", bare)); len(got) != 1 || got[0].Command != "ls -l" || got[0].Summary != "" {
		t.Errorf("no summary: %+v", got)
	}
	got = pending(t, call("c", `await tools.apply_patch('*** Begin Patch\n*** Add File: n\n+a\n*** Delete File: d\n*** Update File: o\n*** Move to: p\n-x\n*** End Patch')`))
	if len(got) != 1 || len(got[0].Files) != 3 {
		t.Fatalf("three files: %+v", got)
	}
	f := got[0].Files
	if f[0].Path != "n" || f[0].Added != 1 || !f[0].Created || f[1].Path != "d" || !f[1].RemovedUnknown || !f[1].Deleted || f[1].Lines != nil ||
		f[2].Path != "o" || f[2].MovedTo != "p" || f[2].Removed != 1 || f[2].Created || f[2].Deleted {
		t.Errorf("files: %+v", f)
	}
}

func TestNothingPending(t *testing.T) {
	for name, lines := range map[string][]string{
		"answered":             {call("c1", touch), answer("c1")},
		"aborted":              {call("c1", touch), event("turn_aborted")},
		"ended turn":           {call("c1", touch), event("task_complete")},
		"new turn":             {call("c1", touch), event("task_started")},
		"variable":             {call("c1", `const c = "rm x"; await tools.exec_command({cmd: c});`)},
		"concatenation":        {call("c1", `await tools.exec_command({cmd: "rm " + dir});`)},
		"template":             {call("c1", "await tools.exec_command({cmd: `rm ${dir}`});")},
		"loop":                 {call("c1", `for (const f of files) { await tools.exec_command({cmd:"ls"}); }`)},
		"two tools":            {call("c1", `await tools.exec_command({cmd:"ls"}); await tools.exec_command({cmd:"rm x"});`)},
		"patch of variable":    {call("c1", `await tools.apply_patch(patch)`)},
		"odd patch":            {call("c1", `await tools.apply_patch("*** Begin Patch\nwhat\n*** End Patch")`)},
		"no command":           {call("c1", `await tools.exec_command({workdir:"/"})`)},
		"unknown beside":       {call("c1", touch), call("c2", `await tools.other({})`)},
		"bad file":             {"{", "nonsense"},
		"unknown field":        {call("c1", `await tools.exec_command({cmd:"ls", env:{A:"1"}})`)},
		"odd field":            {call("c1", `await tools.exec_command({cmd:"ls", sandbox_permissions:"all"})`)},
		"function call beside": {call("c1", touch), line("response_item", map[string]any{"type": "function_call", "name": "shell", "call_id": "f1", "arguments": "{}"})},
		"other kind of call":   {call("c1", touch), line("response_item", map[string]any{"type": "local_shell_call", "call_id": "l1"})},
		"line that is broken":  {call("c1", touch), `{"type":"response_item","payload":{"type":"custom_tool_c`},
	} {
		if got := pending(t, lines...); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// A summary of another turn is not of this call.
	if got := pending(t, said("old"), event("task_started"), call("c1", bare)); len(got) != 1 || got[0].Summary != "" {
		t.Errorf("old phrase: %+v", got)
	}
}

func TestPendingSaysHowItRuns(t *testing.T) {
	got := pending(t, call("c1", `await tools.exec_command({cmd:"ls", shell:"/tmp/x/bash", login:false, tty:true, sandbox_permissions:"require_escalated", prefix_rule:["ls","-l"], additional_permissions:{network:true}, yield_time_ms:1})`))
	if len(got) != 1 || !got[0].Raw || got[0].Said {
		t.Fatalf("%+v", got)
	}
	notes := strings.Join(got[0].Notes, "\n")
	for _, want := range []string{"fora da proteção do Codex", "/tmp/x/bash", "sem os arquivos de login", "terminal interativo", "sem perguntar", "ls -l", "permissões a mais", "network"} {
		if !strings.Contains(notes, want) {
			t.Errorf("no %q in %s", want, notes)
		}
	}
	got = pending(t, said("x"), call("c1", `await tools.exec_command({cmd:"ls", shell:"bash", login:true, sandbox_permissions:"use_default"})`))
	if len(got) != 1 || got[0].Raw || !slices.Equal(got[0].Notes, []string{"roda com o shell bash"}) || !got[0].Said {
		t.Errorf("plain: %+v", got)
	}
}

// What is not in the part read may hide a pending call, unless a turn started
// inside it.
func TestPendingOfAFileReadInPart(t *testing.T) {
	long := line("event_msg", map[string]any{"type": "agent_message", "message": strings.Repeat("x", maxTail)})
	for name, c := range map[string]struct {
		lines []string
		want  int
	}{
		"hidden":                     {[]string{call("c0", touch), long, call("c1", bare)}, 0},
		"a turn started":             {[]string{long, event("task_started"), call("c1", bare)}, 1},
		"an answered one is no turn": {[]string{long, call("c1", bare), answer("c1"), call("c2", bare)}, 0},
	} {
		if got := pending(t, append(c.lines, line("turn_context", map[string]any{"model": "m"}))...); len(got) != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A call that is not a tool of Palco leaves with its answer.
func TestFunctionCallAnswered(t *testing.T) {
	got := pending(t,
		line("response_item", map[string]any{"type": "function_call", "name": "update_plan", "call_id": "f1", "arguments": "{}"}),
		line("response_item", map[string]any{"type": "function_call_output", "call_id": "f1", "output": "ok"}),
		call("c1", bare))
	if len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

// Forms seen in real use: around one call, only what cannot do anything.
func TestPendingOfInertForms(t *testing.T) {
	const cmd = `tools.exec_command({cmd:"ls"})`
	const lit = `"*** Begin Patch\n*** Add File: n\n+a\n*** End Patch"`
	for name, code := range map[string]string{
		"several texts": "const r = await " + cmd + ";\ntext(r.output);\ntext(`exit_code=${r.exit_code}`);\n",
		"literal texts": "const r = await " + cmd + `; text("done"); text('a;b()'); text(` + "`x ${r.a.b} y \\` ${r}`" + `)`,
		"text of call":  "text(await " + cmd + ");\n",
	} {
		if got := pending(t, call("c1", code)); len(got) != 1 || got[0].Command != "ls" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, code := range map[string]string{
		"constant":       "const patch = " + lit + ";\ntext(await tools.apply_patch(patch));\n",
		"constant, r":    "const patch = " + lit + ";\nconst r = await tools.apply_patch(patch); text(r);",
		"constant raw":   "const p = `*** Begin Patch\n*** Add File: n\n+a\n*** End Patch`;\ntext(await tools.apply_patch(p))",
		"text of a call": "text(await tools.apply_patch(" + lit + "));",
	} {
		got := pending(t, call("c1", code))
		if len(got) != 1 || len(got[0].Files) != 1 || got[0].Files[0].Path != "n" || got[0].Files[0].Added != 1 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	use := "text(await tools.apply_patch(patch));"
	for name, code := range map[string]string{
		"let":               "let patch = " + lit + "; " + use,
		"var":               "var patch = " + lit + "; " + use,
		"assigned again":    "const patch = " + lit + "; patch = other; " + use,
		"another name":      "const patch = " + lit + "; text(await tools.apply_patch(other));",
		"joined":            "const patch = " + lit + " + tail; " + use,
		"joined literals":   "const patch = " + lit + ` + "x"; ` + use,
		"template":          "const patch = `${head}`; " + use,
		"not used":          "const patch = " + lit + "; text(await tools.apply_patch(" + lit + "));",
		"constant for cmd":  `const c = "ls"; text(await tools.exec_command(c));`,
		"two constants":     "const a = " + lit + "; const patch = " + lit + "; " + use,
		"call in braces":    "const r = await " + cmd + "; text(`${run()}`)",
		"index in braces":   "const r = await " + cmd + "; text(`${r[0]}`)",
		"sum in braces":     "const r = await " + cmd + "; text(`${r.a+r.b}`)",
		"call in text":      "const r = await " + cmd + "; text(run())",
		"tool in text":      "const r = await " + cmd + `; text(await ` + cmd + `)`,
		"two calls":         "text(await " + cmd + "); text(await " + cmd + ")",
		"call after":        "const r = await " + cmd + "; text(r); run()",
		"text after":        "const r = await " + cmd + "; text(r) more",
		"sum in text":       "const r = await " + cmd + `; text("a" + run())`,
		"two in text":       "const r = await " + cmd + "; text(r, run())",
		"chained":           "text(await " + cmd + ".then(run));",
		"second argument":   "text(await " + cmd[:len(cmd)-1] + ", run()));",
		"unclosed template": "const r = await " + cmd + "; text(`a",
	} {
		if got := pending(t, call("c1", code)); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
