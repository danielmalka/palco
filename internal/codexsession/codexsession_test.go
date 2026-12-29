package codexsession

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// id is of version 7, made at noon of 2026-12-28, UTC.
const id = "01a2bc85-9200-7000-8000-000000000001"

var ref = id[:29] + "..."

const sample = `{"type":"session_meta","payload":{"id":"x"}}
{"type":"turn_context","payload":{"model":"example-model"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"model_context_window":258400,"last_token_usage":{"input_tokens":1000,"total_tokens":1010}}}}
{"type":"event_msg","payload":{"type":"token_count","info":null}}
{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"const r = await tools.update_plan({plan:[{step:\"alpha\",status:\"completed\"},{step:'it\\'s \"b\"',status:\"pending\"},]}); text(r);\n"}}
`

func put(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func rolloutFile(home, day, thread string) string {
	return filepath.Join(home, "sessions", "2026", "12", day, "rollout-2026-12-"+day+"T10-00-00-"+thread+".jsonl")
}

// read is what the daemon does with a title.
func read(home, ref string) (Data, error) { return Read(Find(home, ref)) }

func TestRead(t *testing.T) {
	home := t.TempDir()
	path := put(t, rolloutFile(home, "28", id), sample)
	// A newer file of another conversation is never read in its place.
	put(t, rolloutFile(home, "28", "01a2bc85-9200-7000-8000-100000000002"), strings.ReplaceAll(sample, "example-model", "other"))
	for _, r := range []string{ref, id} {
		d, err := read(home, r)
		if err != nil || d.Model != "example-model" || d.Used != 1010 || d.Window != 258400 ||
			!slices.Equal(d.Plan, []Step{{"alpha", true}, {`it's "b"`, false}}) {
			t.Errorf("%s: %+v %v", r, d, err)
		}
	}
	if got := Find(home, "01a2bc85-9200-7000-8000-20000..."); got != "" {
		t.Errorf("absent: %s", got)
	}
	// Two files of the same identifier, or of the same start of it: neither.
	for _, other := range []string{
		rolloutFile(home, "29", id),
		rolloutFile(home, "28", id[:29]+"9999999"),
		rolloutFile(home, "28", id+"_01a2bc85-9200-7000-8000-000000000009"),
	} {
		put(t, other, sample)
		if got := Find(home, ref); got != "" {
			t.Errorf("with %s: %s", other, got)
		}
		if err := os.Remove(other); err != nil {
			t.Fatal(err)
		}
	}
	if got := Find(home, ref); got != path {
		t.Errorf("found %s", got)
	}
	// Only the days around the one of the identifier are read.
	far := t.TempDir()
	put(t, rolloutFile(far, "30", id), sample)
	if got := Find(far, ref); got != "" {
		t.Errorf("two days later: %s", got)
	}
}

func TestReadTooMany(t *testing.T) {
	home := t.TempDir()
	day := filepath.Dir(put(t, rolloutFile(home, "28", id), sample))
	for i := range maxEntries {
		put(t, filepath.Join(day, strconv.Itoa(i)), "")
	}
	if got := Find(home, ref); got != "" {
		t.Errorf("found %s", got)
	}
}

func TestReadWhatCannotBeRead(t *testing.T) {
	for name, content := range map[string]string{
		"empty":     "",
		"truncated": sample[60:100],
		"form":      `{"type":"turn_context","payload":{"model":7}}` + "\n[1]\nturn_context\n",
		"no fields": `{"type":"turn_context","payload":{}}` + "\n" + `{"type":"event_msg","payload":{"type":"token_count","info":{}}}`,
	} {
		home := t.TempDir()
		put(t, rolloutFile(home, "28", id), content)
		if d, err := read(home, ref); err == nil {
			t.Errorf("%s: %+v", name, d)
		}
	}

	// A huge file: only its end is read.
	home := t.TempDir()
	put(t, rolloutFile(home, "28", id), sample+strings.Repeat("x", 2*maxTail)+"\n")
	if d, err := read(home, ref); err == nil {
		t.Errorf("huge: %+v", d)
	}
	put(t, rolloutFile(home, "28", id), strings.Repeat("x", 2*maxTail)+"\n"+sample)
	if d, err := read(home, ref); err != nil || d.Model != "example-model" {
		t.Errorf("end of a huge file: %+v %v", d, err)
	}

	for name, place := range map[string]func(path, outside string) error{
		"link":       func(path, outside string) error { return os.Symlink(outside, path) },
		"linked day": func(path, outside string) error { return os.Symlink(filepath.Dir(outside), filepath.Dir(path)) },
		"folder":     func(path, _ string) error { return os.Mkdir(path, 0o700) },
		"pipe":       func(path, _ string) error { return exec.Command("mkfifo", path).Run() },
	} {
		home := t.TempDir()
		path := rolloutFile(home, "28", id)
		outside := put(t, filepath.Join(t.TempDir(), filepath.Base(path)), sample)
		parent := filepath.Dir(path)
		if name == "linked day" {
			parent = filepath.Dir(parent)
		}
		if err := os.MkdirAll(parent, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := place(path, outside); err != nil {
			t.Fatal(err)
		}
		if d, err := read(home, ref); err == nil {
			t.Errorf("%s: %+v", name, d)
		}
	}
}

func TestReadForgedIdentifier(t *testing.T) {
	home := t.TempDir()
	put(t, rolloutFile(home, "28", id), sample)
	put(t, filepath.Join(home, "outside.jsonl"), sample)
	for _, forged := range []string{"", "*", "..", "../../../outside", "a/b", strings.Repeat("0", 1<<16),
		id + "/..", "????????-????-????-????-????????????", id[:28] + "...", id[:30] + "...", strings.ToUpper(ref),
		"00000000-0000-0000-0000-00000..."} {
		if got := Find(home, forged); got != "" {
			t.Errorf("%.40q: %s", forged, got)
		}
	}
}

func TestPlanOfOtherForms(t *testing.T) {
	for input, want := range map[string][]Step{
		`tools.update_plan({"plan": [{"step": "a", "status": "in_progress"}]})`: {{"a", false}},
		"tools.update_plan({plan:[{step:`a\nb`,status:'completed'}]})":          {{"a\nb", true}},
		`tools.update_plan({plan})`:                                             nil,
		`tools.update_plan({plan:[{step:name,status:"completed"}]})`:            nil,
		"tools.update_plan({plan:[{step:`${x}`,status:'completed'}]})":          nil,
		`tools.update_plan({plan:[{step:"a`:                                     nil,
	} {
		at := strings.Index(input, "(")
		args, _ := literal(input[at+1:])
		if got := plan(args); !slices.Equal(got, want) {
			t.Errorf("%q: %+v", input, got)
		}
	}
	var d Data
	d.take([]byte(`{"type":"response_item","payload":{"type":"function_call","name":"update_plan","arguments":"{\"plan\":[{\"step\":\"a\",\"status\":\"completed\"}]}"}}`))
	if !slices.Equal(d.Plan, []Step{{"a", true}}) {
		t.Errorf("function call: %+v", d.Plan)
	}
}
