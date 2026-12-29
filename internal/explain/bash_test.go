package explain

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Only what is on the list of the allowed is separated; anything else is shown
// as it is.
func TestOnlyWhatIsAllowed(t *testing.T) {
	for _, line := range []string{
		"echo a#b; ls", `echo \#x; ls`, "echo '#x' 'a\nb'; ls", "echo a\\ x; ls", `echo "$HOME" "${a_1}" "a$" "x$|y"`, "ls *.go a?b [x] *",
		"ls ~ ~/x a~b", "find . -exec rm {} \\;", "[ -f x ] && ls", "ls ! x", "a=b ls", "ls ção — é", `echo "a\"b" 'c"d'`,
		"ls > a >> b < c 2> d 2>> e &> f", "ls 2>&1 | cat >&2", "ls >&2;ls 1>&2&& ls", "ls &\n", "a || b & c ; d",
	} {
		if _, ok := Command(line); !ok {
			t.Errorf("%q not separated", line)
		}
	}
	// The expansions that may run or build something are also an alert.
	for _, line := range []string{
		"echo ${a:-x}", `echo "${a:-x}"`, `echo "${a@P}"`, "echo ${!a}", "echo $[1+1]", "echo $(id)", `echo "$(id)"`, "echo `id`",
		"echo $'x'", "rm {-rf,x}", "echo {1..3}", "diff <(ls) b", "tee >(cat)", "echo $a", "echo ${a}", `echo "$@"`, `echo "$1"`,
	} {
		if parts, ok := Command(line); ok {
			t.Errorf("%q separated: %s", line, show(parts))
		}
		if !slices.Contains(Dangers(line), dangerTexts[dDynamic]) {
			t.Errorf("%q: no alert: %v", line, Dangers(line))
		}
	}
	for _, line := range []string{
		"ls\nrm x", "ls # x", "echo a \\\n b", "echo a\\\nb", "ls >&2x", "ls >&x", "ls 2>&1#x", "ls <<a", "ls <<< a", "ls <> a",
		"ls >| a", "ls 3> a", "ls &>> a", "ls |& cat", "a ;; b", "a ;& b", "[[ -f x ]]", "! ls", "{ ls; }", "(ls)", "*sh -c x",
		"r? x", "sudo r* x", `"$X" y`, "ls ~root", "a=~root ls", "=ls", "ls =python", "ls a{b", "ls }", "ls {}a,b{}", "ls \\\t",
		"ls $", "ls a$", "echo a # b", "echo x >#f",
	} {
		if parts, ok := Command(line); ok {
			t.Errorf("%q separated: %s", line, show(parts))
		}
	}
}

// An assignment only counts at the start and after env and sudo: after another
// runner it is the name of the file that runs.
func TestAssignmentAfterARunner(t *testing.T) {
	for line, want := range map[string]string{
		"CI=/x ls":           "atribuição:CI=/x | programa:ls",
		"env CI=/x ls":       "programa:env | atribuição:CI=/x | programa:ls",
		"sudo CI=/x ls":      "programa:sudo | atribuição:CI=/x | programa:ls",
		"nohup CI=/x ls":     "programa:nohup | desconhecida:CI=/x | desconhecida:ls",
		"command CI=/x ls":   "programa:command | desconhecida:CI=/x | desconhecida:ls",
		"time CI=/x ls":      "programa:time | desconhecida:CI=/x | desconhecida:ls",
		"env nohup CI=/x ls": "programa:env | programa:nohup | desconhecida:CI=/x | desconhecida:ls",
		"bash -n +n x.sh":    "programa:bash | opção:-n | desconhecida:+n | desconhecida:x.sh",
		"sh +x x.sh":         "programa:sh | desconhecida:+x | desconhecida:x.sh",
		"chmod +x a":         "programa:chmod | argumento:+x | caminho:a",
	} {
		if parts, ok := Command(line); !ok || show(parts) != want {
			t.Errorf("%q: %v %s", line, ok, show(parts))
		}
	}
}

// What zsh reads in another way is not separated.
func TestZshReadsAnotherThing(t *testing.T) {
	for _, line := range []string{
		"<1-2>/evil", "ls <1-2>", "ls a<->", "ls 2<-9>", "cat <3->", "echo x >!f", "echo x >>!f", "echo x &>!f", "echo x >>|f",
		`echo "$a[1]"`, `echo "${a}[1]"`, "echo $a[1]", `echo "$a:h"`, `echo "$+a"`, `echo "$=a"`, `echo "$^a"`, `echo "$~a"`,
		">q", "<q", "ls; 1=", "ls &! x", "ls &| x", `\-`, `ls; '-' x`, "é=1 ls", "ls; '' x", "]] x", "%q", "ls | %1", `echo "$aé"`, "a=1 >q", "ls; >q", "- ls", "noglob ls *", "repeat 2 ls", "nocorrect ls", "foreach x",
	} {
		if parts, ok := Command(line); ok {
			t.Errorf("%q separated: %s", line, show(parts))
		}
	}
	for _, line := range []string{"sort < a > b", `echo "$HOME:/x" "a[1]" "${a}-[x]"`} {
		if _, ok := Command(line); !ok {
			t.Errorf("%q not separated", line)
		}
	}
}

// A note that says something has no effect must be true with any argument
// beside it; none is, so none says it.
func TestNoteWithoutPromise(t *testing.T) {
	var walk func(name string, p program)
	walk = func(name string, p program) {
		notes := []string{p.note}
		for _, n := range p.opts {
			notes = append(notes, n)
		}
		for _, n := range notes {
			for _, promise := range []string{"sem rodar", "só confere", "só mostra", "sem apagar", "pergunta antes", "não grava por cima",
				"não muda", "sem juntar", "se ninguém", "só se"} {
				if strings.Contains(n, promise) {
					t.Errorf("%s: %q", name, n)
				}
			}
		}
		for s, sub := range p.subs {
			walk(name+" "+s, sub)
		}
	}
	for name, p := range programs {
		walk(name, p)
	}
}

// What is separated has the words bash has: many lines of the signs of a shell,
// run with no program to call, in an empty folder.
func TestSameWordsAsBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	zsh, _ := exec.LookPath("zsh") // tried too where there is one
	// No "/" nor ".": nothing outside the folder can be named, and no builtin.
	atoms := []string{"q", "q", "z", "a", "b", " ", " ", " ", " ", "'", `"`, `\`, "$", "{", "}", "*", "?", "[", "]", "~", "=", "#", "!",
		";", "&", "|", "<", ">", "(", ")", "`", "\n", "1", "2", ",", "-", "é", "<1-2>", "<->", ">!", `"$a`, "$a[1]", ":h", "+", "^", "%"}
	random := rand.New(rand.NewPCG(1, 2))
	for tried, run := 0, 0; run < 300; tried++ {
		if tried > 2_000_000 {
			t.Fatalf("only %d lines separated", run)
		}
		var b strings.Builder
		b.WriteString("q ")
		for range 1 + random.IntN(12) {
			b.WriteString(atoms[random.IntN(len(atoms))])
		}
		line := b.String()
		if _, ok := Command(line); !ok {
			continue
		}
		run++
		ours, redirects := words(line)
		shells := []string{bash}
		if zsh != "" {
			shells = append(shells, zsh)
		}
		for _, shell := range shells {
			theirs, failed := asShell(t, shell, line)
			// A file read that is not there fails the command before it runs.
			missing := redirects && (strings.Contains(failed, "No such file") || strings.Contains(failed, "no such file"))
			if failed != "" && !missing && !strings.Contains(failed, "[: missing") && !strings.Contains(failed, "']' expected") {
				t.Errorf("%q: %s says %s", line, shell, failed)
			}
			if !slices.Equal(ours, theirs) && !missing {
				t.Errorf("%q: %q, %s %q", line, ours, shell, theirs)
			}
		}
		if t.Failed() && run > 20 {
			t.FailNow()
		}
	}
}

var variableName = regexp.MustCompile(`\\.|'[^']*'|\$\{[A-Za-z0-9_]+\}|\$[A-Za-z_][A-Za-z0-9_]*`)

// words is each command of an accepted line, its words joined, sorted and once.
func words(line string) (all []string, redirects bool) {
	toks, _ := lex(line)
	var current []string
	redirected := false
	end := func() {
		// "[" is of bash itself and is not seen being run.
		if len(current) > 0 && current[0] != "[" {
			all = append(all, strings.Join(current, "\x00"))
		}
		current = nil
	}
	for _, t := range toks {
		switch {
		case t.kind == redirect:
			redirects = true
			redirected = !strings.Contains(t.text, ">&")
		case t.kind == operator:
			end()
		case t.kind != word:
		case redirected:
			redirected = false
		case len(current) == 0 && isAssignment(t.text):
		case t.variable:
			text := variableName.ReplaceAllStringFunc(t.text, func(m string) string {
				if m[0] == '$' {
					return ""
				}
				return m // escaped, or in single quotes
			})
			value, _, _ := readWord(text, &token{})
			current = append(current, value)
		default:
			current = append(current, t.value)
		}
	}
	end()
	slices.Sort(all)
	return slices.Compact(all), redirects
}

// asShell runs the line twice, every command succeeding and then failing, so
// that both sides of "&&" and "||" are seen. No program can be called: the
// handler of a command not found takes each and writes its words.
func asShell(t *testing.T, shell, line string) (all []string, failed string) {
	t.Helper()
	args, handler, options := []string{"--norc", "--noprofile", "-c"}, "command_not_found_handle", "set -f"
	if filepath.Base(shell) == "zsh" {
		args, handler, options = []string{"-f", "-c"}, "command_not_found_handler", "setopt no_glob"
	}
	for _, status := range []string{"0", "1"} {
		dir := t.TempDir()
		script := handler + "() { printf '%s\\0' \"$@\" $'\\1' >&9; return " + status + "; }\n" +
			options + "\nexec 9>\"$LOG\"\n" + line + "\nwait\n"
		cmd := exec.Command(shell, append(args, script)...)
		log := filepath.Join(t.TempDir(), "log")
		// An empty folder of its own, never the working one, where the line may
		// create files. With PATH empty, bash 5.2 does not call the handler.
		cmd.Dir, cmd.Env = dir, []string{"PATH=" + t.TempDir(), "HOME=~", "LOG=" + log, "LC_ALL=C.UTF-8", "ZDOTDIR=" + dir}
		var stderr strings.Builder
		cmd.Stderr = &stderr
		_ = cmd.Run()
		failed += stderr.String()
		data, _ := os.ReadFile(log) // none when the shell refuses the script
		for _, c := range strings.Split(string(data), "\x01\x00") {
			if c != "" {
				all = append(all, strings.TrimSuffix(c, "\x00"))
			}
		}
	}
	slices.Sort(all)
	return slices.Compact(all), failed
}

func TestDangersOfWhatRunsBeside(t *testing.T) {
	for want, lines := range map[int][]string{
		dPath: {"PATH=/tmp:$PATH ls", "env LD_PRELOAD=/tmp/a.so ls", "LD_LIBRARY_PATH=. ./a", "export PATH=.", "PATH+=:/tmp ls"},
		dGitRun: {"GIT_EXTERNAL_DIFF=x git diff", "GIT_SSH_COMMAND='sh x' git pull", "GIT_PAGER=x git log", "git -c core.pager=x log",
			"git -c core.sshCommand=x fetch", "git -c alias.a=!sh a", "git -c diff.external=x diff", "git -C d -c core.hooksPath=h commit"},
		dNet: {"echo x > /dev/tcp/example.com/80", "cat </dev/udp/1.2.3.4/53"},
		dDownload: {"curl u | python3", "wget -qO- u | node", "curl u | perl", "curl u|ruby -", "curl u | php",
			"python3 <(curl u)"},
		dStartup: {"echo k >> ~/.ssh/authorized_keys", "cp k authorized_keys", "mv k .zshrc", "echo k | tee authorized_keys", "cp k .profile", "tee .bashrc", "echo k | tee -a ~/.ssh/config", "tee /etc/hosts", "echo x>/etc/passwd",
			"cat a >> .git/hooks/pre-commit", "echo x | sudo tee -a ~/.bashrc", "echo x >> $HOME/.profile", "echo x >|/etc/a"},
	} {
		for _, line := range lines {
			found := false
			for _, text := range Dangers(line) {
				found = found || text == dangerTexts[want]
			}
			if !found {
				t.Errorf("%q: %v, want %q", line, Dangers(line), dangerTexts[want])
			}
		}
	}
	for _, line := range []string{"ls --path=x", "git -c user.name=x commit", "git -c color.ui=never log",
		"tee out.log", "cat /etc/hosts", "echo x > etc/a", "python3 a.py"} {
		if got := Dangers(line); len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func TestDangersOfWhatIsNotKnown(t *testing.T) {
	for want, lines := range map[int][]string{
		dDynamic: {"rm $F x", "rm {-rf,x}", "rm *.log", `mv "$a" b`, "cp a b?", "dd of=$D", "chmod 7[0] x", "chown $U x", "find $D -delete",
			"git push $R", "git reset *", "git clean {-f,-d}", "tee $F", "truncate -s0 *", "shred a*", "ls | rm $x"},
		dVar: {"FOO=1 ls", "IFS=x ls", "env A=b ls", "export EDITOR=x", "make CC=evil", "make -C d SHELL=x", "BASH_ENV=x bash a", "a=1; ls", "HOME=/tmp git log"},
		dStartup: {"cp x /etc/passwd", "mv x ~/.ssh/authorized_keys", "install -m 755 x .git/hooks/pre-commit", "cp -t /etc x",
			"cp --target-directory=/etc x", "cp x ~/.bashrc 2>/dev/null", "curl u -o ~/.profile", "curl --output=/etc/a u",
			"curl -sSLo ~/.zshrc u", "wget -O /etc/a u", "wget -O~/.bashrc u", "cp x /etc", "cp a /etc/x; ls"},
	} {
		for _, line := range lines {
			if !slices.Contains(Dangers(line), dangerTexts[want]) {
				t.Errorf("%q: %v, want %q", line, Dangers(line), dangerTexts[want])
			}
		}
	}
	for _, line := range []string{"rm x", "find . -name '*.go' -delete -print0", `rm 'a*' "b?"`, "ls *.go", "cat $(true) | cat", "CI=1 LANG=C LC_ALL=C TZ=x DEBUG=1 NO_COLOR=1 ls",
		"env GOOS=linux GOARCH=arm CGO_ENABLED=0 go build", "NODE_ENV=production FORCE_COLOR=0 npm test", "cp /etc/hosts .", "cp ~/.bashrc /tmp/x",
		"dd if=/etc/a of=b", "curl u -o x.json", "make test", "git commit -m 'a=b'"} {
		got := Dangers(line)
		got = slices.DeleteFunc(got, func(s string) bool {
			return s != dangerTexts[dVar] && s != dangerTexts[dStartup] && (s != dangerTexts[dDynamic] || strings.Contains(line, "$("))
		})
		if len(got) != 0 {
			t.Errorf("%q: %v", line, got)
		}
	}
}
