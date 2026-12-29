package codexsession

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/danielmalka/palco/internal/provider"
)

// The call Codex writes is code. One call of one tool with its value written in
// full is read, and around it only what cannot do anything: anything else may do
// what the text does not say.
const ident = `[A-Za-z_$][\w$]*`

var (
	// A constant with the text of a patch, to be passed by its name.
	constant = regexp.MustCompile(`^\s*const\s+(` + ident + `)\s*=\s*`)
	// The call, its answer kept in a name or written out at once.
	kept    = regexp.MustCompile(`^\s*(?:(?:const|let|var)\s+` + ident + `\s*=\s*)?await\s+tools\.(exec_command|apply_patch)\(\s*`)
	written = regexp.MustCompile(`^\s*text\(\s*await\s+tools\.(exec_command|apply_patch)\(\s*`)
	closed  = regexp.MustCompile(`^\s*\)`)
	ended   = regexp.MustCompile(`^\s*;?`)
	shown   = regexp.MustCompile(`^\s*text\(\s*`)
	dotted  = regexp.MustCompile(`^` + ident + `(?:\.` + ident + `)*`)
)

func readCall(code string) (r provider.Request, ok bool) {
	// skip takes what re finds at the start of the code.
	skip := func(re *regexp.Regexp) []string {
		m := re.FindStringSubmatch(code)
		if m != nil {
			code = code[len(m[0]):]
		}
		return m
	}
	name, value := "", ""
	if m := constant.FindStringSubmatch(code); m != nil {
		rest := code[len(m[0]):]
		// Anything but a string is not a constant of this form; it may be the call.
		if s, end := quoted(rest); end > 0 {
			name, value, code = m[1], s, rest[end:]
			skip(ended)
		}
	}
	parentheses := 1
	m := skip(kept)
	if m == nil {
		m, parentheses = skip(written), 2
	}
	if m == nil {
		return r, false
	}
	tool, text, end := m[1], "", 0
	switch {
	case name != "": // the constant, and only it, goes to the only call
		if tool != "apply_patch" || dotted.FindString(code) != name {
			return r, false
		}
		text, end = value, len(name)
	case tool == "apply_patch":
		if text, end = quoted(code); end == 0 {
			return r, false
		}
	default:
		if !strings.HasPrefix(code, "{") {
			return r, false
		}
		var object []byte
		var in map[string]any
		object, end = literal(code)
		if object == nil || json.Unmarshal(object, &in) != nil {
			return r, false
		}
		if r, ok = execCommand(in); !ok {
			return r, false
		}
	}
	code = code[end:]
	for range parentheses {
		if skip(closed) == nil {
			return r, false
		}
	}
	skip(ended)
	for skip(shown) != nil {
		n := inert(code)
		if n == 0 {
			return r, false
		}
		code = code[n:]
		if skip(closed) == nil {
			return r, false
		}
		skip(ended)
	}
	if strings.TrimSpace(code) != "" {
		return r, false
	}
	if tool == "apply_patch" {
		r.Tool, r.Kind = tool, provider.RequestEdit
		r.Files = readPatch(text)
		return r, r.Files != nil
	}
	return r, true
}

// inert is the length of the value at the start of code that runs nothing: a
// name with dots, a string, or a template that puts in only such names; 0 when
// it is none.
func inert(code string) int {
	if !strings.HasPrefix(code, "`") {
		if _, end := quoted(code); end > 0 {
			return end
		}
		return len(dotted.FindString(code))
	}
	for i := 1; i < len(code); i++ {
		switch {
		case code[i] == '\\':
			i++
		case code[i] == '`':
			return i + 1
		case strings.HasPrefix(code[i:], "${"):
			n := len(dotted.FindString(code[i+2:]))
			if n == 0 || !strings.HasPrefix(code[i+2+n:], "}") {
				return 0
			}
			i += 2 + n
		}
	}
	return 0
}
