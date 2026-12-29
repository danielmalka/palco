package explain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The reader takes only what is on the list of the allowed: words of letters,
// digits and signs that mean nothing to a shell, quotes without expansions but
// $NAME, a backslash before a printable character, the operators ; && || | &
// and a few redirections. Anything else is not separated.

const (
	// punctuation is the ASCII that means nothing to a shell wherever it is;
	// "#", "~", "=", "!", "[", "]", "*" and "?" depend on where they are.
	punctuation = "%+,-./:@_^#~=!]"
	// endsWord are the characters that end a word outside quotes.
	endsWord = " \t\n;&|<>"
	// afterRedirect makes another operator of a redirection, in bash or in zsh.
	afterRedirect = "<>|&(!"
)

// zshRange is, in zsh, a wildcard for a number in that range: "<1-9>".
var zshRange = regexp.MustCompile(`^[0-9]*<[0-9]*-[0-9]*>`)

// lex cuts the line into tokens that cover every byte of it.
func lex(line string) ([]token, bool) {
	if len(line) > maxLine || !utf8.ValidString(line) {
		return nil, false
	}
	for _, r := range line {
		if r != '\n' && r != '\t' && !unicode.IsPrint(r) {
			return nil, false
		}
	}
	// Line breaks at the end run nothing.
	end := len(strings.TrimRight(line, " \t\n"))
	var toks []token
	for i := 0; i < len(line); {
		t := token{start: i}
		n := 1
		switch c := line[i]; {
		case c == ' ' || c == '\t' || c == '\n' && i >= end:
			t.kind = space
		case c == '\n':
			return nil, false
		case strings.HasPrefix(line[i:], "&>"):
			t.kind, n = redirect, 2
			if rest := line[i+n:]; rest != "" && strings.IndexByte(afterRedirect, rest[0]) >= 0 {
				return nil, false
			}
		case c == ';' || c == '&' || c == '|':
			t.kind = operator
			if i+1 < len(line) {
				switch two := line[i : i+2]; two {
				case "&&", "||":
					n = 2
				// "&!" and "&|" are, in zsh, one operator.
				case ";;", ";&", "|&", "&!", "&|":
					return nil, false
				}
			}
		case zshRange.MatchString(line[i:]):
			return nil, false
		case c == '<' || c == '>' || startsChannel(line[i:]):
			t.kind = redirect
			if n = redirectLen(line[i:]); n == 0 {
				return nil, false
			}
		default:
			value, size, ok := readWord(line[i:], &t)
			if !ok {
				return nil, false
			}
			t.value, n = value, size
		}
		t.text = line[i : i+n]
		toks = append(toks, t)
		i += n
	}
	return toks, true
}

// startsChannel reports digits right before a redirection: bash takes them for
// its channel, and not for a word.
func startsChannel(s string) bool {
	rest := strings.TrimLeft(s, "0123456789")
	return len(rest) < len(s) && rest != "" && (rest[0] == '<' || rest[0] == '>')
}

// redirectLen is the length of the allowed redirection that starts s, or 0.
func redirectLen(s string) int {
	rest := strings.TrimLeft(s, "0123456789")
	digits := len(s) - len(rest)
	// N>&M, and only as a whole word.
	if strings.HasPrefix(rest, ">&") {
		target := strings.TrimLeft(rest[2:], "0123456789")
		if len(target) == len(rest)-2 || target != "" && strings.IndexByte(" \t\n;&|", target[0]) < 0 {
			return 0
		}
		return len(s) - len(target)
	}
	n := 0
	switch channel := s[:digits]; {
	case strings.HasPrefix(rest, ">>") && (channel == "" || channel == "2"):
		n = digits + 2
	case strings.HasPrefix(rest, ">") && (channel == "" || channel == "2"), strings.HasPrefix(rest, "<") && channel == "":
		n = digits + 1
	default:
		return 0
	}
	if n < len(s) && strings.IndexByte(afterRedirect, s[n]) >= 0 {
		return 0
	}
	return n
}

// readWord reads one word as bash does, noting in t what it holds.
func readWord(s string, t *token) (value string, size int, ok bool) {
	// {} of find, and only as a whole word: elsewhere braces may expand.
	if strings.HasPrefix(s, "{}") && (len(s) == 2 || strings.IndexByte(endsWord, s[2]) >= 0) {
		return "{}", 2, true
	}
	var b strings.Builder
	var quote byte
	i := 0
loop:
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
				continue
			}
		case c == '\\':
			r, _ := utf8.DecodeRuneInString(s[i+1:])
			if i+1 == len(s) || !unicode.IsPrint(r) {
				return "", 0, false
			}
			i++
			if quote == '"' && strings.IndexByte("\"\\$`", s[i]) < 0 {
				b.WriteByte('\\')
			}
			c = s[i]
		case quote == '"':
			switch c {
			case '"':
				quote = 0
				continue
			case '`':
				return "", 0, false
			case '$':
				n, variable, ok := dollar(s[i:])
				if !ok {
					return "", 0, false
				}
				// zsh takes "[...]" after a name for an index, and ":x" for a
				// change of the value.
				// In zsh a letter of another alphabet goes on with the name.
				if rest := s[i+n:]; variable && (strings.HasPrefix(rest, "[") || s[i+1] != '{' && rest != "" && rest[0] >= 0x80 ||
					s[i+1] != '{' && len(rest) > 1 && rest[0] == ':' && (rest[1] == '&' || isNameByte(rest[1]))) {
					return "", 0, false
				}
				t.variable = t.variable || variable
				b.WriteString(s[i : i+n])
				i += n - 1
				continue
			}
		case c == '\'' || c == '"':
			quote = c
			continue
		case strings.IndexByte(endsWord, c) >= 0:
			break loop
		case c == '*' || c == '?' || c == '[':
			t.glob = true
		case c >= 0x80 || isNameByte(c):
		case strings.IndexByte(punctuation, c) < 0:
			return "", 0, false
		case c == '#' && i == 0:
			return "", 0, false
		// ~name is a folder of another user; =name, in zsh, a path.
		case c == '~' && (i == 0 || s[i-1] == '=' || s[i-1] == ':') && i+1 < len(s) && strings.IndexByte(endsWord+"/:", s[i+1]) < 0:
			return "", 0, false
		case c == '=' && i == 0 && len(s) > 1 && strings.IndexByte(endsWord, s[1]) < 0:
			return "", 0, false
		}
		b.WriteByte(c)
	}
	return b.String(), i, quote == 0
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// dollar reads a "$" inside double quotes: $NAME, ${NAME} or a "$" that stands
// for itself. ok is false for any other expansion.
func dollar(s string) (size int, variable, ok bool) {
	name := func(from int) int {
		n := from
		for n < len(s) && isNameByte(s[n]) {
			n++
		}
		if n > from && s[from] >= '0' && s[from] <= '9' {
			return from
		}
		return n
	}
	switch {
	// "+", "=", "^" and "~" start an expansion of zsh.
	case len(s) == 1 || strings.IndexByte("\" %,./:|&;<>)]}", s[1]) >= 0:
		return 1, false, true
	case s[1] == '{':
		if n := name(2); n > 2 && n < len(s) && s[n] == '}' {
			return n + 1, true, true
		}
	default:
		if n := name(1); n > 1 {
			return n, true, true
		}
	}
	return 0, false, false
}

// Programs whose next words name the program that runs.
var runners = []string{"sudo", "doas", "env", "command", "nohup", "time", "nice", "exec", "xargs"}

// plainProgram reports that what runs is written: no wildcard or variable in
// the place of the program.
func plainProgram(words []*token) bool {
	for len(words) > 0 && isAssignment(words[0].text) {
		words = words[1:]
	}
	if len(words) == 0 {
		return true
	}
	// Words that zsh, or bash, read as something else than a program.
	// "%x" at the start is, in zsh, a job to bring to the front; "1=x" and
	// "é=x" are assignments to it and not to bash.
	name, _, assigns := strings.Cut(words[0].text, "=")
	assigns = assigns && strings.IndexFunc(strings.TrimSuffix(name, "+"), func(r rune) bool {
		return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) < 0
	if reserved[words[0].text] || words[0].value == "-" || words[0].value == "" || assigns || strings.HasPrefix(words[0].value, "%") {
		return false
	}
	written := func(w *token) bool { return !w.variable && (!w.glob || w.value == "[") }
	if !slices.Contains(runners, words[0].value[strings.LastIndexByte(words[0].value, '/')+1:]) {
		return written(words[0])
	}
	return !slices.ContainsFunc(words, func(w *token) bool { return !written(w) })
}

// expands reports an expansion that may run something, or build words that are
// not in the line.
func expands(line string) bool {
	var quote byte
	word := 0 // where the braces open, plus one
	brace := false
	for i := 0; i < len(line); i++ {
		c, next := line[i], byte(0)
		if i+1 < len(line) {
			next = line[i+1]
		}
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			i++
		case c == '`':
			return true
		case c == '$':
			switch {
			case next == '(' || next == '[':
				return true
			case next == '{':
				end := i + 2
				for end < len(line) && isNameByte(line[end]) {
					end++
				}
				if quote == 0 || end == i+2 || end == len(line) || line[end] != '}' {
					return true
				}
			case quote == 0 && next == '\'':
				return true
			case quote == 0 && (isNameByte(next) || next != 0 && strings.IndexByte("@*#?!$-", next) >= 0):
				return true
			case quote == '"' && next == '@':
				return true
			case quote == '"' && next >= '0' && next <= '9':
				return true
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case (c == '<' || c == '>') && next == '(':
			return true
		case strings.IndexByte(endsWord, c) >= 0:
			word, brace = 0, false
		case c == '{':
			word = i + 1
		case word > 0 && (c == ',' || c == '.' && next == '.'):
			brace = true
		case c == '}' && brace:
			return true
		}
	}
	return false
}
