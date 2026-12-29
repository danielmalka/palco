package explain

import "strings"

// loose cuts any text, however broken, into words, ";" between commands, ">"
// and a backtick. With quotes, $'...' keeps the quote that marks it, comments
// are left out, and open tells of a quote with no end.
func loose(line string, quotes bool) (words []string, open bool) {
	var out []string
	var w []byte
	var quote byte
	end := func() {
		if len(w) > 0 {
			out, w = append(out, string(w)), w[:0]
		}
	}
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && quote != '\'':
			if quotes && i+1 < len(line) {
				i++
				w = append(w, literalByte(line[i], '\''))
			}
		case c == '\'' || c == '"':
			if quotes && quote == 0 && c == '\'' && i > 0 && line[i-1] == '$' {
				w = append(w, c)
			}
			if quotes && quote == 0 {
				quote = c
			} else if quote == c {
				quote = 0
			} else if quotes {
				w = append(w, c)
			}
		case quote != 0:
			w = append(w, literalByte(c, quote))
		case c == '>':
			end()
			out = append(out, ">")
			if i+1 < len(line) && line[i+1] == '|' {
				i++
			}
		case c == '&' && (i > 0 && (line[i-1] == '>' || line[i-1] == '<') || i+1 < len(line) && line[i+1] == '>'):
		case c == '`':
			end()
			out = append(out, "`", ";")
		case strings.IndexByte(";&|()\n", c) >= 0:
			end()
			out = append(out, ";")
			// One "|" alone, or "|&", is a pipe; "||" is not.
			if c == '|' && (i == 0 || line[i-1] != '|') && (i+1 == len(line) || line[i+1] != '|') {
				out = append(out, "|")
				if i+1 < len(line) && line[i+1] == '&' {
					i++
				}
			}
		case strings.IndexByte(" \t\r\v\f\x00<", c) >= 0:
			end()
		default:
			w = append(w, c)
		}
	}
	end()
	return out, quote != 0
}

// startsWord reports that what is before position i ends a word.
func startsWord(line string, i int) bool {
	return i == 0 || strings.IndexByte(" \t\n;&|()<>", line[i-1]) >= 0
}

// literalByte hides from the search for expansions a sign that quotes make
// stand for itself.
func literalByte(c, quote byte) byte {
	// An escaped or quoted ";", as find takes, ends no command.
	if strings.IndexByte("*?[{;|", c) >= 0 || c == '$' && quote == '\'' {
		return 0x1f
	}
	return c
}
