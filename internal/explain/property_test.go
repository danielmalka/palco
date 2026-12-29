package explain

import (
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// corpus is every text of the tests of this package, the dangerous lines among
// them, and lines made of the signs of a shell as the differential test makes.
func corpus(t *testing.T) (lines []string) {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		file, err := parser.ParseFile(gotoken.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == gotoken.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && len(s) < 1000 {
					lines = append(lines, s)
				}
			}
			return true
		})
	}
	random := rand.New(rand.NewPCG(1, 2))
	atoms := []string{"q", "rm", "cp", "-rf", "/etc/x", "find", "-exec", "FOO=1", "curl", "sh", " ", " ", " ", "'", `"`, `\`, "$",
		"{", "}", "*", "#", ";", "&", "|", "<", ">", "<<", "(", ")", "`", "\n", "$(", "git", "push", "-f", "=", "-o",
		"z", "?", "[", "]", "~", "!", "1", "2", "é", "<1-2>", "<->", ">!", `"$a`, "$a[1]", ":h", "+", "^", "%"}
	for range 4000 {
		var b strings.Builder
		for range 1 + random.IntN(14) {
			b.WriteString(atoms[random.IntN(len(atoms))])
		}
		lines = append(lines, b.String())
	}
	return lines
}

// A comment added to a line, before or after, takes no alert away.
func TestCommentsOnlyAddAlerts(t *testing.T) {
	failed := 0
	for _, x := range corpus(t) {
		want := slices.DeleteFunc(Dangers(x), func(d string) bool { return d == dangerTexts[dTooLong] })
		for _, line := range []string{x + " # nota", "ls # don't\n" + x} {
			got := Dangers(line)
			for _, d := range want {
				if !slices.Contains(got, d) {
					t.Errorf("%q lost %q", line, d)
					failed++
				}
			}
		}
		if failed > 10 {
			t.FailNow()
		}
	}
}

func TestWhatACommentSeemsToHide(t *testing.T) {
	for _, line := range []string{"ls # x \\\necho $(./x)", "cat <<EOF\n# $(./x)\nEOF", "cat <<EOF\n# don't $(./x)\nEOF",
		"cat <<EOF\n# don't\nFOO=1 ls\nEOF"} {
		want := dangerTexts[dDynamic]
		if strings.Contains(line, "FOO=1") {
			want = dangerTexts[dVar]
		}
		if !slices.Contains(Dangers(line), want) {
			t.Errorf("%q: %v", line, Dangers(line))
		}
	}
}
