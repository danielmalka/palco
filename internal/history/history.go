// Package history keeps one JSON line per start, change and end of a session, in
// a file that is only ever added to. No argument, environment or conversation
// text is in it.
package history

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/danielmalka/palco/internal/platform"
)

// The results of a session. A running one has none.
const (
	OK          = "ok"
	Failed      = "falhou"
	Ended       = "encerrada" // by the owner
	Interrupted = "interrompida"
)

// maxLine is far above what a line of Palco takes; a longer one is skipped.
const maxLine = 64 << 10

// Entry is a session; the last line of an ID is the one that counts.
type Entry struct {
	ID      string `json:"id"`
	CLI     string `json:"cli"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Started int64  `json:"started"` // Unix time in milliseconds
	Ended   int64  `json:"ended,omitempty"`
	Result  string `json:"result,omitempty"`
	// What opening the session again takes. Lines of an older version have none.
	Dir     string `json:"dir,omitempty"`    // the whole folder
	Real    string `json:"real,omitempty"`   // where Dir led, when it was through a link
	Run     string `json:"run,omitempty"`    // the program or alias typed, without arguments
	Thread  string `json:"thread,omitempty"` // the conversation of the CLI
	Gen     int64  `json:"gen,omitempty"`    // when the background process started, in milliseconds
	Resumed bool   `json:"resumed,omitempty"`
}

// Log is the history file, written by the background process only.
type Log struct {
	path    string
	writing sync.Mutex // one line at a time
	mu      sync.Mutex
	mine    map[string]bool // sessions of this process: without an end, they run
}

// Open is the history of dir, which exists. The file is created by Append.
func Open(dir string) (*Log, error) {
	if dir == "" {
		return nil, errors.New("no folder for the history")
	}
	return &Log{path: filepath.Join(dir, "history.jsonl"), mine: map[string]bool{}}, nil
}

// Append adds the line of e.
func (l *Log) Append(e Entry) (err error) {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	l.writing.Lock()
	defer l.writing.Unlock()
	// Before the line can be read.
	l.mu.Lock()
	l.mine[e.ID] = true
	l.mu.Unlock()

	f, err := platform.OpenAppend(l.path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	// A line cut by a crash or a full disk must not swallow this one.
	if size := info.Size(); size > 0 {
		var last [1]byte
		if _, err := f.ReadAt(last[:], size-1); err != nil {
			return fmt.Errorf("read the end of the history: %w", err)
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// latest is the last line of every session.
func (l *Log) latest() (map[string]Entry, error) {
	f, err := platform.OpenOwned(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	last := map[string]Entry{}
	lines := bufio.NewReaderSize(f, maxLine)
	for long := false; ; {
		line, err := lines.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = true
			continue
		}
		var e Entry
		if !long && json.Unmarshal(bytes.TrimSpace(line), &e) == nil && e.ID != "" && e.Started > 0 {
			last[e.ID] = e
		}
		long = false
		if errors.Is(err, io.EOF) {
			return last, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// Pending is what was open when a process before the one of gen stopped, and was
// neither opened again nor dismissed: the newest first, at most limit, only the
// entries usable accepts.
func (l *Log) Pending(gen int64, limit int, usable func(Entry) bool) ([]Entry, error) {
	last, err := l.latest()
	if err != nil {
		return nil, err
	}
	var found []Entry
	for _, e := range last {
		if (e.Result == "" || e.Result == Interrupted) && !e.Resumed && e.Gen > 0 && e.Gen != gen && usable(e) {
			found = append(found, e)
		}
	}
	slices.SortFunc(found, newest)
	return found[:min(len(found), limit)], nil
}

func newest(a, b Entry) int {
	return cmp.Or(cmp.Compare(b.Started, a.Started), cmp.Compare(a.ID, b.ID))
}

// Search is the sessions whose title, project or CLI contains query, without
// telling cases apart, newest first and at most limit of them.
func (l *Log) Search(query string, limit int) ([]Entry, error) {
	last, err := l.latest()
	if err != nil || last == nil {
		return nil, err
	}

	query = fold(query)
	found := []Entry{}
	l.mu.Lock()
	for id, e := range last {
		if e.Result == "" && !l.mine[id] {
			e.Result = Interrupted
		}
		if slices.ContainsFunc([]string{e.Title, e.Project, e.CLI}, func(s string) bool {
			return strings.Contains(fold(s), query)
		}) {
			found = append(found, e)
		}
	}
	l.mu.Unlock()
	slices.SortFunc(found, newest)
	return found[:min(len(found), max(0, limit))], nil
}

// accents are the letters of Portuguese and its neighbours that carry one.
var accents = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n")

// fold is s without case or accents, whether they come in the letter or as
// marks after it.
func fold(s string) string {
	return accents.Replace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s))
}
