// Package provider knows the command line tools Palco tells apart: how to
// recognize, mark and start each one. It is pure and imports nothing of Palco.
package provider

import (
	"errors"
	"path/filepath"
	"strings"
)

// Kind is the kind of program in a session.
type Kind string

// The kinds Palco tells apart.
const (
	Claude   Kind = "claude"
	Codex    Kind = "codex"
	OpenCode Kind = "opencode"
	Shell    Kind = "shell"
	Other    Kind = "other"
)

// Of is the kind of a program, by its base name.
func Of(program string) Kind {
	switch base := filepath.Base(program); base {
	case "claude", "codex", "opencode":
		return Kind(base)
	case "sh", "bash", "zsh", "fish":
		return Shell
	}
	return Other
}

// Symbol stands for the provider of a kind.
func Symbol(k Kind) string {
	switch k {
	case Claude:
		return "✻"
	case Codex:
		return "◈"
	case OpenCode:
		return "▣"
	case Shell:
		return "$"
	}
	return "•"
}

// Name is how a kind is called on screen.
func Name(k Kind) string {
	switch k {
	case Claude:
		return "Claude Code"
	case Codex:
		return "Codex"
	case OpenCode:
		return "OpenCode"
	case Shell:
		return "shell"
	}
	return "outro"
}

// Argv is the command line that starts a session of a kind. model is given to
// the tools that take one, unless empty; shell is what Shell runs; command, read
// by split with home for "~", is what Other runs.
func Argv(k Kind, model, command, shell, home string) ([]string, error) {
	switch k {
	case Claude, Codex, OpenCode:
		if model == "" {
			return []string{string(k)}, nil
		}
		return []string{string(k), "--model", model}, nil
	case Shell:
		return []string{shell}, nil
	}
	return split(command, home)
}

// split breaks a command line into arguments as a shell does with quotes, a
// backslash and a leading "~", and nothing else: no shell runs it.
func split(line, home string) ([]string, error) {
	var (
		args   []string
		arg    strings.Builder
		inArg  bool
		quote  rune
		escape bool
	)
	for i, r := range line {
		switch {
		case escape:
			// Between double quotes it escapes only what is special there.
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				arg.WriteByte('\\')
			}
			arg.WriteRune(r)
			escape = false
		case r == '\\' && quote != '\'':
			escape, inArg = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				arg.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inArg = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inArg {
				args = append(args, arg.String())
				arg.Reset()
				inArg = false
			}
		case r == '~' && !inArg && home != "" && (i+1 == len(line) || strings.ContainsRune("/ \t\n", rune(line[i+1]))):
			arg.WriteString(home)
			inArg = true
		default:
			arg.WriteRune(r)
			inArg = true
		}
	}
	switch {
	case quote != 0:
		return nil, errors.New("aspas abertas no comando")
	case escape:
		return nil, errors.New("o comando termina com uma barra invertida solta")
	case inArg:
		args = append(args, arg.String())
	}
	return args, nil
}
