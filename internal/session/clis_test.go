package session

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// Pi and Antigravity tell their state by the protocol; their title is not a
// topic. One that is not installed is said to be missing.
func TestPiAndAntigravity(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	for _, name := range []string{"pi", "agy"} {
		path := filepath.Join(home, name)
		writeScript(t, path, "#!/bin/sh\nprintf '\\033]0;a title\\033\\\\\\033]7501;state=working\\033\\\\'\nexec sleep 100\n")
		m := request(home, "")
		m.Argv = []string{path}
		id := c.open(m)
		c.state(id, func(s protocol.SessionInfo) bool { return s.State == "working" && s.Topic == "" })

		m = request(home, "")
		m.Argv, m.Env = []string{name}, []string{"PATH=/nonexistent", "SHELL=/bin/sh", "HOME=" + home}
		c.send(m)
		if got := c.until(protocol.TypeError).Text; !strings.Contains(got, `"`+name+`" não encontrado no PATH`) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
