package session

import (
	"path/filepath"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// maxActivity is how many events are kept, in memory only.
const maxActivity = 50

// happened is the fixed text for a change of state, empty when there is
// nothing to tell. Back to work after being blocked is not a new start.
func happened(from, to string) string {
	switch {
	case from == to:
	case to == "working" && from != "blocked":
		return "começou"
	case to == "blocked":
		return "precisa de você"
	case to == "done":
		return "terminou"
	}
	return ""
}

// record adds an event of s, dropping the oldest. The caller holds mu. Nothing
// the program wrote goes in it.
func (srv *server) record(s *session, what string) {
	if what == "" {
		return
	}
	srv.activity = append(srv.activity, protocol.Event{
		At: time.Now().UnixMilli(), ID: s.id, Project: clip(filepath.Base(s.dir), maxProgram),
		Kind: string(provider.Of(s.program)), What: what,
	})
	if n := len(srv.activity); n > maxActivity {
		srv.activity = srv.activity[n-maxActivity:]
	}
}
