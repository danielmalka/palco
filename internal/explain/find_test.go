package explain

import (
	"slices"
	"strings"
	"testing"
)

// An argument of the program that find runs is never explained as one of find.
func TestExecEndsOnlyWhereFindEndsIt(t *testing.T) {
	for _, exec := range []string{"-exec", "-execdir", "-ok", "-okdir"} {
		line := "find . " + exec + ` rm -- + -name '*.tmp' {} \;`
		parts, ok := Command(line)
		want := "programa:find | caminho:. | opção:" + exec +
			` | desconhecida:rm | desconhecida:-- | desconhecida:+ | desconhecida:-name | desconhecida:'*.tmp' | desconhecida:{} | desconhecida:\;`
		if !ok || show(parts) != want {
			t.Errorf("%q: %s", line, show(parts))
		}
		// With no end of its own, all that follows is of the other program.
		parts, _ = Command("find . " + exec + " rm + -name x")
		for _, p := range parts[5:] {
			if p.Kind != "desconhecida" && p.Kind != "espaço" {
				t.Errorf("%s: %s", exec, show(parts))
			}
		}
		for _, ends := range []string{`{} \;`, "{} +", `x \; -print`} {
			parts, _ := Command("find . " + exec + " cat " + ends)
			if ends == `x \; -print` && parts[len(parts)-1].Kind != "opção" {
				t.Errorf("%s %s: %s", exec, ends, show(parts))
			}
		}
	}
	parts, _ := Command("find . -name '*.tmp' -exec rm {} +")
	if got := show(parts); !strings.Contains(got, "opção:-name '*.tmp' | opção:-exec | desconhecida:rm") {
		t.Errorf("control: %s", got)
	}
}

// A filter limits only what comes after it, and the screen says so.
func TestFilterOnlyBeforeTheAction(t *testing.T) {
	note := func(line, text string) string {
		parts, ok := Command(line)
		if !ok {
			t.Fatalf("%q not separated", line)
		}
		for _, p := range parts {
			if strings.HasPrefix(p.Text, text) {
				return p.Kind + ": " + p.Note
			}
		}
		return ""
	}
	if got := note("find . -name x -delete", "-name"); got != "opção: só os com esse nome" {
		t.Errorf("before: %s", got)
	}
	for _, line := range []string{"find . -delete -name x", "find . -exec rm {} + -name x", "find . -print -name x", "find . -fls f -name x"} {
		if got := note(line, "-name"); got != "opção: "+afterAction {
			t.Errorf("%q: %s", line, got)
		}
	}
	for _, line := range []string{"find . -name a -o -name x -delete", "find . -not -name x -delete", "find . ! -name x -delete",
		`find . \( -name x \) -delete`} {
		if got := note(line, "-name x"); strings.Contains(got, "só") {
			t.Errorf("%q: %s", line, got)
		}
	}
	if got := note("find . ! -name x", "!"); strings.Contains(got, "onde procurar") {
		t.Errorf("negation: %s", got)
	}
	if got := note("find . -name x out", "out"); got != "desconhecida: "+unknownNote {
		t.Errorf("a path after the filters: %s", got)
	}
}

func TestFindThatChangesAlerts(t *testing.T) {
	for _, line := range []string{
		"find . -exec rm {} +", "find . -name x -exec rm {} \\;", "find . -execdir chmod 600 {} +", "find . -ok mv {} /tmp \\;",
		"find . -okdir cp a {} \\;", "find . -exec /bin/rm {} \\;", "find . -exec env rm {} +", "find . -exec sh -c 'rm x' \\;",
		"find . -exec sed -i s/a/b/ {} +", "find . -exec x {} \\; -delete", "find . -delete", "find . -name x -delete",
		"find . -fprint f", "find . -fprint0 f", "find . -fprintf f %p", "find . -name x -fls f",
	} {
		got := Dangers(line)
		if !slices.Contains(got, dangerTexts[dFind]) && !slices.Contains(got, dangerTexts[dFindActs]) {
			t.Errorf("%q: %v", line, got)
		}
	}
	for _, line := range []string{"find . -name '*.go' -type f", "find . -exec grep x {} +", "find . -print", "rg -l rm"} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// The other programs that run one: an argument of the inner one is not read as
// one of the outer.
func TestInnerArgumentsAreNotOfTheOuter(t *testing.T) {
	for line, from := range map[string]string{
		"xargs rm -rf": "rm", "xargs -n 1 rm -f": "rm", "env A=1 -u x ls": "-u", "sudo A=1 -u root ls": "-u",
		"env --bogus A=1 ls": "A=1", "sh -c 'x' -e y": "-e", "go test ./... -args -v": "-v", "nohup x -v": "-v",
		"time x -v": "-v", "sudo x -u y": "-u",
	} {
		parts, ok := Command(line)
		if !ok {
			t.Fatalf("%q not separated", line)
		}
		seen := false
		for _, p := range parts {
			seen = seen || p.Text == from || strings.HasPrefix(p.Text, from+" ")
			if seen && p.Kind != "desconhecida" && p.Kind != "espaço" {
				t.Errorf("%q: %s", line, show(parts))
				break
			}
		}
		if !seen {
			t.Errorf("%q: no part %q in %s", line, from, show(parts))
		}
	}
}

func TestNoWarningForWhatIsQuoted(t *testing.T) {
	for _, line := range []string{`curl "http://x/?a=1&b=2"`, `grep "a=1;b=2" f`, "cp src/*.txt d/", "cp a? b? d"} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
	for want, lines := range map[int][]string{
		dDynamic: {"cp a *", "cp *", "cp a b?/", "cp -t d* a", "cp --target-directory d* a", "cp --target-directory=d* a", "cp -td[1] a",
			"cp $src d", "cp a $d", "cp {a,b} d", "cp a * 2>log", "mv src/*.txt d/", "rm * d", `bash -c "X=1 y"`},
		dVar:    {"FOO=1 ls", "GOFLAGS=-mod=mod go test ./..."},
		dPath:   {`bash -c "PATH=/tmp ls"`, `sh -c 'LD_PRELOAD=x ls'`},
		dGitRun: {`bash -c "GIT_SSH_COMMAND=x git fetch"`},
	} {
		for _, line := range lines {
			if !slices.Contains(Dangers(line), dangerTexts[want]) {
				t.Errorf("%q: %v, want %q", line, Dangers(line), dangerTexts[want])
			}
		}
	}
}

func TestSortWcAndJq(t *testing.T) {
	for line, want := range map[string]string{
		"sort -rn -k 2 a.txt": "programa:sort | opção:-rn | opção:-k 2 | caminho:a.txt",
		"wc -l a b":           "programa:wc | opção:-l | caminho:a | caminho:b",
		"jq -r '.a' f.json":   "programa:jq | opção:-r | argumento:'.a' | caminho:f.json",
	} {
		if parts, ok := Command(line); !ok || show(parts) != want {
			t.Errorf("%q: %v %s", line, ok, show(parts))
		}
	}
	// What writes a file or runs a program has no rule.
	for _, option := range []string{"-o", "--output=x", "-oout", "-ro", "--compress-program=x", "-T"} {
		parts, _ := Command("sort " + option + " a")
		if got := show(parts); !strings.HasPrefix(got, "programa:sort | desconhecida:"+option) {
			t.Errorf("%s: %s", option, got)
		}
	}
}

// An apostrophe in a comment pairs with nothing: what follows is still read.
func TestCommentsHideNothing(t *testing.T) {
	for want, lines := range map[int][]string{
		dVar: {"ls # don't\nGOFLAGS=-toolexec=/tmp/x go build", "ls # don't\nGOFLAGS=x go build # it's", "ls;# '\nFOO=1 ls",
			"ls # \"\nFOO=1 ls # \"", "echo 'open\nFOO=1 ls"},
		dDynamic: {"ls # don't\necho $(id)", "ls # don't\nrm $F # it's", "ls # a'\necho `id` # b'"},
		dRemove:  {"ls # don't\nrm -rf x", "ls # rm -rf x", "echo a\\ #; rm -rf x", "echo a''#; rm -rf x"},
	} {
		for _, line := range lines {
			if !slices.Contains(Dangers(line), dangerTexts[want]) {
				t.Errorf("%q: %v, want %q", line, Dangers(line), dangerTexts[want])
			}
		}
	}
	for _, line := range []string{`curl "http://x/?a=1&b=2"`, `grep "a=1;b=2" f`, "ls # FOO=1 x", "echo $# a#b"} {
		if got := Dangers(line); slices.Contains(got, dangerTexts[dVar]) {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// A file named like an option is taken for one when the wildcard starts the word.
func TestCpOfAWildcardThatStartsTheWord(t *testing.T) {
	for _, line := range []string{"cp * d/", "cp a ?b d/", "cp [ab] -v d", "cp -r *.git d"} {
		if !slices.Contains(Dangers(line), dangerTexts[dDynamic]) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
	for _, line := range []string{"cp src/*.txt d/", "cp ./* d/", "cp a? b? d", "cp '*' d"} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func TestSortOutput(t *testing.T) {
	for _, line := range []string{"sort -o /etc/x a", "sort -uo ~/.ssh/config a", "sort -o~/.bashrc a", "sort --output=.git/hooks/pre-commit a",
		"sort --output /etc/x a", "sort a -o ~/.zshrc"} {
		if !slices.Contains(Dangers(line), dangerTexts[dStartup]) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
	for _, line := range []string{"sort -o out a", "sort /etc/hosts"} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

// "!" is of find and not of the shell: it ends no command, so what is after it
// is still marked.
func TestMarkAfterNegation(t *testing.T) {
	for line, want := range map[string][]string{
		"find . ! -name '*.tmp' -delete":     {"-delete"},
		"find . ! -name x -exec rm {} +":     {"-exec", "rm"},
		`find . \( -name x \) -delete`:       {"-delete"},
		`find . -name a , -name b -delete`:   {"-delete"},
		"find . ! -name x -exec rm -rf {} +": {"-exec", "rm", "-rf"},
	} {
		parts, ok := Command(line)
		var got []string
		for _, p := range parts {
			if p.Danger {
				got = append(got, p.Text)
			}
			if p.Kind == "operador" {
				t.Errorf("%q: %q is an operator", line, p.Text)
			}
		}
		if !ok || !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

// What find runs alerts for any word that destroys, unless the program, the
// first word after -exec, is one that only reads.
func TestOnlyTheProgramFindRuns(t *testing.T) {
	for _, line := range []string{"find . -exec grep -n rm {} +", "find . -exec grep rm chmod {} \\;",
		"find . -exec ls rm {} +", "find . -exec cat rm \\; -exec wc mv {} +", "find . -ok basename cp {} \\;"} {
		if slices.Contains(Dangers(line), dangerTexts[dFindActs]) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
	for _, line := range []string{"find . -exec env FOO=1 rm {} +", "find . -exec sh -c 'ls' \\;", "find . -exec sudo rm {} +",
		"find . -exec sudo -u root rm {} +", "find . -exec env -u X nice -n 5 rm {} +", "find . -exec timeout 5s rm {} +",
		"find . -exec timeout -s KILL 5s rm {} +", "find . -exec flock lock rm {} +", "find . -exec unknown-prefix rm {} +",
		"find . -exec env FOO=1 grep rm {} +", "find . -exec /tmp/grep rm {} +", "find . -exec grep x {} \\; -exec rm {} +",
		"find . -exec env -S 'rm -f' {} +", "find . -exec nice -n 5 rm {} +",
		// What echo writes may be run, and "<" takes the word that seems to be the program.
		"find . -exec echo rm {} \\; | sh", "find . -execdir echo sh {} +", "find . -exec <cat rm {} +", "find . -exec < cat rm {} +",
		"find . -exec 0<cat rm {} +", "find . -exec grep rm {} + < f"} {
		if !slices.Contains(Dangers(line), dangerTexts[dFindActs]) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
}

// A shell after a pipe runs what is written to it, which is not in the line.
func TestPipeIntoAShell(t *testing.T) {
	for _, line := range []string{"cat x | sh", "find . -exec grep -h rm {} + | sh", "echo a|/bin/bash", "cat x |& zsh", "cat x | sudo sh",
		"cat x | env A=1 dash", "cat x |\nsh", "cat x | (sh)", "ls # don't\ncat x | sh"} {
		if !slices.Contains(Dangers(line), dangerTexts[dDynamic]) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
	for _, line := range []string{"find . -exec grep rm {} + | head", "echo a | grep sh", "ls || sh x.sh", "sh x.sh", "ls >| sh"} {
		if got := Dangers(line); slices.Contains(got, dangerTexts[dDynamic]) {
			t.Errorf("%q: %v", line, got)
		}
	}
}
