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
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/danielmalka/palco/internal/terminal"
)

// Version is the protocol number. It grows on a breaking change only; hello and
// close never change shape.
const Version = 2

// MaxMessage is the largest line, without its newline, that is sent or read.
const MaxMessage = 8 << 20

// MaxPanes is how many sessions a show can put in view, and MaxLayout the bytes
// of its Layout.
const (
	MaxPanes  = 4
	MaxLayout = 1024
)

// Messages a screen sends.
const (
	TypeHello = "hello"
	TypeOpen  = "open"
	// TypeShow puts in view the session of ID and those of Beside, and no other.
	// An error with its ID means that nothing changed. One of Beside that is not
	// live gets an error with its own ID, and the others are shown.
	TypeShow   = "show"
	TypeKey    = "key"
	TypePaste  = "paste"
	TypeMouse  = "mouse"
	TypeFocus  = "focus"
	TypeScroll = "scroll"
	TypeClose  = "close"
	// TypeBackground puts the session of ID in the background, or back.
	TypeBackground = "background"
	// TypePeek asks for the last lines of the session of ID; the reply has them
	// in Text, as plain text separated by newlines.
	TypePeek = "peek"
	// TypeCancel drops the opens still waiting for something, such as the shell
	// being asked for an alias. Each is answered with the error Cancelled. The
	// process confirms with a message of this type that lists the sessions, after
	// which none of those dropped is listed.
	TypeCancel = "cancel"
	// TypeHistory asks for the sessions of the history that match Text. The
	// reply has the same type, the Text asked, History, newest first, Code 1
	// when the history could not be read and Code 2 when only the newest 500
	// sessions are in History.
	TypeHistory = "history"
	// TypeResume opens again the session of ID: one of Past or, with Reopen, an
	// ended one of the history. The answer is the one of an open, with ID in
	// Text of opened and in ID of an error.
	TypeResume = "resume"
	// TypeWatch tells which session the owner is looking at: the one of Text,
	// empty when none is in front or the window has no focus. Its ID is always
	// WatchID, of no session, so that the error an older process answers it with
	// is taken for nothing.
	TypeWatch = "watch"
)

// What can be done with an entry of the history (HistoryEntry.Reopen), and
// what a resume of one asks for (Msg.Reopen: ReopenResume or ReopenNew). An
// older process sends none.
const (
	ReopenResume = "resume" // the conversation comes back, or a new one
	ReopenNew    = "new"    // only a new one
	ReopenBusy   = "busy"   // only a new one: the conversation is open elsewhere
	ReopenOpen   = "open"   // the session is still open
	ReopenLost   = "lost"   // no folder or program was recorded
)

// WatchID is the ID of a TypeWatch.
const WatchID = "-"

// ConfirmFolder is the Code of the error of a resume whose folder is in doubt:
// Text has it whole, and the resume is sent again with Confirmed to open there.
const ConfirmFolder = 1

// Leaving is the Code of the cancel of --encerrar-tudo: the process then leaves
// as soon as the sessions end, without waiting for any warning.
const Leaving = 1

// Cancelled is the text of the error of an open that was dropped.
const Cancelled = "abertura cancelada"

// TypeReport is sent by a program inside the session of ID, about itself, in
// Model, Used, Window, Percent and Topic, or with a Change of its tasks. It needs
// no hello and gets no reply, and does not replace the screen.
const TypeReport = "report"

// Messages the background process sends.
const (
	TypeSessions = "sessions"
	TypeOpened   = "opened"
	TypeFrame    = "frame"
	TypeExited   = "exited"
	TypeReplaced = "replaced"
	TypeError    = "error"
	// TypeWarning has in Text something to show the owner, of no request.
	TypeWarning = "warning"
)

// Errors of Conn. A malformed line leaves the connection usable; a line that is
// too large does not.
var (
	ErrMalformed = errors.New("malformed message")
	ErrTooLarge  = errors.New("message too large")
)

// VersionError reports a background process of another protocol. Its text is
// shown to the user.
type VersionError struct{ Running int }

func (e *VersionError) Error() string {
	return fmt.Sprintf("o processo em segundo plano usa o protocolo %d e este palco usa o %d. Nada foi encerrado. "+
		"Para encerrar as sessões e usar esta versão: palco --encerrar-tudo", e.Running, Version)
}

// Clean replaces what a terminal could obey or hide, such as control and
// direction characters, in text that did not come from the screen. Emoji stay
// whole.
func Clean(s string) string {
	const zwj = 0x200d // joins emoji
	flag := false      // after a black flag, whose tags name a region
	return strings.Map(func(r rune) rune {
		tag := flag && r >= 0xe0020 && r <= 0xe007f
		flag = r == 0x1f3f4 || tag && r != 0xe007f
		if tag || r == zwj || unicode.IsGraphic(r) {
			return r
		}
		return '?'
	}, s)
}

// SessionInfo describes a live session. It leaves the arguments out, which may
// hold typed text, and its strings are cut short when very long.
type SessionInfo struct {
	ID      string `json:"id"`
	Program string `json:"program"`
	Dir     string `json:"dir"`
	// Path is Dir as it was asked for: to open another session there, never to
	// be drawn, as it may hold what Dir has cleaned away.
	Path string `json:"path,omitempty"`
	// Unix time in milliseconds, greater for each session than for the one
	// opened before it.
	Started    int64 `json:"started"`
	Background bool  `json:"background,omitempty"`
	// What the program reports: working, idle, done, blocked or error, empty
	// when unknown.
	State string `json:"state,omitempty"`
	Busy  bool   `json:"busy,omitempty"` // something of it is working or blocked
	Topic string `json:"topic,omitempty"`
	// Model is empty and Window 0 when the program did not tell them.
	Model  string `json:"model,omitempty"`
	Used   int    `json:"used,omitempty"`   // tokens of the context
	Window int    `json:"window,omitempty"` // tokens the context holds
	// Percent of the context used, as the program counts it, which may be over
	// a part of the window. It means something only with a Window.
	Percent int `json:"percent,omitempty"`
	// Note is what a blocked program says it waits for, cleaned and short. It
	// is shown and never recorded.
	Note string `json:"note,omitempty"`
	// Total is 0 when the program told of no tasks. Tasks may be empty with a
	// Total, when only the count is known. Their titles are never recorded.
	Done  int    `json:"done,omitempty"`
	Total int    `json:"total,omitempty"`
	Tasks []Task `json:"tasks,omitempty"`
	// Requests is how many wait for the owner, and Asked grows each time they
	// change. Their content comes with TypeRequest.
	Requests int `json:"requests,omitempty"`
	Asked    int `json:"asked,omitempty"`
}

// Task is one of the tasks of a session.
type Task struct {
	Title string `json:"title"`
	Done  bool   `json:"done,omitempty"`
}

// TaskChange is one task a program reports to have created or changed.
type TaskChange struct {
	ID      string `json:"id,omitempty"` // empty when it cannot be matched
	Title   string `json:"title,omitempty"`
	Status  string `json:"status,omitempty"`
	Created bool   `json:"created,omitempty"`
	// Source is how a conversation started, such as "clear"; then nothing else
	// is told.
	Source string `json:"source,omitempty"`
}

// Pane is a session in view and the size it is shown at.
type Pane struct {
	ID   string `json:"id"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// Msg is any message; Type says which fields are meaningful. Unknown fields are
// ignored, so fields can be added.
type Msg struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	ID       string `json:"id,omitempty"`

	Argv []string `json:"argv,omitempty"`
	Dir  string   `json:"dir,omitempty"`
	Env  []string `json:"env,omitempty"`
	Cols int      `json:"cols,omitempty"`
	Rows int      `json:"rows,omitempty"`
	Fg   string   `json:"fg,omitempty"` // #rrggbb, empty when not informed
	Bg   string   `json:"bg,omitempty"`

	Beside []Pane `json:"beside,omitempty"` // in show, the sessions besides ID
	// Layout is how the window arranges them, kept in memory and never read by
	// the background process: in show, empty to forget it; in sessions, the last.
	Layout string `json:"layout,omitempty"`
	// Panes, in sessions, is how many can be in view, 0 in a process that shows
	// one only.
	Panes int `json:"panes,omitempty"`

	Key     *terminal.Key   `json:"key,omitempty"`
	Mouse   *terminal.Mouse `json:"mouse,omitempty"`
	Text    string          `json:"text,omitempty"` // pasted or peeked text, or the error
	Focused bool            `json:"focused,omitempty"`
	Delta   int             `json:"delta,omitempty"` // positive = older lines

	Background bool `json:"background,omitempty"`

	// In a report.
	Model   string `json:"model,omitempty"`
	Used    int    `json:"used,omitempty"`
	Window  int    `json:"window,omitempty"`
	Percent int    `json:"percent,omitempty"`
	Topic   string `json:"topic,omitempty"`
	// Thread identifies the conversation of the program.
	Thread string `json:"thread,omitempty"`
	// Confirmed, in resume, is that the owner saw the folder and wants it.
	Confirmed bool `json:"confirmed,omitempty"`
	// Reopen, in resume, is set for an entry of the history; empty for Past.
	Reopen string      `json:"reopen,omitempty"`
	Change *TaskChange `json:"change,omitempty"`

	Request  *Request  `json:"request,omitempty"`  // in asked
	Answered string    `json:"answered,omitempty"` // in asked, a Request.Key
	Requests []Request `json:"requests,omitempty"` // in request
	More     int       `json:"more,omitempty"`     // in request, those not sent

	Sessions []SessionInfo   `json:"sessions,omitempty"`
	Frame    *terminal.Frame `json:"frame,omitempty"`    // in exited, the last one
	Code     int             `json:"code,omitempty"`     // exit code, 128+n for signal n
	Activity []Event         `json:"activity,omitempty"` // in sessions, oldest first
	History  []HistoryEntry  `json:"history,omitempty"`
	// Past are the sessions open before a restart, in sessions, newest first.
	Past []HistoryEntry `json:"past,omitempty"`
}

// HistoryEntry is a session of the history.
type HistoryEntry struct {
	ID      string `json:"id"`
	CLI     string `json:"cli"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Started int64  `json:"started"` // Unix time in milliseconds
	Ended   int64  `json:"ended,omitempty"`
	Result  string `json:"result,omitempty"`
	// Resumable, in Past, is that the conversation comes back.
	Resumable bool `json:"resumable,omitempty"`
	// Dir, in Past and History, is the folder it opens in.
	Dir string `json:"dir,omitempty"`
	// Run, in History, is the program or alias it opens; Dir goes there too.
	Run string `json:"run,omitempty"`
	// Reopen, in History, is what can be done with it.
	Reopen string `json:"reopen,omitempty"`
}

// Event is one change of a session, as the background process saw it.
type Event struct {
	At      int64  `json:"at"` // Unix time in milliseconds
	ID      string `json:"id"`
	Project string `json:"project"`
	Kind    string `json:"kind"` // of the program, a provider.Kind
	What    string `json:"what"` // one of a fixed set of texts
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
