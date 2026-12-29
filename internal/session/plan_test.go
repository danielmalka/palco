package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A list of any size in the file is cut when it is kept, and its count stays.
func TestPlanIsCutWhenKept(t *testing.T) {
	const id = "01a2bc85-9200-7000-8000-000000000001"
	home := t.TempDir()
	day := filepath.Join(home, "sessions", "2026", "12", "28")
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	items := strings.Repeat(`{},`, 100_000) + `{\"status\":\"completed\"}`
	line := `{"type":"response_item","payload":{"type":"function_call","name":"update_plan","arguments":"{\"plan\":[` + items + `]}"}}`
	if err := os.WriteFile(filepath.Join(day, "rollout-x-"+id+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session{options: options{codexHome: home}, report: report{done: 1, total: 100_001}}
	s.tasks.thread = id
	(&server{}).readCodex(s)
	if len(s.tasks.plan) != maxTasks {
		t.Fatalf("%d items kept", len(s.tasks.plan))
	}
	if done, total, list := s.progress(); done != 1 || total != 100_001 || len(list) != maxTasks {
		t.Errorf("%d/%d, %d items", done, total, len(list))
	}
}

// A file written just after the state that asked for it is still read, and the
// readings stop.
func TestReadsOnceMore(t *testing.T) {
	old := rereadAfter
	t.Cleanup(func() { rereadAfter = old })
	rereadAfter = time.Second
	home := t.TempDir()
	day := filepath.Join(home, "sessions", "2026", "12", "28")
	if err := os.MkdirAll(day, 0o700); err != nil {
		t.Fatal(err)
	}
	const id = "01a2bc85-9200-7000-8000-000000000001"
	s := &session{options: options{codexHome: home}}
	s.tasks.thread, s.tasks.reading = id[:29]+"...", true
	done := make(chan struct{})
	go func() {
		defer close(done)
		(&server{}).readCodex(s)
	}()
	time.Sleep(200 * time.Millisecond)
	line := `{"type":"turn_context","payload":{"model":"late"}}`
	if err := os.WriteFile(filepath.Join(day, "rollout-x-"+id+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	<-done
	if s.told.model != "late" || s.tasks.reading {
		t.Errorf("model %q, reading %v", s.told.model, s.tasks.reading)
	}
}

// The last list wins even when it cannot be read, and the file is looked for at
// each reading: a second one of the same start leaves no data.
func TestCodexReadingForgetsTheOld(t *testing.T) {
	old := rereadAfter
	t.Cleanup(func() { rereadAfter = old })
	rereadAfter = 0
	const id = "01a2bc85-9200-7000-8000-000000000001"
	home := t.TempDir()
	path := filepath.Join(home, "sessions", "2026", "12", "28", "rollout-x-"+id+".jsonl")
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const good = `{"type":"turn_context","payload":{"model":"m"}}
{"type":"response_item","payload":{"type":"function_call","name":"update_plan","arguments":"{\"plan\":[{\"step\":\"a\",\"status\":\"completed\"}]}"}}
`
	s := &session{options: options{codexHome: home}, report: report{done: 1, total: 1}}
	s.tasks.thread = id[:29] + "..."
	read := func() { (&server{}).readCodex(s) }
	write(path, good)
	read()
	if _, _, list := s.progress(); len(list) != 1 {
		t.Fatalf("list %+v", list)
	}
	write(path, good+`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"await tools.update_plan({plan})"}}`)
	read()
	if done, total, list := s.progress(); done != 1 || total != 1 || list != nil {
		t.Errorf("after an unreadable list: %d/%d %+v", done, total, list)
	}
	write(path, good)
	read()
	write(strings.Replace(path, ".jsonl", "_"+id+".jsonl", 1), good)
	read()
	if _, _, list := s.progress(); s.told.model != "" || list != nil {
		t.Errorf("with two files: %q %+v", s.told.model, list)
	}
}
