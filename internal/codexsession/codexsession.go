// Package codexsession reads what Palco needs from the files of Codex, which it
// never writes. Their format is internal to Codex and may change: whatever
// cannot be read is left out.
package codexsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/provider"
)

// maxTail is how much of the end of a session file is read.
const maxTail = 1 << 20

// maxWindow is far above any context.
const maxWindow = 100_000_000

// maxEntries is far above the conversations of a day.
const maxEntries = 10_000

// rollout is the name of a session file; a reverted conversation has a second
// identifier after "_".
var rollout = regexp.MustCompile(`^rollout-.*?-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(_[0-9a-f-]+)?\.jsonl$`)

var errNoData = errors.New("no data of the session")

// Data is what a session file tells.
type Data struct {
	Model string
	// Used and Window are tokens of the context; Window is 0 when not told.
	Used, Window int
	Plan         []Step // the last list of tasks; nil when none is in what is read
	// Pending are the calls with no answer yet, oldest first; none when any of
	// them cannot be read for sure.
	Pending []provider.Request
}

// Step is one task.
type Step struct {
	Title string
	Done  bool
}

// Read reads the end of a session file, one that Find gave.
func Read(path string) (d Data, err error) {
	// This runs in the process that holds every session.
	defer func() {
		if recover() != nil {
			d, err = Data{}, errNoData
		}
	}()
	f, err := platform.OpenOwned(path)
	if err != nil {
		return d, err
	}
	defer func() { _ = f.Close() }()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return d, err
	}
	from := max(0, size-maxTail)
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return d, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTail))
	if err != nil {
		return d, err
	}
	if from > 0 { // it starts in the middle of a line
		_, data, _ = bytes.Cut(data, []byte("\n"))
	}
	// What was left unread may hide a call, until a turn starts.
	asked := calls{unsure: from > 0}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		d.take(line)
		asked.take(line)
	}
	d.Pending = asked.pending()
	if d.Model == "" && d.Window == 0 && d.Plan == nil && d.Pending == nil {
		return d, errNoData
	}
	return d, nil
}

// Find is the file of the conversation that ref names in home, the folder of
// Codex; ref is as provider.ThreadRef takes it. It is empty unless exactly one
// file matches: no other conversation is ever read in its place.
func Find(home, ref string) string {
	if !provider.ThreadRef(ref) || !filepath.IsAbs(home) {
		return ""
	}
	prefix := strings.TrimSuffix(ref, "...")
	// An identifier of version 7 starts with the time it was made, in
	// milliseconds: only the folders of the days around it are read.
	ms, err := strconv.ParseInt(prefix[:8]+prefix[9:13], 16, 64)
	if err != nil || prefix[14] != '7' {
		return ""
	}
	made := time.UnixMilli(ms)
	found := ""
	// Codex names the folders by its local day: one more on each side.
	for off := -1; off <= 1; off++ {
		day := filepath.Join(home, "sessions")
		// Links are not followed below sessions.
		for _, part := range strings.Split(made.AddDate(0, 0, off).Format("2006/01/02"), "/") {
			day = filepath.Join(day, part)
			if info, err := os.Lstat(day); err != nil || !info.IsDir() {
				day = ""
				break
			}
		}
		if day == "" {
			continue
		}
		names, ok := list(day)
		if !ok {
			return "" // too many to tell that only one matches
		}
		for _, name := range names {
			if m := rollout.FindStringSubmatch(name); m == nil || !strings.HasPrefix(m[1], prefix) {
				continue
			}
			if found != "" {
				return ""
			}
			found = filepath.Join(day, name)
		}
	}
	return found
}

// ID is the whole identifier of the conversation of a file that Find gave, empty
// for another path.
func ID(path string) string {
	if m := rollout.FindStringSubmatch(filepath.Base(path)); m != nil {
		return m[1]
	}
	return ""
}

// list is the names in dir, and whether they are all of them.
func list(dir string) ([]string, bool) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	names, err := f.Readdirnames(maxEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false
	}
	return names, len(names) <= maxEntries
}

// take keeps what a line tells; a later one wins.
func (d *Data) take(line []byte) {
	if !bytes.Contains(line, []byte("turn_context")) && !bytes.Contains(line, []byte("token_count")) &&
		!bytes.Contains(line, []byte("update_plan")) {
		return
	}
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			Type      string `json:"type"`
			Name      string `json:"name"`
			Model     string `json:"model"`
			Input     string `json:"input"`
			Arguments string `json:"arguments"`
			Info      *struct {
				Window float64 `json:"model_context_window"`
				Last   *struct {
					Total float64 `json:"total_tokens"`
				} `json:"last_token_usage"`
			} `json:"info"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil {
		return
	}
	p := l.Payload
	switch {
	case l.Type == "turn_context":
		d.Model = p.Model
	case l.Type == "event_msg" && p.Type == "token_count":
		i := p.Info
		if i == nil {
			return // nothing new, as before the first answer
		}
		d.Used, d.Window = 0, 0
		if i.Last != nil && i.Window >= 1 && i.Window <= maxWindow && i.Last.Total >= 0 && i.Last.Total <= i.Window {
			d.Used, d.Window = int(math.Round(i.Last.Total)), int(i.Window)
		}
	case l.Type == "response_item" && p.Type == "function_call" && p.Name == "update_plan":
		d.Plan = plan([]byte(p.Arguments))
	case l.Type == "response_item" && p.Type == "custom_tool_call" && p.Name == "exec":
		// The call is code; the last one in it is the list in effect.
		const call = "tools.update_plan("
		if at := strings.LastIndex(p.Input, call); at >= 0 {
			args, _ := literal(p.Input[at+len(call):])
			d.Plan = plan(args)
		}
	}
}

// plan reads the arguments of update_plan, empty and not nil when they are of
// another form: the list before it no longer holds.
func plan(args []byte) []Step {
	var in struct {
		Plan []struct {
			Step   string `json:"step"`
			Status string `json:"status"`
		} `json:"plan"`
	}
	steps := []Step{}
	if json.Unmarshal(args, &in) != nil {
		return steps
	}
	for _, s := range in.Plan {
		steps = append(steps, Step{s.Step, s.Status == "completed"})
	}
	return steps
}
