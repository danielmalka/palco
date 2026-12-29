package provider

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Kinds of a Request, the same as in the protocol.
const (
	RequestCommand = "command"
	RequestEdit    = "edit"
	RequestOther   = "other"
)

// Request is something a program asks the owner to approve.
type Request struct {
	Tool, Kind, Command, Dir, Summary string
	Files                             []FileChange
	Cut, Said, Raw                    bool
	Notes                             []string
	// Key is the same for the request and for the run of the tool it asked for.
	Key string
	// Transcript is the file of the conversation, where the summary is looked
	// for; empty when what is there may not be about this request.
	Transcript string
}

// FileChange is what an edit does to one file.
type FileChange struct {
	Path                string
	Lines               []string // starting with " ", "+" or "-"
	Added, Removed      int
	RemovedUnknown, All bool
	Deleted, Created    bool
	MovedTo             string
}

type toolHook struct {
	Event      string         `json:"hook_event_name"`
	Tool       string         `json:"tool_name"`
	Input      map[string]any `json:"tool_input"`
	Dir        string         `json:"cwd"`
	Transcript string         `json:"transcript_path"`
	Agent      string         `json:"agent_id"`
}

func parseToolHook(input []byte, event string) (h toolHook, ok bool) {
	if !json.Valid(input) {
		return h, false
	}
	// A field of another type is left out, and the others are still read.
	_ = json.Unmarshal(input, &h)
	return h, h.Event == event && h.Tool != ""
}

func (h toolHook) key() string {
	// Marshal writes the fields of a map in order: the same input, the same key.
	input, err := json.Marshal(h.Input)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(append([]byte(h.Tool+"\x00"), input...))
	return hex.EncodeToString(sum[:])
}

// ParseRequestHook reads the input of a PermissionRequest hook of Claude Code.
// A tool or an input of a form not known is told by its name only.
func ParseRequestHook(input []byte) (Request, bool) {
	h, ok := parseToolHook(input, "PermissionRequest")
	if !ok {
		return Request{}, false
	}
	r := Request{Tool: h.Tool, Kind: RequestOther, Dir: h.Dir, Key: h.key()}
	// The transcript of the session is of the main agent, not of a subagent.
	if h.Agent == "" {
		r.Transcript = h.Transcript
	}
	text := func(name string) (string, bool) { s, ok := h.Input[name].(string); return s, ok }
	path, hasPath := text("file_path")
	switch h.Tool {
	case "Bash":
		if command, ok := text("command"); ok && command != "" {
			r.Kind, r.Command = RequestCommand, command
			r.Summary, _ = text("description")
			r.Notes = bashNotes(h.Input)
		}
	case "Edit":
		from, ok1 := text("old_string")
		to, ok2 := text("new_string")
		if hasPath && ok1 && ok2 {
			f := diff(from, to)
			f.Path = path
			f.All, _ = h.Input["replace_all"].(bool)
			r.Kind, r.Files = RequestEdit, []FileChange{f}
		}
	case "Write":
		if content, ok := text("content"); hasPath && ok {
			f := diff("", content)
			f.Path, f.RemovedUnknown = path, true
			r.Kind, r.Files = RequestEdit, []FileChange{f}
		}
	}
	return r, true
}

// bashNotes says what of the input of Bash changes how the command runs.
func bashNotes(input map[string]any) (notes []string) {
	for _, key := range slices.Sorted(maps.Keys(input)) {
		switch key {
		case "command", "description", "timeout":
		case "run_in_background":
			if input[key] != false {
				notes = append(notes, "roda em segundo plano")
			}
		case "dangerouslyDisableSandbox":
			if input[key] != false {
				notes = append(notes, "pede para rodar fora da proteção (sandbox) do Claude Code")
			}
		default:
			notes = append(notes, "tem um campo que o Palco não conhece, confira na sessão: "+key)
		}
	}
	return notes
}

// diff leaves out the lines that are equal at the start and at the end; the rest
// leaves and comes. The program tells no line numbers.
func diff(from, to string) (f FileChange) {
	old, now := lines(from), lines(to)
	for len(old) > 0 && len(now) > 0 && old[0] == now[0] {
		old, now = old[1:], now[1:]
	}
	for len(old) > 0 && len(now) > 0 && old[len(old)-1] == now[len(now)-1] {
		old, now = old[:len(old)-1], now[:len(now)-1]
	}
	for _, l := range old {
		f.Lines = append(f.Lines, "-"+strings.TrimSuffix(l, "\n"))
	}
	for _, l := range now {
		f.Lines = append(f.Lines, "+"+strings.TrimSuffix(l, "\n"))
	}
	f.Removed, f.Added = len(old), len(now)
	return f
}

// lines keeps the newline of each, so that one gained or lost at the end shows.
func lines(s string) []string {
	return slices.DeleteFunc(strings.SplitAfter(s, "\n"), func(l string) bool { return l == "" })
}

// The hooks that tell that a request was answered: the tool ran, failed or was
// denied. A question the owner refuses has none: the state tells.
var answeredEvents = []string{"PostToolUse", "PostToolUseFailure", "PermissionDenied"}

// ParseAnsweredHook is the key of the request that one of answeredEvents tells
// is answered.
func ParseAnsweredHook(input []byte) (string, bool) {
	for _, event := range answeredEvents {
		if h, ok := parseToolHook(input, event); ok {
			return h.key(), true
		}
	}
	return "", false
}

// LastSaid is the last text of the agent in the end of a transcript of Claude
// Code, written since the owner last spoke; empty when there is none.
func LastSaid(tail []byte) string {
	all := bytes.Split(tail, []byte("\n"))
	for _, line := range slices.Backward(all) {
		var l struct {
			Type      string `json:"type"`
			Sidechain bool   `json:"isSidechain"`
			Message   struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &l) != nil || l.Sidechain || l.Type != "assistant" && l.Type != "user" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(l.Message.Content, &blocks) != nil {
			if l.Type == "user" {
				return "" // what the owner typed: what comes before is of another turn
			}
			continue
		}
		for _, b := range slices.Backward(blocks) {
			switch {
			case l.Type == "user" && b.Type != "tool_result":
				return ""
			case l.Type == "assistant" && b.Type == "text" && strings.TrimSpace(b.Text) != "":
				return strings.TrimSpace(b.Text)
			}
		}
	}
	return ""
}

// approvalEvent is the hook that tells what waits for approval.
const approvalEvent = "PermissionRequest"

// Asks reports whether Palco added its approval hooks to the command line given
// to it. Only the settings that Palco added are read, never what the owner typed.
func Asks(given, launched []string) bool {
	// Launch puts "--settings" and its value right after the program.
	if len(launched) != len(given)+2 || launched[1] != "--settings" {
		return false
	}
	var added struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	return json.Unmarshal([]byte(launched[2]), &added) == nil && added.Hooks[approvalEvent] != nil
}

// skipsPermissions reports that the command line turns the questions off: there
// is nothing to show, and nothing is added for it.
func skipsPermissions(argv []string) bool {
	for i := 1; i < len(argv) && argv[i] != "--"; i++ {
		name, value, joined := strings.Cut(argv[i], "=")
		switch name {
		case "--dangerously-skip-permissions":
			return true
		case "--permission-mode":
			if !joined && i+1 < len(argv) {
				value = argv[i+1]
			}
			if value == "bypassPermissions" {
				return true
			}
		}
	}
	return false
}
