package protocol

import (
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func pipe(t *testing.T) (net.Conn, *Conn) {
	t.Helper()
	a, b := net.Pipe()
	c := NewConn(b)
	t.Cleanup(func() { _ = a.Close(); _ = c.Close() })
	if err := errors.Join(a.SetDeadline(time.Now().Add(5*time.Second)), c.SetDeadline(time.Now().Add(5*time.Second))); err != nil {
		t.Fatal(err)
	}
	return a, c
}

func TestRecv(t *testing.T) {
	raw, c := pipe(t)
	go func() {
		_, _ = raw.Write([]byte("nonsense\n" + `{"type":"hello","protocol":1,"future":true}` + "\n"))
		_, _ = raw.Write([]byte(strings.Repeat("a", MaxMessage+1) + "\n"))
	}()
	if _, err := c.Recv(); !errors.Is(err, ErrMalformed) {
		t.Fatalf("malformed line: %v", err)
	}
	m, err := c.Recv()
	if err != nil || m.Type != TypeHello || m.Protocol != Version {
		t.Fatalf("unknown field: %+v, %v", m, err)
	}
	if _, err := c.Recv(); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized line: %v", err)
	}
}

func TestSendRefusesOversized(t *testing.T) {
	_, c := pipe(t)
	if err := c.Send(Msg{Type: TypePaste, Text: strings.Repeat("a", MaxMessage)}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}
