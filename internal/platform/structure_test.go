package platform

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const why = "; creack/pty passed an address as a uintptr and opened another program's terminal: " +
	"terminals are opened by internal/platform/open.go only"

// The shapes that led to a wrong terminal stay out of the module, tests
// included.
func TestNothingCanOpenAnotherTerminal(t *testing.T) {
	root := filepath.Join("..", "..")
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	// No pseudoterminal library comes in without being decided.
	for line := range strings.Lines(string(mod)) {
		line, _, _ = strings.Cut(line, "//")
		for _, path := range strings.Fields(line) {
			if strings.Contains(path, "/") && strings.Contains(strings.ToLower(path), "pty") {
				t.Error("go.mod requires " + path + why)
			}
		}
	}
	files := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		files++
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		platform := strings.Contains(filepath.ToSlash(path), "internal/platform/")
		for _, broken := range forbidden(file, platform, platform && d.Name() == "open.go") {
			t.Errorf("%s: %s%s", set.Position(broken.pos), broken.what, why)
		}
		return nil
	})
	if err != nil || files == 0 {
		t.Fatalf("read %d files: %v", files, err)
	}
}

type found struct {
	pos  token.Pos
	what string
}

// forbidden is what a file must not have. Comments are not read.
// The opener of terminals takes the other end from the master, never by name.
func forbidden(file *ast.File, platform, opener bool) (all []found) {
	ast.Inspect(file, func(n ast.Node) bool {
		add := func(what string) { all = append(all, found{n.Pos(), what}) }
		switch n := n.(type) {
		case *ast.ImportSpec:
			switch path, _ := strconv.Unquote(n.Path.Value); {
			case strings.HasPrefix(path, "github.com/creack/pty"):
				add("imports " + path)
			// However an address became a number, it took this import.
			case path == "unsafe":
				add("imports unsafe, use golang.org/x/sys/unix")
			}
			return false
		case *ast.BasicLit:
			value, _ := strconv.Unquote(n.Value)
			if !platform && strings.Contains(value, "/dev/ptmx") || (!platform || opener) && strings.Contains(value, "/dev/pts") {
				add("names " + value)
			}
		case *ast.Ident:
			if !platform && n.Name == "TIOCGPTN" {
				add("uses TIOCGPTN")
			}
		}
		return true
	})
	return all
}

// The environment of another process holds its secrets: no code reads it, tests
// included, which would read that of the Palco of the owner too.
func TestNothingReadsAnEnvironmentOfAProcess(t *testing.T) {
	secret := "/" + "environ"
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, secret) {
				t.Errorf("%s: %s reads the environment of a process", set.Position(lit.Pos()), lit.Value)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
