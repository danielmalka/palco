package provider

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestKinds(t *testing.T) {
	for program, want := range map[string][3]string{
		"claude":               {"claude", "✻", "Claude Code"},
		"/usr/local/bin/codex": {"codex", "◈", "Codex"},
		"opencode":             {"opencode", "▣", "OpenCode"},
		"pi":                   {"pi", "π", "Pi"},
		"/opt/bin/agy":         {"agy", "✦", "Antigravity"},
		"antigravity":          {"other", "•", "outro"},
		"sh":                   {"shell", "$", "shell"},
		"/bin/bash":            {"shell", "$", "shell"},
		"zsh":                  {"shell", "$", "shell"},
		"fish":                 {"shell", "$", "shell"},
		"vim":                  {"other", "•", "outro"},
		"claude-next":          {"other", "•", "outro"},
		"":                     {"other", "•", "outro"},
	} {
		k := Of(program)
		if got := [3]string{string(k), Symbol(k), Name(k)}; got != want {
			t.Errorf("%q: %q, want %q", program, got, want)
		}
	}
}

func TestArgv(t *testing.T) {
	for _, c := range []struct {
		kind                  Kind
		model, command, shell string
		want                  []string
	}{
		{Claude, "", "x", "/bin/zsh", []string{"claude"}},
		{Claude, "opus", "", "", []string{"claude", "--model", "opus"}},
		{Codex, "m", "", "", []string{"codex", "--model", "m"}},
		{OpenCode, "a/b", "", "", []string{"opencode", "--model", "a/b"}},
		{Pi, "", "", "", []string{"pi"}},
		{Pi, "a/b:high", "", "", []string{"pi", "--model", "a/b:high"}},
		{Antigravity, "", "", "", []string{"agy"}},
		{Antigravity, "m", "", "", []string{"agy", "--model", "m"}},
		{Shell, "m", "x", "/bin/zsh", []string{"/bin/zsh"}},
		{Other, "m", "  htop  -d 5 ", "/bin/zsh", []string{"htop", "-d", "5"}},
		{Other, "", " ", "", nil},
	} {
		if got, err := Argv(c.kind, c.model, c.command, c.shell, "/h"); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestTopic(t *testing.T) {
	for _, c := range []struct {
		kind        Kind
		title, want string
	}{
		{Claude, "✳ Example topic", "Example topic"},
		{Claude, "⠂ Example topic", "Example topic"},
		{Claude, "✳ Claude Code", ""},
		{Claude, "Claude Code", ""},
		{Claude, "claude", ""},
		{Claude, "✳ ", ""},
		{Claude, "", ""},
		{Claude, "a plain topic", "a plain topic"},
		{Codex, "project | Example topic", ""},
		{Codex, "codex | 01a2bc85-9200-7000-8000-00000... | Example topic", "Example topic"},
		{Codex, "codex | 01a2bc85-9200-7000-8000-000000000001 | a | b | Tasks 1/3", "a | b"},
		// A conversation without a name: its title is its own identifier.
		{Codex, "codex | 01a2bc85-9200-7000-8000-00000... | 01a2bc85-9200-7000-8000-000000000001 | Tasks 0/2", ""},
		{Codex, "codex | 01a2bc85-9200-7000-8000-00000...", ""},
		// Without the identifier, or with another cut of it, it is not ours.
		{Codex, "codex | Example topic", ""},
		{Codex, "codex | 01a2bc85-9200-7000-8000... | Example topic", ""},
		{Codex, "codex", ""},
		{Shell, "✳ ~/dir", "✳ ~/dir"},
		{Pi, "π - project", ""},
		{Antigravity, "a title", ""},
	} {
		if got := Topic(c.kind, c.title); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.kind, c.title, got, c.want)
		}
	}
}

// The package knows nothing of the rest of the program.
func TestImportsNothingOfTheProject(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports " "}}`, ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "palco") {
		t.Errorf("imports %s", out)
	}
}

func TestCommandLine(t *testing.T) {
	for line, want := range map[string][]string{
		`vim 'a b' "c d"`:       {"vim", "a b", "c d"},
		`a\ b c\'d`:             {"a b", "c'd"},
		`x "a \"q\" \n \\" ''`:  {"x", `a "q" \n \`, ""},
		`x 'a\b' y'z'"w"`:       {"x", `a\b`, "yzw"},
		`~/bin/t ~ a~ '~/q' ~u`: {"/h/bin/t", "/h", "a~", "~/q", "~u"},
		"  htop  -d\t5 ":        {"htop", "-d", "5"},
		"":                      nil,
	} {
		got, err := Argv(Other, "m", line, "/bin/zsh", "/h")
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %q %v, want %q", line, got, err, want)
		}
	}
	for _, line := range []string{`a 'b`, `a "b`, `a b\`} {
		if got, err := Argv(Other, "", line, "", "/h"); err == nil {
			t.Errorf("%q: %q", line, got)
		}
	}
}
