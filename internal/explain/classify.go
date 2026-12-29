package explain

import (
	"path"
	"slices"
	"strings"
)

// classify gives a kind and a note to each word of one simple command, which
// may start with assignments.
func classify(words []*token) {
	for len(words) > 0 && isAssignment(words[0].text) {
		words[0].part, words[0].note = "atribuição", "define uma variável usada pelo comando"
		words = words[1:]
	}
	runs(words)
}

// runs is classify of what starts with the name of a program.
func runs(words []*token) {
	if len(words) == 0 {
		return
	}
	name := words[0].value
	// Only a system folder keeps the meaning of the name: ./rm is another program.
	switch dir, base := path.Split(name); dir {
	case "/bin/", "/sbin/", "/usr/bin/", "/usr/sbin/", "/usr/local/bin/":
		name = base
	}
	p, found := programs[name]
	if !found {
		unknown(words)
		return
	}
	words[0].part, words[0].note = "programa", p.note
	arguments(p, words[1:])
}

func unknown(words []*token) {
	for _, w := range words {
		w.part, w.note = "desconhecida", unknownNote
	}
}

func arguments(p program, words []*token) {
	// lost: after an option with no rule, a word may be its value.
	lost, options := false, true
	var positional []*token
	seen := 0
	for i := 0; i < len(words); i++ {
		w := words[i]
		v := w.value
		if options && len(v) > 1 && v[0] == '-' {
			if v == "--" {
				w.part, w.note, options = "opção", "fim das opções", false
				continue
			}
			note, mode := p.option(v)
			switch mode {
			case noRule:
				unknown(words[i : i+1])
				lost = true
				continue
			case takesValue:
				w.joined = true
				i++
			case hidesRest:
				w.part, w.note = "opção", note
				// find -exec ends at ";", or at "+" right after "{}"; any other
				// takes all that is left, as does one with no end.
				end := len(words)
				if slices.Contains(execs, v) {
					for j := i + 1; j < len(words); j++ {
						if words[j].value == ";" || words[j].value == "+" && j > i+1 && words[j-1].value == "{}" {
							end = j + 1
							break
						}
					}
				}
				unknown(words[i+1 : end])
				i = end - 1
				continue
			}
			w.part, w.note = "opção", note
			continue
		}
		if p.wraps {
			if lost {
				unknown(words[i:])
				return
			}
			if p.assigns && isAssignment(w.text) {
				w.part, w.note = "atribuição", "define uma variável para o comando"
				// env takes what comes after it for the program, "-x" included.
				options = false
				continue
			}
			// After any other runner, NAME=value is the file that runs.
			runs(words[i:])
			return
		}
		if p.plus && len(v) > 1 && v[0] == '+' { // it undoes an option of a shell
			unknown(words[i : i+1])
			lost = true
			continue
		}
		if v == "-" {
			unknown(words[i : i+1])
			continue
		}
		if p.subs != nil {
			sub, found := p.subs[v]
			if !found || lost {
				unknown(words[i:])
				return
			}
			w.part, w.note = "subcomando", sub.note
			p, seen, positional = sub, 0, nil
			continue
		}
		if lost || len(p.args) == 0 {
			unknown(words[i : i+1])
			continue
		}
		a := p.args[min(seen, len(p.args)-1)]
		seen++
		w.part, w.note = a.kind, a.note
		positional = append(positional, w)
		if p.after != (argument{}) {
			for _, rest := range words[i+1:] {
				rest.part, rest.note = p.after.kind, p.after.note
				if p.after.kind == "desconhecida" {
					rest.note = unknownNote
				}
			}
			break
		}
	}
	if p.last != "" && !lost && len(positional) > 1 {
		positional[len(positional)-1].note = p.last
	}
	if p.expression {
		expression(words)
	}
}

// The options of find that run a program, and those that act on what is found.
var (
	execs   = []string{"-exec", "-execdir", "-ok", "-okdir"}
	actions = append([]string{"-delete", "-print", "-print0", "-printf", "-fprint", "-fprint0", "-fprintf", "-ls", "-fls", "-prune", "-quit"}, execs...)
	filters = []string{"-name", "-iname", "-type", "-path", "-mtime", "-newer"}
	// What changes the meaning of the filters around it.
	joiners = []string{"-o", "-or", "-not", "!", "(", ")", ","}
)

// expression corrects the notes of what find reads from left to right: a filter
// limits only the actions after it, and no path comes after the first of them.
func expression(words []*token) {
	joined := slices.ContainsFunc(words, func(w *token) bool { return slices.Contains(joiners, w.value) })
	acted, started := false, false
	for _, w := range words {
		started = started || strings.HasPrefix(w.value, "-") || slices.Contains(joiners, w.value)
		switch {
		case w.part == "opção" && slices.Contains(filters, w.value) && acted:
			w.note = afterAction
		case w.part == "opção" && slices.Contains(filters, w.value) && joined:
			w.note = "filtro combinado com -o ou negação: confira na sessão"
		case w.value == "!":
			// Not an operator of the shell, which would end the command.
			w.part, w.note = "opção", "inverte a condição seguinte"
		case w.part == "caminho" && started:
			w.part, w.note = "desconhecida", unknownNote
		}
		acted = acted || slices.Contains(actions, w.value)
	}
}

type mode int

const (
	noRule mode = iota
	flag
	takesValue // the next word is its value
	hidesRest  // what follows is another program's text
)

// option finds the rule of an option. In the tables a key ending in "=" takes a
// value, one ending in "!" hides what follows, and "-#" is any number.
func (p program) option(v string) (string, mode) {
	if n, ok := p.opts[v]; ok {
		return n, flag
	}
	if n, ok := p.opts[v+"="]; ok {
		return n, takesValue
	}
	if n, ok := p.opts[v+"!"]; ok {
		return n, hidesRest
	}
	if k, _, ok := strings.Cut(v, "="); ok {
		if n, ok := p.opts[k+"="]; ok {
			return n, flag
		}
		return "", noRule
	}
	if v[1] == '-' || len(v) < 3 {
		if n, ok := p.opts["-#"]; ok && isNumber(v[1:]) {
			return n, flag
		}
		return "", noRule
	}
	if n, ok := p.opts["-#"]; ok && isNumber(v[1:]) {
		return n, flag
	}
	if n, ok := p.opts[v[:2]+"="]; ok && isNumber(v[2:]) {
		return n, flag
	}
	// Combined short options, explained only when every letter has a rule.
	// A long one has few letters; a longer word is not worth reading.
	if len(v) > 8 {
		return "", noRule
	}
	var notes []string
	for i := 1; i < len(v); i++ {
		k, m := "-"+v[i:i+1], flag
		n, ok := p.opts[k]
		if !ok && i == len(v)-1 {
			if n, ok = p.opts[k+"="]; ok {
				m = takesValue
			} else if n, ok = p.opts[k+"!"]; ok {
				m = hidesRest
			}
		}
		if !ok {
			return "", noRule
		}
		notes = append(notes, n)
		if i == len(v)-1 {
			return strings.Join(notes, "; "), m
		}
	}
	return "", noRule
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// isAssignment reports whether a word, as written, is NAME=value.
func isAssignment(s string) bool {
	name, _, ok := strings.Cut(s, "=")
	name = strings.TrimSuffix(name, "+")
	if !ok || name == "" || name[0] >= '0' && name[0] <= '9' {
		return false
	}
	return strings.Trim(name, "_abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") == ""
}

// afterAction is the note of a filter of find that limits nothing done before.
const afterAction = "filtro depois da ação: não limita o que veio antes"
