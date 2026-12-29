// Package explain separates and explains a command line by fixed rules. It
// runs nothing, and what it has no rule for it calls unknown.
package explain

import "slices"

// Part is a piece of a command line, in its order; the texts together are the command.
type Part struct {
	Text, Kind, Note string
	Danger           bool // the part causes one of the Dangers
}

const (
	// maxLine is the longest line that is separated.
	maxLine = 64 << 10

	unknownNote = "desconhecida: confira na sessão"
)

var redirects = map[string]string{
	">":   "grava a saída no arquivo, apagando o que havia",
	">>":  "acrescenta a saída no fim do arquivo",
	"<":   "lê a entrada de um arquivo",
	"2>":  "grava os erros no arquivo, apagando o que havia",
	"2>>": "acrescenta os erros no fim do arquivo",
	"&>":  "grava saída e erros no arquivo, apagando o que havia",
}

var operators = map[string]string{
	"&&": "só segue se o anterior deu certo",
	"||": "só segue se o anterior falhou",
	";":  "depois roda o próximo",
	"|":  "passa a saída para o próximo",
	"&":  "deixa o anterior rodando em segundo plano",
}

// Words that start a compound command, which this package does not read.
var reserved = map[string]bool{
	"if": true, "then": true, "else": true, "elif": true, "fi": true, "for": true, "while": true, "until": true,
	"do": true, "done": true, "case": true, "esac": true, "function": true, "select": true, "coproc": true,
	"{": true, "}": true, "[[": true, "]]": true, "!": true,
	// Of zsh alone.
	"-": true, "noglob": true, "nocorrect": true, "repeat": true, "foreach": true, "always": true, "end": true,
}

// Command separates and explains a command line. ok is false when a right
// reading is not certain, and then the line is to be shown as it is.
func Command(line string) (parts []Part, ok bool) {
	toks, ok := lex(line)
	if !ok {
		return nil, false
	}
	var words []*token // the program and arguments of the current command
	command, redirected, pending := false, false, ""
	channels := false // the current command has a redirection
	for i := range toks {
		t := &toks[i]
		switch t.kind {
		case word:
			if redirected {
				redirected = false
				t.part, t.note = "caminho", "arquivo usado pelo redirecionamento"
				if t.value == "/dev/null" {
					t.note = "lugar vazio: o que vai para lá é descartado"
				}
				continue
			}
			if len(words) == 0 && reserved[t.text] {
				return nil, false
			}
			words, command, pending = append(words, t), true, ""
		case redirect:
			if redirected {
				return nil, false
			}
			t.part, command, pending, channels = "redirecionamento", true, "", true
			switch note, found := redirects[t.text]; {
			case found:
				t.note, redirected = note, true
			case t.text == "2>&1":
				t.note = "manda os erros junto com a saída"
			case t.text == ">&2" || t.text == "1>&2":
				t.note = "manda a saída para o canal de erros"
			default: // another pair of channels
				t.note = "manda um canal de saída para outro"
			}
		case operator:
			if redirected {
				return nil, false
			}
			note, found := operators[t.text]
			if !found || !command || !plainProgram(words) || channels && onlyAssignments(words) {
				return nil, false
			}
			t.part, t.note = "operador", note
			classify(words)
			words, command, pending, channels = words[:0], false, "", false
			if t.text != ";" && t.text != "&" {
				pending = t.text
			}
		}
	}
	if redirected || pending != "" || !plainProgram(words) || channels && onlyAssignments(words) {
		return nil, false
	}
	classify(words)
	parts, ok = assemble(line, toks)
	if ok {
		mark(line, parts)
	}
	return parts, ok
}

// onlyAssignments reports that no program is written. With a redirection, zsh
// then runs one of its own choosing, and bash none.
func onlyAssignments(words []*token) bool {
	return !slices.ContainsFunc(words, func(w *token) bool { return !isAssignment(w.text) })
}

// assemble turns the tokens into parts, joining an option with its value.
func assemble(line string, toks []token) ([]Part, bool) {
	var parts []Part
	seen := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind == space || t.kind == operator && t.part == "" {
			if n := len(parts); n > 0 && parts[n-1].Kind == "espaço" {
				parts[n-1].Text = line[t.start-len(parts[n-1].Text) : t.start+len(t.text)]
				continue
			}
			parts = append(parts, Part{Text: t.text, Kind: "espaço"})
			continue
		}
		seen = true
		text := t.text
		if t.joined {
			j := i + 1
			for j < len(toks) && toks[j].kind == space {
				j++
			}
			if j < len(toks) && toks[j].kind == word && toks[j].part == "" {
				text, i = line[t.start:toks[j].start+len(toks[j].text)], j
			}
		}
		parts = append(parts, Part{Text: text, Kind: t.part, Note: t.note})
	}
	if !seen {
		return nil, false
	}
	return parts, true
}

type tokenKind int

const (
	word tokenKind = iota
	space
	operator
	redirect
)

type token struct {
	kind       tokenKind
	start      int
	text       string // as written
	value      string // of a word, without quotes
	part, note string
	joined     bool // the next word is the value of this option
	// glob is a wildcard outside quotes; variable, a $NAME inside them.
	glob, variable bool
}
