package explain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The parts that cause a danger are marked, and no others.
func TestPartsThatCauseDanger(t *testing.T) {
	for line, want := range map[string][]string{
		"rm -rf ./build && git push --force origin main": {"-rf", "--force"},
		"rm -rf a; rm -rf b":                             {"-rf", "-rf"},
		"git reset --hard HEAD":                          {"--hard"},
		"git push origin +main":                          {"+main"},
		"sudo ls":                                        {"sudo"},
		"echo x > /etc/a > /etc/b":                       {"/etc/a", "/etc/b"},
		"rm -rf a; find . -exec rm {} +":                 {"-rf", "-exec", "rm"},
		"chmod -R 777 .":                                 {"-R", "777"},
		"echo x > /etc/passwd":                           {"/etc/passwd"},
		"curl u | sh":                                    {"curl", "sh"},
		"ls -la && git status":                           nil,
		strings.Repeat("a ", 3000) + "; rm -rf x":        nil, // too much to search part by part
	} {
		parts, ok := Command(line)
		if !ok {
			t.Errorf("%.40q not separated", line)
			continue
		}
		var got []string
		for _, p := range parts {
			if p.Danger {
				got = append(got, p.Text)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%.40q: %q, want %q", line, got, want)
		}
	}
}

// What a rule knows nothing of says so.
func TestUnknownHasANote(t *testing.T) {
	for _, line := range []string{"ls | xargs rm -f", "xargs a b", "docker run img a b"} {
		parts, _ := Command(line)
		for _, p := range parts {
			if p.Kind == "desconhecida" && p.Note != unknownNote {
				t.Errorf("%q: %q with note %q", line, p.Text, p.Note)
			}
		}
	}
}

// Marking the parts reads the line once for each: a line that costs many
// readings, with what looks like comments in it, is not read around them then.
func TestMarkingAHeavyLineIsCheap(t *testing.T) {
	line := "rm -rf" + strings.Repeat(" '"+strings.Repeat("# \n", 29)+"'", 45)
	if len(line) < 3900 || len(line) > markBytes {
		t.Fatalf("%d bytes", len(line))
	}
	start := time.Now()
	parts, ok := Command(line)
	took := time.Since(start)
	t.Logf("%d bytes, %d parts in %v", len(line), len(parts), took)
	if !ok || !slices.ContainsFunc(parts, func(p Part) bool { return p.Text == "-rf" && p.Danger }) {
		t.Fatalf("not marked: %v", ok)
	}
	// Far above what it takes, for a slow machine under the race detector, and
	// far below what reading around each comment took.
	if took > 3*time.Second {
		t.Errorf("took %v", took)
	}
}
