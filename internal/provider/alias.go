package provider

import (
	"errors"
	"regexp"
	"strings"
)

// ErrShellFeature is returned for an alias that only a shell can run.
var ErrShellFeature = errors.New("the alias needs a shell")

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\[[^]]*\])?\+?=`)

// SplitAlias reads the text of a shell alias as the arguments it stands for,
// with home for "~". One that a shell would do more with than quotes, a
// backslash and "~" is refused whole, never run in part.
func SplitAlias(text, home string) ([]string, error) {
	text = strings.Trim(text, " \t\n")
	if assignment.MatchString(text) {
		return nil, ErrShellFeature
	}
	var quote rune
	escape, start := false, true // start of a word
	for i, r := range text {
		blank := false
		switch {
		case escape:
			if r == '\n' {
				return nil, ErrShellFeature
			}
			escape = false
		case quote == '\'':
			if r == quote {
				quote = 0
			}
		case r == '\\':
			escape = true
		case quote == '"':
			if r == '$' || r == '`' {
				return nil, ErrShellFeature
			}
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case strings.ContainsRune(";|&<>()$`\n*?[{", r),
			start && (r == '#' || r == '='),
			// "~name" is another user's folder.
			start && r == '~' && i+1 < len(text) && !strings.ContainsRune("/ \t", rune(text[i+1])):
			return nil, ErrShellFeature
		default:
			blank = r == ' ' || r == '\t'
		}
		start = blank
	}
	return split(text, home)
}
