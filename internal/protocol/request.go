package protocol

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Messages about what a session waits to be approved. Palco shows it and never
// answers it: the owner does, in the program.
const (
	// TypeAsked is sent by a hook inside the session of ID, with the Request
	// its program is about to ask about, or with the key of one Answered. It
	// needs no hello and gets no reply.
	TypeAsked = "asked"
	// TypeRequest asks for the requests of the session of ID. The reply has the
	// same type and ID, and Requests, oldest first, none when it is not waiting.
	TypeRequest = "request"
)

// Kinds of a Request.
const (
	RequestCommand = "command"
	RequestEdit    = "edit"
	RequestOther   = "other"
)

// Request is something a program asks the owner to approve. It is only ever
// kept in memory.
type Request struct {
	Tool    string       `json:"tool"`
	Kind    string       `json:"kind"`
	Command string       `json:"command,omitempty"` // may have several lines
	Dir     string       `json:"dir,omitempty"`     // where the command runs
	Summary string       `json:"summary,omitempty"` // empty when not told
	Files   []FileChange `json:"files,omitempty"`
	Cut     bool         `json:"cut,omitempty"`     // not whole
	Long    bool         `json:"long,omitempty"`    // the command is not whole
	Altered bool         `json:"altered,omitempty"` // had characters that hide, replaced
	Key     string       `json:"key,omitempty"`     // matches the answer to it
	At      int64        `json:"at,omitempty"`      // Unix time in milliseconds
	// Said is that Summary is what the agent wrote, not what the program told.
	Said bool `json:"said,omitempty"`
	// Notes are fixed texts about how the command is run.
	Notes []string `json:"notes,omitempty"`
	Raw   bool     `json:"raw,omitempty"` // of another shell: not to be separated
	// Deletes is how many files the edit removes, those cut out of Files
	// included.
	Deletes int `json:"deletes,omitempty"`
	// Lookalike is that a Latin word has letters of another alphabet.
	Lookalike bool `json:"lookalike,omitempty"`
}

// FileChange is what an edit does to one file.
type FileChange struct {
	Path string `json:"path"`
	// Each line starts with " ", "+" or "-".
	Lines   []string `json:"lines,omitempty"`
	Added   int      `json:"added,omitempty"`
	Removed int      `json:"removed,omitempty"`
	// RemovedUnknown is that the program did not tell what leaves.
	RemovedUnknown bool `json:"removed_unknown,omitempty"`
	All            bool `json:"all,omitempty"` // every occurrence is changed
	// What happens to the file itself, when the program tells.
	Deleted bool   `json:"deleted,omitempty"`
	Created bool   `json:"created,omitempty"`
	MovedTo string `json:"moved_to,omitempty"`
}

// Reveal marks what a terminal would not show, or would show as something else
// such as nothing or a plain space, so that no character of what runs leaves in
// silence. Tabs and emoji stay. It reports whether anything was marked.
func Reveal(s string) (string, bool) {
	var b strings.Builder
	marked := false
	var last rune // the one before, emoji selectors aside
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		next, _ := utf8.DecodeRuneInString(s[i:])
		// Tags only as those of the three flags that exist: any other run of them
		// is invisible text.
		if r == 0x1f3f4 {
			for _, tags := range flags {
				if strings.HasPrefix(s[i:], tags) {
					b.WriteRune(r)
					b.WriteString(tags)
					i += len(tags)
					r = 0
					break
				}
			}
			if r == 0 {
				last = 0x1f3f4
				continue
			}
		}
		switch {
		case r == utf8.RuneError && n == 1:
			b.WriteString("‹?›")
		case r == '\r':
			b.WriteString("␍")
		case r == '\t' || r == 0x200d && pictured(last) && pictured(next) ||
			(r == 0xfe0f || r == 0xfe0e) && (pictured(last) || next == 0x20e3):
			b.WriteRune(r)
			continue // last stays
		case !unicode.IsGraphic(r) || unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) ||
			r != ' ' && unicode.Is(unicode.Zs, r) || r == 0x2800:
			fmt.Fprintf(&b, "‹U+%04X›", r)
		default:
			b.WriteRune(r)
			last = r
			continue
		}
		marked, last = true, 0
	}
	return b.String(), marked
}

// The tags of England, Scotland and Wales, each ended.
var flags = []string{tagged("gbeng"), tagged("gbsct"), tagged("gbwls")}

func tagged(region string) string {
	var b strings.Builder
	for _, r := range region {
		b.WriteRune(0xe0000 + r)
	}
	b.WriteRune(0xe007f)
	return b.String()
}

// Words after which the next one is still the program.
var runners = []string{"sudo", "doas", "env", "command", "nohup", "time", "nice", "exec", "xargs"}

// LookalikeName reports a program or an option written whole in an alphabet that
// looks like the Latin one. What is inside quotes is text, and is left.
func LookalikeName(line string) bool {
	var quote rune
	var word []rune // the unquoted runes of the word being read
	program, escaped := true, false
	// end judges the word read and reports it.
	end := func() bool {
		w := string(word)
		word = word[:0]
		if w == "" {
			return false
		}
		option := strings.HasPrefix(w, "-")
		if !program && !option {
			return false
		}
		if program && !option && !strings.Contains(w, "=") {
			program = slices.Contains(runners, w)
		}
		letters := false
		for _, r := range w {
			if !unicode.IsLetter(r) {
				continue
			}
			if !unicode.In(r, unicode.Cyrillic, unicode.Greek, unicode.Armenian, unicode.Cherokee, unicode.Coptic) {
				return false
			}
			letters = true
		}
		return letters
	}
	for _, r := range line {
		switch {
		case escaped:
			escaped = false
			word = append(word, r)
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\\':
			escaped = true
		case r == '\'' || r == '"':
			quote = r
		case strings.ContainsRune(" \t\n;&|()", r):
			if end() {
				return true
			}
			program = program || !strings.ContainsRune(" \t", r)
		default:
			word = append(word, r)
		}
	}
	return end()
}

// pictured reports a rune that an emoji selector or joiner may follow.
func pictured(r rune) bool {
	return r > 0x7f && unicode.In(r, unicode.So, unicode.Sk, unicode.Sm, unicode.Po)
}

// Lookalike reports a word that reads as Latin and is not all of it: letters of
// an alphabet that looks alike mixed in, or letters of another width or style.
func Lookalike(s string) bool {
	latin, other := false, false
	for _, r := range s {
		switch {
		case r >= 0xff21 && r <= 0xff3a || r >= 0xff41 && r <= 0xff5a || r >= 0x1d400 && r <= 0x1d7ff:
			return true
		case unicode.Is(unicode.Latin, r):
			latin = true
		case unicode.In(r, unicode.Cyrillic, unicode.Greek, unicode.Armenian, unicode.Cherokee, unicode.Coptic):
			other = true
		case !unicode.IsLetter(r) && !unicode.IsMark(r):
			latin, other = false, false // the word ended
		}
		if latin && other {
			return true
		}
	}
	return false
}
