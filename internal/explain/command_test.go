package explain

import (
	"strings"
	"testing"
)

// show renders the parts that are not space as "kind:text".
func show(parts []Part) string {
	var out []string
	for _, p := range parts {
		if p.Kind != "espaço" {
			out = append(out, p.Kind+":"+p.Text)
		}
	}
	return strings.Join(out, " | ")
}

func TestCommandParts(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"go test ./internal/frete/... -run TestFaixaRemota -count=1",
			"programa:go | subcomando:test | caminho:./internal/frete/... | opção:-run TestFaixaRemota | opção:-count=1"},
		{"rm -rf ./build && git push --force origin main",
			"programa:rm | opção:-rf | caminho:./build | operador:&& | programa:git | subcomando:push | opção:--force | argumento:origin | argumento:main"},
		{"FOO=1 make test 2>&1 | tail -20",
			"atribuição:FOO=1 | programa:make | argumento:test | redirecionamento:2>&1 | operador:| | programa:tail | opção:-20"},
		{"echo oi >> log.txt", "programa:echo | argumento:oi | redirecionamento:>> | caminho:log.txt"},
		{"sudo -u root /bin/rm x", "programa:sudo | opção:-u root | programa:/bin/rm | caminho:x"},
		{"env A=b ls -la", "programa:env | atribuição:A=b | programa:ls | opção:-la"},
		{"cp a b c/", "programa:cp | caminho:a | caminho:b | caminho:c/"},
		{"./rm -rf x", "desconhecida:./rm | desconhecida:-rf | desconhecida:x"},
		{"rm -rz x", "programa:rm | desconhecida:-rz | desconhecida:x"},
		{"git --bogus push x", "programa:git | desconhecida:--bogus | desconhecida:push | desconhecida:x"},
		{"git frob -f", "programa:git | desconhecida:frob | desconhecida:-f"},
		{"bash -c 'rm -rf x'", "programa:bash | opção:-c | desconhecida:'rm -rf x'"},
		{"ls | xargs rm -f", "programa:ls | operador:| | programa:xargs | desconhecida:rm | desconhecida:-f"},
		{`find . -name "*.o" -exec rm {} \; -print`,
			`programa:find | caminho:. | opção:-name "*.o" | opção:-exec | desconhecida:rm | desconhecida:{} | desconhecida:\; | opção:-print`},
		{"python3 x.py -v", "programa:python3 | caminho:x.py | argumento:-v"},
		{"git commit -am 'fix: a; b'", "programa:git | subcomando:commit | opção:-am 'fix: a; b'"},
		{"a && ls\n", "desconhecida:a | operador:&& | programa:ls"},
		{"go test ./... 2>&1|tail", "programa:go | subcomando:test | caminho:./... | redirecionamento:2>&1 | operador:| | programa:tail"},
		{"python -m pytest tests", "programa:python | opção:-m | desconhecida:pytest | desconhecida:tests"},
		{"cd -", "programa:cd | desconhecida:-"},
	} {
		parts, ok := Command(c.line)
		if !ok || show(parts) != c.want {
			t.Errorf("%q: ok=%v\n got %s\nwant %s", c.line, ok, show(parts), c.want)
		}
	}
}

var daily = []string{
	"git status", "git status --short", "git log --oneline -20", "git log --grep=reset", "git diff --stat main...HEAD",
	"git add -A && git commit -m \"feat: x\"", "git checkout -b feat/explica", "git -C /tmp/x branch --show-current", "git push -u origin feat/x",
	"git stash pop", "go build ./...", "go test -race ./...", "go vet ./...", "go mod tidy", "go run ./cmd/palco --help",
	"gofmt -l .", "npm install", "npm ci", "npm run lint -- --fix", "pnpm test", "make lint", "make -C sub build",
	"docker ps -a", "docker compose up -d", "docker logs -f api", "docker run --rm -it alpine sh", "docker exec -it db psql",
	"grep -rn \"func Command\" internal/", "grep -c x a.txt | sort -n", "rg -n --glob '*.go' TODO", "rg -l foo",
	"sed -n '1,80p' internal/provider/provider.go", "sed -i 's/a/b/g' x.go", "cat go.mod Makefile", "head -n 5 a.txt",
	"tail -f log.txt", "ls -la ~/.palco", "cd web && npm test", "mkdir -p a/b && touch a/b/c", "find . -name '*.go' -type f",
	"curl -sSL https://example.com/x.json -o x.json", "gh pr view 12 --json state", "gh pr create --title t --body b",
	"echo \"$HOME\" > /dev/null 2>&1", "node -e 'console.log(1)'", "kill -9 1234", "chmod +x run.sh", "mv a.go b.go; ls",
	"ação não-existe 'é'", "time go test ./...",
}

func TestCommandKeepsEveryByte(t *testing.T) {
	for _, line := range daily {
		parts, ok := Command(line)
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
			if p.Note == "" && p.Kind != "espaço" {
				t.Errorf("%q: %q without note", line, p.Text)
			}
		}
		if !ok || b.String() != line {
			t.Errorf("%q: ok=%v got %q", line, ok, b.String())
		}
	}
}

func TestCommandRefuses(t *testing.T) {
	for _, line := range []string{
		"", "   ", "echo $(date)", "echo \"$(date)\"", "echo `date`", "echo \"`date`\"", "cat <<EOF\nx\nEOF", "cat <<< x",
		"(cd a && ls)", "diff <(ls) b", "echo 'open", `echo "open`, `echo x\`, "echo $'a\\n'", "for f in a; do rm $f; done",
		"if true; then ls; fi", "{ ls; }", "ls\r\nrm x", "ls \x1b[2J", "ls \xff", "l\\\ns", "a | | b\x00", strings.Repeat("a ", maxLine),
	} {
		if parts, ok := Command(line); ok {
			t.Errorf("%.40q separated: %s", line, show(parts))
		}
	}
}

func TestShortNotes(t *testing.T) {
	var walk func(name string, p program)
	walk = func(name string, p program) {
		notes := []string{p.note}
		for _, n := range p.opts {
			notes = append(notes, n)
		}
		for _, a := range p.args {
			notes = append(notes, a.note)
		}
		for _, n := range notes {
			if len([]rune(n)) > 65 {
				t.Errorf("%s: long note %q", name, n)
			}
		}
		for s, sub := range p.subs {
			walk(name+" "+s, sub)
		}
	}
	for name, p := range programs {
		walk(name, p)
	}
	for _, name := range strings.Fields("rm mv cp mkdir touch cat ls cd echo head tail grep rg find sed git go npm pnpm make docker gh curl wget chmod chown sudo kill dd tee python node") {
		if _, ok := programs[name]; !ok {
			t.Errorf("no rule for %s", name)
		}
	}
}
