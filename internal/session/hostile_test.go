package session

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

// listenAsAnother serves the state directory's socket while this process
// expects its peers to belong to someone else.
func listenAsAnother(t *testing.T) *net.UnixListener {
	t.Helper()
	home := newHome(t)
	dir := filepath.Join(home, ".palco")
	if err := platform.PrepareDir(dir); err != nil {
		t.Fatal(err)
	}
	l, err := platform.Listen(socketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	peerUID = os.Getuid() + 1
	t.Cleanup(func() { peerUID = os.Getuid() })
	return l
}

func TestScreenSendsNothingToAnotherUser(t *testing.T) {
	l := listenAsAnother(t)
	said := make(chan string, 1)
	go func() {
		nc, err := l.Accept()
		if err != nil {
			return
		}
		data, _ := io.ReadAll(nc)
		said <- string(data)
	}()
	conn, _, err := Connect()
	if err == nil {
		_ = conn.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "another user") {
		t.Errorf("got %v", err)
	}
	select {
	case got := <-said:
		if got != "" {
			t.Errorf("sent %q", got)
		}
	case <-time.After(deadline):
		t.Fatal("the connection was not closed")
	}
}

func TestProcessRefusesAnotherUser(t *testing.T) {
	l := listenAsAnother(t)
	srv := &server{listener: l, sessions: map[string]*session{}, ended: map[string]bool{}, clients: map[*client]bool{}}
	done := make(chan struct{})
	go func() { defer close(done); srv.accept() }()
	defer func() { _ = l.Close(); <-done }()
	nc, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = nc.Close() }()
	if err := nc.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, _ = nc.Write([]byte(`{"type":"hello"}` + "\n"))
	// Closed with no reply: an end or a reset, not a timeout.
	n, err := nc.Read(make([]byte, 1))
	if n != 0 || err == nil || os.IsTimeout(err) {
		t.Errorf("read %d bytes, %v", n, err)
	}
}

func TestPasteIsWholeOrRefused(t *testing.T) {
	dir := t.TempDir()
	proc, err := platform.Start([]string{"/bin/sh", "-c",
		`stty raw -echo; printf '\033[?2004hON'; while [ ! -e go ]; do sleep 0.01; done; exec cat > got`},
		dir, []string{"PATH=/usr/bin:/bin"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(proc.Kill)
	a, b := net.Pipe()
	t.Cleanup(func() { _, _ = a.Close(), b.Close() })
	srv := &server{sessions: map[string]*session{}, ended: map[string]bool{}, screen: newClient(protocol.NewConn(a))}
	s := newSession(srv, protocol.Msg{Argv: []string{"sh"}, Cols: 80, Rows: 24}, cvtterm.New(terminal.Size{Cols: 80, Rows: 24}), proc)
	s.in.max = 300 << 10
	srv.sessions[s.id] = s
	srv.running.Add(1)
	done := make(chan struct{})
	go func() { defer close(done); srv.supervise(s) }()
	defer func() { s.close(); await(t, "the end", done) }()

	waitFor(t, "bracketed paste on", func() bool {
		f, _ := s.frame()
		return contains("ON")(f)
	})
	paste := func(text string) error {
		return srv.act(srv.screen, s, protocol.Msg{Type: protocol.TypePaste, Text: text})
	}
	// Twice over the limit while nobody reads: refused, each time with a warning.
	for range 2 {
		if err := paste(strings.Repeat("b", 400<<10)); err == nil || !strings.Contains(err.Error(), "paste refused") {
			t.Errorf("refusal: %v", err)
		}
	}
	whole := strings.Repeat("a", 100<<10)
	if err := paste(whole); err != nil {
		t.Errorf("a paste that fits: %v", err)
	}
	if err := srv.act(srv.screen, s, protocol.Msg{Type: protocol.TypeKey, Key: &terminal.Key{Code: 'z', Text: "z"}}); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(dir, "go"))
	want := "\x1b[200~" + whole + "\x1b[201~z"
	var got []byte
	for end := time.Now().Add(10 * time.Second); len(got) < len(want) && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		got, _ = os.ReadFile(filepath.Join(dir, "got"))
	}
	time.Sleep(100 * time.Millisecond) // nothing more may follow
	got, _ = os.ReadFile(filepath.Join(dir, "got"))
	if string(got) != want {
		t.Errorf("program got %d bytes (%d of the refused paste), want %d", len(got), strings.Count(string(got), "b"), len(want))
	}
}
