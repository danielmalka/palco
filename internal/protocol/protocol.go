// Package protocol defines the messages between a Palco screen and the
// background process, one JSON object per line.
package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/danielmalka/palco/internal/terminal"
)

// Version is the protocol number. It grows on a breaking change only; hello and
// close never change shape.
const Version = 1

// MaxMessage is the largest line, without its newline, that is sent or read.
const MaxMessage = 8 << 20

// Messages a screen sends.
const (
	TypeHello  = "hello"
	TypeOpen   = "open"
	TypeShow   = "show"
	TypeKey    = "key"
	TypePaste  = "paste"
	TypeMouse  = "mouse"
	TypeFocus  = "focus"
	TypeScroll = "scroll"
	TypeClose  = "close"
)

// Messages the background process sends.
const (
	TypeSessions = "sessions"
	TypeOpened   = "opened"
	TypeFrame    = "frame"
	TypeExited   = "exited"
	TypeReplaced = "replaced"
	TypeError    = "error"
)

// Errors of Conn. A malformed line leaves the connection usable; a line that is
// too large does not.
var (
	ErrMalformed = errors.New("malformed message")
	ErrTooLarge  = errors.New("message too large")
)

// SessionInfo describes a live session. It leaves the arguments out, which may
// hold typed text, and both strings are cut short when very long.
type SessionInfo struct {
	ID      string `json:"id"`
	Program string `json:"program"`
	Dir     string `json:"dir"`
}

// Msg is any message; Type says which fields are meaningful. Unknown fields are
// ignored, so fields can be added.
type Msg struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	ID       string `json:"id,omitempty"`

	Argv     []string `json:"argv,omitempty"`
	Dir      string   `json:"dir,omitempty"`
	Env      []string `json:"env,omitempty"`
	Emulator string   `json:"emulator,omitempty"`
	Cols     int      `json:"cols,omitempty"`
	Rows     int      `json:"rows,omitempty"`
	Fg       string   `json:"fg,omitempty"` // #rrggbb, empty when not informed
	Bg       string   `json:"bg,omitempty"`

	Key     *terminal.Key   `json:"key,omitempty"`
	Mouse   *terminal.Mouse `json:"mouse,omitempty"`
	Text    string          `json:"text,omitempty"` // pasted text, or the error
	Focused bool            `json:"focused,omitempty"`
	Delta   int             `json:"delta,omitempty"` // positive = older lines

	Sessions []SessionInfo   `json:"sessions,omitempty"`
	Frame    *terminal.Frame `json:"frame,omitempty"` // in exited, the last one
	Code     int             `json:"code,omitempty"`  // exit code, 128+n for signal n
}

// Conn sends and receives messages. Send is safe for concurrent use; Recv must
// be called from one goroutine.
type Conn struct {
	nc    net.Conn
	lines *bufio.Scanner
	mu    sync.Mutex
}

// NewConn wraps a connection.
func NewConn(nc net.Conn) *Conn {
	lines := bufio.NewScanner(nc)
	lines.Buffer(nil, MaxMessage+1)
	return &Conn{nc: nc, lines: lines}
}

// Send writes one message.
func (c *Conn) Send(m Msg) error {
	var line bytes.Buffer
	enc := json.NewEncoder(&line)
	// Nothing here goes into HTML, and escaping it takes six bytes for one.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return fmt.Errorf("encode %s: %w", m.Type, err)
	}
	data := line.Bytes() // ends with the newline
	if len(data) > MaxMessage+1 {
		return ErrTooLarge
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.nc.Write(data); err != nil {
		return fmt.Errorf("send %s: %w", m.Type, err)
	}
	return nil
}

// Recv reads one message.
func (c *Conn) Recv() (Msg, error) {
	var m Msg
	if !c.lines.Scan() {
		switch err := c.lines.Err(); {
		case errors.Is(err, bufio.ErrTooLong):
			return m, ErrTooLarge
		case err != nil:
			return m, fmt.Errorf("receive: %w", err)
		}
		return m, fmt.Errorf("receive: %w", net.ErrClosed)
	}
	if err := json.Unmarshal(c.lines.Bytes(), &m); err != nil {
		// The decoder's text quotes the input, which may hold typed data.
		return Msg{}, ErrMalformed
	}
	return m, nil
}

// SetDeadline bounds pending and future Send and Recv; zero removes the bound.
func (c *Conn) SetDeadline(t time.Time) error { return c.nc.SetDeadline(t) }

// SetWriteDeadline bounds Send only.
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.nc.SetWriteDeadline(t) }

// Close closes the connection.
func (c *Conn) Close() error { return c.nc.Close() }
