package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// The folder offered is told apart on screen and opened as it is.
func TestFoldersOffered(t *testing.T) {
	root := t.TempDir()
	long := filepath.Join(root, strings.Repeat("d", 40), "fim", "do", "caminho")
	for name, shown := range map[string]string{
		"a\x01b":           "a�b",
		"p\ufe0f":          "p�",
		"v\u00a0w":         "v�w",
		long[len(root)+1:]: "d/fim/do/caminho",
	} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		s := info("a", "sh", protocol.Clean(dir), 1)
		s.Path = dir
		m, f := window(t, 140, 40, s)
		f.take()
		m.openNew()
		all := screenText(m)
		if !strings.Contains(all, shown) {
			t.Errorf("no %q in\n%s", shown, all)
		}
		if name == long[len(root)+1:] && !strings.Contains(all, "(•) …") {
			t.Errorf("not cut at the start:\n%s", all)
		}
		m.form.kind, m.form.dir = 5, 0
		press(m, tea.KeyEnter, 0)
		if got := f.take(); len(got) != 1 || got[0].Dir != dir {
			t.Errorf("%q: sent %+v", name, got)
		}
	}
}
