package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal"
)

// Large pastes and what comes with them all reach a program that reads slowly,
// through the background process, with each emulator.
func TestLargeInputReachesTheProgram(t *testing.T) {
	for _, name := range []string{"cvt", "tuiosvt"} {
		t.Run(name, func(t *testing.T) {
			home := newHome(t)
			paste := func(c string) string { return strings.Repeat(c, 6<<20) }
			want := paste("a") + paste("b") + "\x1b[A" + paste("c") + "END"
			conn, _, err := session.Connect()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(deadline))
			send := func(m protocol.Msg) {
				t.Helper()
				if err := conn.Send(m); err != nil {
					t.Fatal(err)
				}
			}
			send(protocol.Msg{
				Type: protocol.TypeOpen, Emulator: name, Cols: 80, Rows: 24, Dir: home, Env: os.Environ(),
				Argv: []string{"/bin/sh", "-c", "stty raw -echo; : > ready; sleep 1; dd bs=65536 2>/dev/null > in; sleep 100"},
			})
			opened, err := conn.Recv()
			if err != nil || opened.Type != protocol.TypeOpened {
				t.Fatalf("%+v %v", opened, err)
			}
			file(t, filepath.Join(home, "ready"), "")
			for _, m := range []protocol.Msg{
				{Type: protocol.TypePaste, Text: paste("a")},
				{Type: protocol.TypePaste, Text: paste("b")},
				{Type: protocol.TypeKey, Key: &terminal.Key{Code: uv.KeyUp}},
				{Type: protocol.TypePaste, Text: paste("c")},
				{Type: protocol.TypePaste, Text: "END"},
			} {
				m.ID = opened.ID
				send(m)
			}
			var got []byte
			waitFor(t, "the input", func() bool {
				got, _ = os.ReadFile(filepath.Join(home, "in"))
				return len(got) >= len(want)
			})
			if string(got) != want {
				t.Errorf("the program got %d bytes, not the %d sent in order", len(got), len(want))
			}
		})
	}
}
