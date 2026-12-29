package codexsession

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/danielmalka/palco/internal/provider"
)

// calls follows the calls of the turn that have no answer yet.
type calls struct {
	open []openCall
	said string // the last commentary of the turn
	// unsure is that a call may be missing: part of the file was not read, or a
	// line cannot be. It ends with the turn.
	unsure bool
}

type openCall struct {
	id    string
	asked provider.Request
	read  bool
}

func (c *calls) take(line []byte) {
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			Type    string `json:"type"`
			Name    string `json:"name"`
			CallID  string `json:"call_id"`
			Input   string `json:"input"`
			Role    string `json:"role"`
			Phase   string `json:"phase"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"payload"`
	}
	if !json.Valid(line) {
		c.unsure = c.unsure || len(line) > 0
		return
	}
	// A field of another type, as an output that is a list, is left out.
	_ = json.Unmarshal(line, &l)
	p := l.Payload
	switch {
	case l.Type == "event_msg" && (p.Type == "task_started" || p.Type == "task_complete" || p.Type == "turn_aborted" || p.Type == "user_message"):
		*c = calls{}
	case l.Type != "response_item":
	case p.Type == "message" && p.Role == "user":
		c.said = ""
	case p.Type == "message" && p.Role == "assistant" && p.Phase == "commentary":
		var text []string
		for _, part := range p.Content {
			text = append(text, part.Text)
		}
		c.said = strings.TrimSpace(strings.Join(text, "\n"))
	case strings.HasSuffix(p.Type, "_call") && p.CallID != "":
		// Any call may be the one asked about; only this form is read.
		asked, ok := provider.Request{}, false
		if p.Type == "custom_tool_call" && p.Name == "exec" {
			asked, ok = readCall(p.Input)
		}
		asked.Key = p.CallID
		if ok && asked.Summary == "" {
			asked.Summary, asked.Said = c.said, c.said != ""
		}
		c.open = append(c.open, openCall{p.CallID, asked, ok})
	case strings.HasSuffix(p.Type, "_call_output"):
		c.open = slices.DeleteFunc(c.open, func(o openCall) bool { return o.id == p.CallID })
	}
}

// pending is what waits for an answer, nil when one of the calls cannot be read
// or may be missing: it may be the one being asked about.
func (c *calls) pending() (all []provider.Request) {
	if c.unsure {
		return nil
	}
	for _, o := range c.open {
		if !o.read {
			return nil
		}
		all = append(all, o.asked)
	}
	return all
}

// quoted reads the string written at the start of code, and where it ends; end
// is 0 when there is none.
func quoted(code string) (text string, end int) {
	if code == "" || !strings.ContainsRune("\"'`", rune(code[0])) {
		return "", 0
	}
	for i := 1; i < len(code); i++ {
		switch code[i] {
		case '\\':
			i++
		case code[0]:
			object, _ := literal("{s:" + code[:i+1] + "}")
			var in struct{ S string }
			if object == nil || json.Unmarshal(object, &in) != nil {
				return "", 0
			}
			return in.S, i + 1
		}
	}
	return "", 0
}

// readPatch reads the text of apply_patch, nil when it is of another form.
func readPatch(text string) (files []provider.FileChange) {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) < 3 || lines[0] != "*** Begin Patch" || lines[len(lines)-1] != "*** End Patch" {
		return nil
	}
	kind := ""
	for _, l := range lines[1 : len(lines)-1] {
		if header, path, ok := strings.Cut(l, " File: "); ok && (header == "*** Add" || header == "*** Update" || header == "*** Delete") {
			kind = header
			files = append(files, provider.FileChange{Path: path, RemovedUnknown: header == "*** Delete",
				Deleted: header == "*** Delete", Created: header == "*** Add"})
			continue
		}
		if len(files) == 0 {
			return nil
		}
		f := &files[len(files)-1]
		to, moved := strings.CutPrefix(l, "*** Move to: ")
		switch {
		case moved && kind == "*** Update":
			f.MovedTo = to
		case kind == "*** Update" && (strings.HasPrefix(l, "@@") || l == "*** End of File"):
		case kind == "*** Update" && l == "":
			f.Lines = append(f.Lines, " ")
		case kind != "*** Delete" && strings.HasPrefix(l, "+"):
			f.Lines = append(f.Lines, l)
			f.Added++
		case kind == "*** Update" && strings.HasPrefix(l, "-"):
			f.Lines = append(f.Lines, l)
			f.Removed++
		case kind == "*** Update" && strings.HasPrefix(l, " "):
			f.Lines = append(f.Lines, l)
		default:
			return nil
		}
	}
	return files
}

// Shells that read a command the way it is explained.
var usualShell = regexp.MustCompile(`^((/usr)?/bin/)?(ba|z)?sh$`)

// execCommand reads the arguments of exec_command. Each one that changes how
// the command runs is said; one not known makes the call unreadable.
func execCommand(in map[string]any) (r provider.Request, ok bool) {
	r.Tool, r.Kind = "exec_command", provider.RequestCommand
	note := func(text string) { r.Notes = append(r.Notes, text) }
	compact := func(v any) string {
		out, _ := json.Marshal(v)
		return string(out)
	}
	for _, key := range slices.Sorted(maps.Keys(in)) {
		v := in[key]
		s, text := v.(string)
		yes, boolean := v.(bool)
		switch key {
		case "cmd":
			r.Command, ok = s, text
		case "workdir":
			if !text {
				return r, false
			}
			r.Dir = s
		case "justification":
			if !text {
				return r, false
			}
			r.Summary = s
		case "yield_time_ms", "max_output_tokens": // of the answer only
		case "shell":
			if !text {
				return r, false
			}
			note("roda com o shell " + s)
			r.Raw = !usualShell.MatchString(s)
		case "login":
			if !boolean {
				return r, false
			}
			if !yes {
				note("roda sem os arquivos de login do shell")
			}
		case "tty":
			if !boolean {
				return r, false
			}
			if yes {
				note("roda num terminal interativo")
			}
		case "sandbox_permissions":
			switch s {
			case "require_escalated":
				note("pede para rodar fora da proteção do Codex")
			case "with_additional_permissions":
				note("pede permissões a mais na proteção do Codex")
			case "use_default":
			default:
				return r, false
			}
		case "additional_permissions":
			note("permissões a mais pedidas: " + compact(v))
		case "prefix_rule":
			list, ok := v.([]any)
			if !ok {
				return r, false
			}
			var words []string
			for _, w := range list {
				words = append(words, fmt.Sprint(w))
			}
			note("pede para liberar sem perguntar o que começar com: " + strings.Join(words, " "))
		default:
			return r, false
		}
	}
	return r, ok && r.Command != ""
}
