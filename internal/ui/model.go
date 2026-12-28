// Package ui is the screen: a bar beside the frames of one session. It knows the
// connection only, never a pseudoterminal or an emulator.
package ui

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const (
	// colorWait bounds how long the outer terminal has to tell its colors.
	colorWait = 300 * time.Millisecond
	// retryEvery is the pause between attempts to connect again.
	retryEvery = time.Second
	sendWait   = 5 * time.Second
	maxSide    = 1000 // cells on each axis, as the background process accepts
)

const (
	msgReplaced = "aberto em outra janela"
	msgGone     = "a sessão não existe mais"
)

// Link is the connection to the background process.
type Link interface {
	Send(protocol.Msg) error
	Recv() (protocol.Msg, error)
	SetWriteDeadline(time.Time) error
	Close() error
}

// Connect returns a new connection, already past hello, and the live sessions.
type Connect func() (Link, []protocol.SessionInfo, error)

// Config is what the screen starts with: a session to open, or the id and
// program of a live one.
type Config struct {
	Conn    Link
	Connect Connect
	Open    *protocol.Msg // size and colors are filled in by the screen
	ID      string
	Program string
	Hangup  <-chan os.Signal // signals that ask the screen to leave
}

// incoming is one result of Recv; conn tells an old connection apart.
type incoming struct {
	conn Link
	msg  protocol.Msg
	err  error
}

type reconnected struct {
	conn     Link
	sessions []protocol.SessionInfo
	err      error
}

type (
	colorsTimedOut struct{}
	retry          struct{}
)

type model struct {
	conn        Link
	connect     Connect
	open        *protocol.Msg
	id, program string

	width, height int
	sized         bool
	fg, bg        string // #rrggbb, empty while not informed
	waited        bool   // the colors are not waited for any longer
	attached      bool   // open or show was sent

	frame  terminal.Frame
	exited bool
	code   int
	down   bool // the connection dropped
	prefix bool // ctrl+] was pressed
	notice string
	held   uint16         // mouse buttons pressed in the area, one bit each
	last   terminal.Mouse // the last mouse event sent

	farewell string // said after leaving
	err      error  // the failure that made the screen leave
}

func newModel(cfg Config) *model {
	return &model{conn: cfg.Conn, connect: cfg.Connect, open: cfg.Open, id: cfg.ID, program: cfg.Program}
}

// Init reads the connection and asks the outer terminal for its colors.
func (m *model) Init() tea.Cmd {
	return tea.Batch(recv(m.conn), graphemeWidth, tea.RequestBackgroundColor, tea.RequestForegroundColor,
		tea.Tick(colorWait, func(time.Time) tea.Msg { return colorsTimedOut{} }))
}

// graphemeWidth makes the renderer measure text as the emulator that laid out
// the frame does, also when the outer terminal does not report mode 2027;
// otherwise the end of a row with a joined emoji is cut off.
func graphemeWidth() tea.Msg {
	return tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset}
}

func recv(c Link) tea.Cmd {
	return func() tea.Msg {
		msg, err := c.Recv()
		return incoming{c, msg, err}
	}
}

func retryLater() tea.Cmd {
	return tea.Tick(retryEvery, func(time.Time) tea.Msg { return retry{} })
}

// Update handles one event of the outer terminal or of the connection. Any
// failure recorded ends the screen.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	if m.err != nil {
		cmd = tea.Quit
	}
	return m, cmd
}

func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.sized = msg.Width, msg.Height, true
		if m.attached {
			m.show()
		}
		m.start()
	case tea.BackgroundColorMsg:
		m.setColor(&m.bg, msg.Color)
	case tea.ForegroundColorMsg:
		m.setColor(&m.fg, msg.Color)
	case colorsTimedOut:
		m.waited = true
		m.start()
	case tea.KeyPressMsg:
		return m.key(msg.Key())
	case tea.PasteMsg:
		m.prefix, m.notice = false, ""
		m.input(protocol.Msg{Type: protocol.TypePaste, Text: msg.Content})
	case tea.MouseClickMsg:
		m.mouse(terminal.MousePress, msg.Mouse())
	case tea.MouseReleaseMsg:
		m.mouse(terminal.MouseRelease, msg.Mouse())
	case tea.MouseMotionMsg:
		m.mouse(terminal.MouseMotion, msg.Mouse())
	case tea.MouseWheelMsg:
		m.mouse(terminal.MouseWheel, msg.Mouse())
	case tea.FocusMsg:
		m.input(protocol.Msg{Type: protocol.TypeFocus, Focused: true})
	case tea.BlurMsg:
		m.input(protocol.Msg{Type: protocol.TypeFocus})
	case incoming:
		return m.receive(msg)
	case retry:
		connect := m.connect
		return func() tea.Msg {
			c, sessions, err := connect()
			return reconnected{c, sessions, err}
		}
	case reconnected:
		return m.resume(msg)
	}
	return nil
}

func (m *model) setColor(dst *string, c color.Color) {
	if c == nil {
		return
	}
	r, g, b, _ := c.RGBA()
	*dst = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
	if m.attached {
		m.show() // the answer came late
	}
	m.start()
}

// area is the size of the program, beside the bar.
func (m *model) area() (cols, rows int) {
	return max(1, min(m.width-barWidth, maxSide)), max(1, min(m.height, maxSide))
}

// start sends open or show, once the size is known and the colors are either
// known or not waited for any longer.
func (m *model) start() {
	if m.attached || !m.sized || (!m.waited && (m.fg == "" || m.bg == "")) {
		return
	}
	m.attached = true
	if m.open == nil {
		m.show()
		return
	}
	open := *m.open
	open.Cols, open.Rows = m.area()
	open.Fg, open.Bg = m.fg, m.bg
	m.send(open)
}

// show asks for the frames of the session, at the current size and colors.
func (m *model) show() {
	if m.id == "" || m.exited {
		return
	}
	cols, rows := m.area()
	m.send(protocol.Msg{Type: protocol.TypeShow, ID: m.id, Cols: cols, Rows: rows, Fg: m.fg, Bg: m.bg})
}

// input sends an event to the live session.
func (m *model) input(msg protocol.Msg) {
	if m.id == "" || !m.attached || m.exited {
		return
	}
	msg.ID = m.id
	m.send(msg)
}

// send writes in order, from Update. A failed write does not start a
// reconnection: only Recv does, so that a replaced message still unread is not
// lost and the other window is not taken over.
func (m *model) send(msg protocol.Msg) {
	if m.down {
		return
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(sendWait))
	switch err := m.conn.Send(msg); {
	case errors.Is(err, protocol.ErrTooLarge):
		m.notice = "grande demais para enviar"
		if msg.Type == protocol.TypeOpen { // nothing to show: the screen ends
			m.err = errors.New("o comando e o ambiente são grandes demais")
		}
	case errors.Is(err, os.ErrDeadlineExceeded):
		_ = m.conn.Close() // part of a line may be out; Recv ends
	}
}

func (m *model) receive(in incoming) tea.Cmd {
	if in.conn != m.conn || m.down {
		return nil
	}
	if errors.Is(in.err, protocol.ErrMalformed) {
		return recv(m.conn)
	}
	if in.err != nil {
		return m.lost()
	}
	msg := in.msg
	switch {
	case msg.Type == protocol.TypeReplaced:
		m.farewell = msgReplaced
		return tea.Quit
	case msg.Type == protocol.TypeOpened && m.open != nil:
		m.id, m.open = msg.ID, nil
		m.show()
	case msg.Type == protocol.TypeFrame && msg.ID == m.id && msg.Frame != nil:
		m.frame = *msg.Frame
	case msg.Type == protocol.TypeExited && msg.ID == m.id:
		m.exited, m.code, m.prefix = true, msg.Code, false
		if msg.Frame != nil {
			m.frame = *msg.Frame
		}
	case msg.Type == protocol.TypeError && m.open != nil:
		m.err = errors.New(Clean(msg.Text))
		return tea.Quit
	case msg.Type == protocol.TypeError && msg.ID == m.id && !m.exited:
		m.notice = msg.Text
	}
	return recv(m.conn)
}

// lost handles a dropped connection. An ended session has nothing to come back
// for, and a session being opened has no id to look for.
func (m *model) lost() tea.Cmd {
	_ = m.conn.Close()
	m.down = true
	switch {
	case m.exited:
		return nil
	case m.id == "":
		m.err = errors.New("a conexão caiu antes de a sessão abrir")
		return tea.Quit
	}
	return retryLater()
}

// resume takes a new connection, if the session is still there. It never opens
// a session.
func (m *model) resume(r reconnected) tea.Cmd {
	if r.err != nil {
		m.notice = r.err.Error()
		return retryLater()
	}
	if !slices.ContainsFunc(r.sessions, func(s protocol.SessionInfo) bool { return s.ID == m.id }) {
		_ = r.conn.Close()
		m.err = errors.New(msgGone)
		return tea.Quit
	}
	m.conn, m.down, m.notice = r.conn, false, ""
	if m.attached {
		m.show()
	}
	m.releaseHeld()
	m.start()
	return recv(m.conn)
}
