package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// A process of another protocol found on reconnecting ends the screen, rather
// than being tried again.
func TestReconnectToAnotherProtocolLeaves(t *testing.T) {
	m := newModel(Config{Sessions: []protocol.SessionInfo{{ID: "S"}}})
	m.down = true
	_, cmd := m.Update(reconnected{err: fmt.Errorf("connect: %w", &protocol.VersionError{Running: 1})})
	if cmd == nil || m.err == nil {
		t.Fatalf("still trying: %v", m.err)
	}
}

// The screen knows the connection only.
func TestImports(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, banned := range []string{"charm.land/cvt", "tuios.dev/", "github.com/creack/pty", "/internal/terminal/", "/internal/platform", "/internal/session"} {
			if strings.Contains(dep, banned) {
				t.Errorf("depends on %s", dep)
			}
		}
	}
}
