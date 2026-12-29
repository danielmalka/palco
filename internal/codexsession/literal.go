package codexsession

import "bytes"

// literal turns the object written at the start of code into JSON: keys without
// quotes, any kind of quotes and trailing commas. It returns nil for what it
// cannot read, such as a variable in place of a value. end is where the object
// ends in code.
func literal(code string) (object []byte, end int) {
	var out []byte
	depth := 0
	for i := 0; i < len(code); i++ {
		switch c := code[i]; {
		case c == '"' || c == '\'' || c == '`':
			out = append(out, '"')
			for i++; i < len(code) && code[i] != c; i++ {
				switch b := code[i]; {
				case b == '\\' && i+1 < len(code):
					i++
					if code[i] != '\'' && code[i] != '`' {
						out = append(out, '\\')
					}
					out = append(out, code[i])
				case b == '"':
					out = append(out, '\\', '"')
				case b == '\n':
					out = append(out, '\\', 'n')
				case c == '`' && b == '$' && i+1 < len(code) && code[i+1] == '{':
					return nil, 0
				default:
					out = append(out, b)
				}
			}
			out = append(out, '"')
		case c == '{' || c == '[':
			depth++
			out = append(out, c)
		case c == '}' || c == ']':
			if kept := bytes.TrimRight(out, " \t\r\n"); bytes.HasSuffix(kept, []byte(",")) {
				out = kept[:len(kept)-1]
			}
			out = append(out, c)
			if depth--; depth <= 0 {
				return out, i + 1
			}
		case isName(c):
			end := i
			for end < len(code) && isName(code[end]) {
				end++
			}
			next := end
			for next < len(code) && (code[next] == ' ' || code[next] == '\n' || code[next] == '\t' || code[next] == '\r') {
				next++
			}
			if next < len(code) && code[next] == ':' {
				out = append(append(append(out, '"'), code[i:end]...), '"')
			} else {
				out = append(out, code[i:end]...) // a number, or what JSON refuses
			}
			i = end - 1
		default:
			out = append(out, c)
		}
	}
	return nil, 0
}

func isName(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
