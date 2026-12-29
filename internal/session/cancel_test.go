package session

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/protocol"
)

// endAllAgainst runs closeAll, with an empty list from hello, against a process
// that answers the cancel with reply and ends what it is asked to.
func endAllAgainst(t *testing.T, reply protocol.Msg) (int, error) {
	t.Helper()
	ours, theirs := net.Pipe()
	process := protocol.NewConn(theirs)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			m, err := process.Recv()
			if err != nil {
				return
			}
			switch m.Type {
			case protocol.TypeCancel:
				err = process.Send(reply)
			case protocol.TypeClose:
				err = process.Send(protocol.Msg{Type: protocol.TypeExited, ID: m.ID})
			}
			if err != nil {
				return
			}
		}
	}()
	conn := protocol.NewConn(ours)
	n, err := closeAll(conn, nil)
	_ = conn.Close()
	<-done
	return n, err
}

// A session listed between hello and the cancel is in the confirmation, and is
// ended. A process of a version before answers with an error, which is enough.
func TestEndAllWaitsForTheCancel(t *testing.T) {
	n, err := endAllAgainst(t, protocol.Msg{Type: protocol.TypeCancel, Sessions: []protocol.SessionInfo{{ID: "late"}}})
	if n != 1 || err != nil {
		t.Errorf("ended %d: %v", n, err)
	}
	began := time.Now()
	n, err = endAllAgainst(t, protocol.Msg{Type: protocol.TypeError, Text: "unknown message type"})
	if n != 0 || err != nil || time.Since(began) > time.Second {
		t.Errorf("an old process: ended %d after %v: %v", n, time.Since(began), err)
	}
}

func TestCancelIsConfirmed(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.open(request(home, "cat"))
	c.send(protocol.Msg{Type: protocol.TypeCancel})
	if got := c.until(protocol.TypeCancel); len(got.Sessions) != 1 || got.Sessions[0].ID != id {
		t.Errorf("confirmed with %+v", got.Sessions)
	}
}

// Cancelled before its program starts, an open does not run it. The program here
// is one that cannot start, so that trying to would be told.
func TestCancelledOpenStartsNothing(t *testing.T) {
	home := newHome(t)
	path := filepath.Join(home, "broken")
	if err := os.WriteFile(path, []byte("#!/no/such/interpreter\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cancel := make(chan struct{})
	close(cancel)
	srv := &server{}
	m := request(home, "")
	m.Argv = []string{path}
	if err := srv.open(nil, m, cancel, nil); !errors.Is(err, errCancelled) {
		t.Errorf("open: %v", err)
	}
}
