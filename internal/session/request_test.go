package session

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
)

func ask(command string) *protocol.Request {
	return &protocol.Request{Tool: "Bash", Kind: protocol.RequestCommand, Command: command, Key: command}
}

// A request is listed only while its session waits, and never outlives the wait
// it was of.
func TestAsksFollowTheState(t *testing.T) {
	s := &session{id: "s", options: options{asks: true}}
	other := &session{id: "o", options: options{asks: true}}
	srv := &server{sessions: map[string]*session{"s": s, "o": other}}
	hook := func(command string) { srv.takeAsked(protocol.Msg{ID: "s", Request: ask(command)}) }
	state := func(to string) {
		r := report{}
		r.State = to
		srv.reported(s, r)
	}
	listed := func(what string, want ...string) {
		t.Helper()
		var got []string
		for _, r := range s.asks.waiting(s.report.State) {
			got = append(got, r.Command)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
		for _, info := range srv.list().Sessions {
			if n := map[string]int{"s": len(want)}[info.ID]; info.Requests != n {
				t.Errorf("%s: %s counts %d", what, info.ID, info.Requests)
			}
		}
	}
	state("working")
	hook("a")
	listed("before the state")
	state("blocked")
	listed("blocked", "a")
	hook("b")
	listed("a second one", "a", "b")
	state("working")
	listed("answered in the program")
	state("blocked")
	listed("the next wait has none of the last")

	hook("c")
	state("idle")
	listed("refused")

	// One that came long before the wait is not what is being asked.
	state("working")
	hook("auto")
	for i := range s.asks.list {
		s.asks.list[i].At -= (askedBefore + time.Second).Milliseconds()
	}
	state("blocked")
	listed("left behind")

	// Turn over without ever waiting: gone.
	state("working")
	hook("d")
	state("done")
	state("working")
	state("blocked")
	listed("of another turn")

	hook("e")
	hook("f")
	srv.takeAsked(protocol.Msg{ID: "s", Answered: "e"})
	listed("the tool ran", "f")
	for i := range 20 {
		hook(fmt.Sprint(i))
	}
	if n := len(s.asks.waiting("blocked")); n != maxAsks || len(s.asks.extra) != 21-maxAsks {
		t.Errorf("%d requests kept, %d more", n, len(s.asks.extra))
	}
	// A tool that was never asked about ran: none of those not kept is gone.
	srv.takeAsked(protocol.Msg{ID: "s", Answered: "never asked"})
	if len(s.asks.extra) != 21-maxAsks {
		t.Errorf("%d more", len(s.asks.extra))
	}
	// One of those not kept was answered: one less of them.
	srv.takeAsked(protocol.Msg{ID: "s", Answered: "19"})
	srv.takeAsked(protocol.Msg{ID: "s", Answered: "19"})
	if len(s.asks.extra) != 20-maxAsks {
		t.Errorf("%d more", len(s.asks.extra))
	}
	// Those kept are answered: the others still wait, and are counted.
	for _, r := range slices.Clone(s.asks.list) {
		srv.takeAsked(protocol.Msg{ID: "s", Answered: r.Key})
	}
	if n := s.asks.count("blocked"); n != 20-maxAsks {
		t.Errorf("%d wait", n)
	}
	state("working")
	if len(s.asks.extra) != 0 {
		t.Error("more outlived the wait")
	}
	state("blocked")

	// A session Palco gave no hook to takes none.
	s.options.asks = false
	s.asks = asks{}
	hook("g")
	listed("no hook")
	srv.takeAsked(protocol.Msg{ID: "nobody", Request: ask("x")})
}

func TestBound(t *testing.T) {
	// Nothing leaves in silence: what hides becomes a mark, and it is said.
	r := Bound(protocol.Request{Command: "a\x1b[8m\u202eb\tc\r\nd\re\u3164\u200d\ufe0f\u00a0\u200b", Summary: "x\ny\x07", Dir: "/d\n", Tool: strings.Repeat("t", 500)})
	want := "a‹U+001B›[8m‹U+202E›b\tc␍\nd␍e‹U+3164›‹U+200D›‹U+FE0F›‹U+00A0›‹U+200B›"
	if r.Command != want || !r.Altered || r.Summary != "x y?" || r.Dir != "/d‹U+000A›" || len(r.Tool) > maxTool+len("…") || !r.Cut {
		t.Errorf("%q %+v", r.Command, r)
	}
	if again := Bound(r); again.Command != want || !again.Altered {
		t.Errorf("twice: %q", again.Command)
	}
	for _, plain := range []string{"ls\n\tx", "echo ação ñ über", "echo 日本語のテキスト APIキー", "echo ❤️ 👨‍👩‍👧 👍🏽 1️⃣ 🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f 🏴", "echo привет мир"} {
		if r := Bound(protocol.Request{Command: plain}); r.Altered || r.Lookalike || r.Command != plain {
			t.Errorf("%q: %q altered %v lookalike %v", plain, r.Command, r.Altered, r.Lookalike)
		}
	}
	// Only the three flags that exist are tags in peace.
	for _, hidden := range []string{"🏴\U000e0067\U000e007f", "🏴\U000e0072\U000e006d\U000e007f", "🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074", "\U000e0061"} {
		if r := Bound(protocol.Request{Command: "ls " + hidden}); !r.Altered || !strings.Contains(r.Command, "‹U+E00") {
			t.Errorf("%q: %q", hidden, r.Command)
		}
	}
	// A whole word of another alphabet where a program or an option is read.
	for command, want := range map[string]bool{
		"рѕ -a": true, "ls -рѕ": true, "a && ѕо x": true, "a|ѕо": true, "X=1 ѕо": true, "sudo ѕо": true,
		"echo привет": false, "git commit -m 'рѕ -рѕ'": false, `echo "a; рѕ -рѕ"`: false, "grep '-рѕ' f": false,
	} {
		if got := Bound(protocol.Request{Kind: protocol.RequestCommand, Command: command}).Lookalike; got != want {
			t.Errorf("%q: lookalike %v", command, got)
		}
	}
	for _, like := range []protocol.Request{
		{Command: "сurl x"}, {Command: "gіt status"}, {Command: "ｒｍ -rf x"}, {Dir: "/pаypal"},
		{Files: []protocol.FileChange{{Path: "/mаin.go"}}}, {Files: []protocol.FileChange{{Path: "a", Lines: []string{"+if usеr"}}}},
	} {
		if !Bound(like).Lookalike {
			t.Errorf("no alert: %+v", like)
		}
	}
	d := Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a\tb", Lines: []string{"+\tx\r", "-y\u200d"}}}})
	if f := d.Files[0]; f.Path != "a‹U+0009›b" || f.Lines[0] != "+\tx␍" || f.Lines[1] != "-y‹U+200D›" || !d.Altered {
		t.Errorf("diff: %+v %v", f, d.Altered)
	}
	// What is cut is said to be.
	for name, long := range map[string]protocol.Request{
		"dir":  {Dir: strings.Repeat("d", maxText+1)},
		"path": {Files: []protocol.FileChange{{Path: strings.Repeat("p", maxText+1)}}},
		"note": {Notes: []string{strings.Repeat("n", maxText+1)}},
	} {
		if got := Bound(long); !got.Cut || !strings.Contains(fmt.Sprint(got.Dir, got.Files, got.Notes), "…") {
			t.Errorf("%s: cut %v", name, got.Cut)
		}
	}
	if s := Bound(protocol.Request{Summary: strings.Repeat("s", 2*maxSummary)}).Summary; !strings.HasSuffix(s, "…") {
		t.Error("summary cut in silence")
	}
	if Bound(protocol.Request{Command: "ls", Dir: strings.Repeat("d", maxText+1)}).Long {
		t.Error("a cut folder is not a long command")
	}
	big := Bound(protocol.Request{Command: strings.Repeat("é", maxAskBytes)})
	if !big.Cut || !big.Long || !Bound(big).Long || len(big.Command) > maxAskBytes {
		t.Errorf("command: %v %d", big.Cut, len(big.Command))
	}
	lines := make([]string, maxAskLines+10)
	for i := range lines {
		lines[i] = "+x"
	}
	big = Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a", Lines: lines, Added: len(lines)}, {Path: "b", Lines: []string{"+y"}}}})
	if !big.Cut || len(big.Files[0].Lines) != maxAskLines || big.Files[0].Added != len(lines) || len(big.Files[1].Lines) != 0 {
		t.Errorf("lines: %v %d", big.Cut, len(big.Files[0].Lines))
	}
	big = Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a", Lines: []string{"+" + strings.Repeat("\x00", 2*maxAskBytes)}}}})
	if !big.Cut || len(big.Files[0].Lines[0]) > maxAskBytes {
		t.Errorf("long line: %v", big.Cut)
	}
	if again := Bound(big); !again.Cut || !again.Altered {
		t.Error("a second pass forgot what the first did")
	}
}

// Whoever writes a request can end a text with the mark of a cut: the limit
// holds all the same.
func TestBoundOfTextThatEndsAsCut(t *testing.T) {
	long := strings.Repeat("p", 100<<10) + "…"
	spaced := "a" + strings.Repeat(" ", 2*maxSummary) + "b…"
	r := Bound(protocol.Request{Tool: long, Dir: long, Summary: long, Notes: []string{long},
		Files: []protocol.FileChange{{Path: long, MovedTo: long}}})
	f := r.Files[0]
	for name, got := range map[string]struct {
		text string
		max  int
	}{
		"tool": {r.Tool, maxTool}, "dir": {r.Dir, maxText}, "summary": {r.Summary, maxSummary},
		"note": {r.Notes[0], maxText}, "path": {f.Path, maxText}, "moved to": {f.MovedTo, maxText},
	} {
		if len(got.text) > got.max+len("…") || !strings.HasSuffix(got.text, "…") {
			t.Errorf("%s: %d bytes", name, len(got.text))
		}
	}
	if !r.Cut {
		t.Error("not said to be cut")
	}
	// A summary cut by the limit of bytes does not lose it for the spaces in it.
	if s := Bound(protocol.Request{Summary: spaced}).Summary; !strings.HasSuffix(s, "…") || strings.Contains(s, "b") {
		t.Errorf("spaced: %q", s)
	}
	again := Bound(r)
	if again.Tool != r.Tool || again.Dir != r.Dir || again.Summary != r.Summary || again.Notes[0] != r.Notes[0] || again.Files[0].Path != f.Path {
		t.Error("cut twice")
	}
	if d := Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a", MovedTo: "b‹\u200b"}}}); !d.Altered {
		t.Errorf("where it goes is shown as it is: %+v", d.Files[0])
	}
	many := make([]protocol.FileChange, maxAskFiles+5)
	many[maxAskFiles+4] = protocol.FileChange{Path: "gone", Deleted: true}
	if d := Bound(protocol.Request{Files: many}); !d.Files[0].Deleted || !d.Cut {
		t.Error("a file that is removed was cut out of sight")
	}
}

// A command of too many lines is too long to check, however short they are.
func TestBoundOfTooManyLines(t *testing.T) {
	r := Bound(protocol.Request{Kind: protocol.RequestCommand, Command: strings.Repeat("ls\n", maxAskLines) + "rm -rf x"})
	if !r.Long || !r.Cut || strings.Contains(r.Command, "rm") {
		t.Errorf("long %v cut %v", r.Long, r.Cut)
	}
	if r := Bound(protocol.Request{Command: strings.Repeat("ls\n", maxAskLines-1) + "ls"}); r.Long || r.Cut {
		t.Error("a command of the largest count is whole")
	}
}

// Every removed file is counted, and keeps its path, whatever comes before it.
func TestBoundOfRemovals(t *testing.T) {
	big := []string{"+" + strings.Repeat("x", maxAskBytes)}
	files := []protocol.FileChange{{Path: "first", Lines: big}}
	for i := range 250 {
		files = append(files, protocol.FileChange{Path: fmt.Sprintf("/p/gone%03d/%s", i, strings.Repeat("d", 2000)), Deleted: true})
	}
	r := Bound(protocol.Request{Kind: protocol.RequestEdit, Files: files})
	if r.Deletes != 250 || Bound(r).Deletes != 250 {
		t.Errorf("%d removals, then %d", r.Deletes, Bound(r).Deletes)
	}
	for _, f := range r.Files {
		if f.Deleted && !strings.HasPrefix(f.Path, "/p/gone") {
			t.Fatalf("a removed path left: %q", f.Path)
		}
	}
	one := Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a", Lines: big}, {Path: "gone", Deleted: true}}})
	if one.Files[1].Path != "gone" || one.Deletes != 1 {
		t.Errorf("after the lines: %+v", one.Files[1])
	}
}

// Where a file goes is read as its path is: a tab there is part of the name.
func TestBoundOfTabInMovedTo(t *testing.T) {
	r := Bound(protocol.Request{Files: []protocol.FileChange{{Path: "a", MovedTo: "b\tc"}}})
	if got := r.Files[0].MovedTo; got != "b‹U+0009›c" || !r.Altered {
		t.Errorf("%q altered %v", got, r.Altered)
	}
}
