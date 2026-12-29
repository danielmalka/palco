package history

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func open(t *testing.T, dir string) *Log {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func add(t *testing.T, l *Log, entries ...Entry) {
	t.Helper()
	for _, e := range entries {
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

func search(t *testing.T, l *Log, query string, limit int) (ids []string, results []string) {
	t.Helper()
	found, err := l.Search(query, limit)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range found {
		ids, results = append(ids, e.ID), append(results, e.Result)
	}
	return ids, results
}

func TestLastLineCountsAndNoEndIsInterrupted(t *testing.T) {
	dir := t.TempDir()
	l := open(t, dir)
	if ids, _ := search(t, l, "", 10); ids != nil {
		t.Fatalf("no file: %q", ids)
	}
	add(t, l,
		Entry{ID: "a", CLI: "Claude Code", Project: "Loja", Title: "sem título", Started: 1},
		Entry{ID: "b", CLI: "htop", Project: "api", Title: "sem título", Started: 2},
		Entry{ID: "a", CLI: "Claude Code", Project: "Loja", Title: "tela de login", Started: 1, Ended: 3, Result: OK})
	ids, results := search(t, l, "", 10)
	if strings.Join(ids, ",") != "b,a" || strings.Join(results, ",") != ",ok" {
		t.Errorf("running: %q %q", ids, results)
	}
	// Another process: what had no end was interrupted.
	if _, results := search(t, open(t, dir), "", 10); strings.Join(results, ",") != "interrompida,ok" {
		t.Errorf("after a restart: %q", results)
	}
	for query, want := range map[string]string{"LOGIN": "a", "loja": "a", "claude": "a", "HTOP": "b", "api": "b", "ok": "", "nada": ""} {
		if ids, _ := search(t, l, query, 10); strings.Join(ids, ",") != want {
			t.Errorf("%q: %q, want %q", query, ids, want)
		}
	}
	if ids, _ := search(t, l, "", 1); strings.Join(ids, ",") != "b" {
		t.Errorf("limit: %q", ids)
	}
}

// The file is only added to, is 0600, and a broken line spoils no other.
func TestFileIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.jsonl")
	before := "not json\n" + strings.Repeat("x", 2*maxLine) + "\n" + `{"id":"cut","cli":"sh","started`
	if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	l := open(t, dir)
	add(t, l, Entry{ID: "a", CLI: "shell", Started: 1})
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), before+"\n{") {
		t.Fatalf("rewritten or glued: %v", err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if ids, _ := search(t, l, "", 10); strings.Join(ids, ",") != "a" {
		t.Errorf("read %q", ids)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	add(t, l, Entry{ID: "b", CLI: "shell", Started: 2})
	if ids, _ := search(t, l, "", 10); strings.Join(ids, ",") != "b" {
		t.Errorf("after delete %q", ids)
	}
}

func TestLinkAndUnwritableAreRefused(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere")
	if err := os.WriteFile(target, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "history.jsonl")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	l := open(t, dir)
	if l.Append(Entry{ID: "a", Started: 1}) == nil {
		t.Error("wrote through a link")
	}
	if _, err := l.Search("", 1); err == nil {
		t.Error("read through a link")
	}
	if data, _ := os.ReadFile(target); string(data) != "mine\n" {
		t.Errorf("target changed: %q", data)
	}
	_ = os.Remove(path)
	if err := os.Mkdir(path, fs.ModePerm); err != nil {
		t.Fatal(err)
	}
	if l.Append(Entry{ID: "a", Started: 1}) == nil {
		t.Error("wrote to a folder")
	}
}

// A full disk is an error of the call, not of the sessions.
func TestFullDisk(t *testing.T) {
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full")
	}
	l := open(t, t.TempDir())
	l.path = "/dev/full"
	if l.Append(Entry{ID: "a", Started: 1}) == nil {
		t.Error("no error")
	}
}

func TestLinesDoNotMix(t *testing.T) {
	l := open(t, t.TempDir())
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			if err := l.Append(Entry{ID: strings.Repeat("i", i+1), Project: strings.Repeat("p", 4000), Started: 1}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ids, _ := search(t, l, "", 100); len(ids) != 50 {
		t.Errorf("%d entries", len(ids))
	}
}

// Criterion 5: a large file is read whole, and nothing of it is dropped.
func TestLargeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.jsonl")
	var b strings.Builder
	for i := range 50_000 {
		fmt.Fprintf(&b, `{"id":"%d","cli":"shell","project":"p","title":"sem título","started":%d,"result":"ok"}`+"\n", i, i+1)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	l := open(t, dir)
	if ids, _ := search(t, l, "", 500); len(ids) != 500 || ids[0] != "49999" {
		t.Errorf("%d, first %v", len(ids), ids[:1])
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != b.String() {
		t.Error("the file changed")
	}
}

func TestSearchIgnoresAccents(t *testing.T) {
	l := open(t, t.TempDir())
	// The second title has its accents as separate marks.
	add(t, l,
		Entry{ID: "a", Title: "Ação de pagamento", Started: 2},
		Entry{ID: "b", Title: "revisa\u0303o", Project: "Índice", Started: 1})
	for query, want := range map[string]string{"acao": "a", "AÇÃO": "a", "revisao": "b", "revisão": "b", "indice": "b"} {
		if ids, _ := search(t, l, query, 10); strings.Join(ids, ",") != want {
			t.Errorf("%q: %q, want %q", query, ids, want)
		}
	}
}
