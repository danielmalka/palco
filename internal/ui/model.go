// Package ui is the screen: a card per session beside the frames of one of them.
// It knows the connection only, never a pseudoterminal or an emulator.
package ui

import (
	"cmp"
	"errors"
	"fmt"
	"image/color"
	"os"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const (
	// colorWait bounds how long the outer terminal has to tell its colors.
	colorWait = 300 * time.Millisecond
	// blinkEvery is half of the 1.2 s blink of the prototype.
	blinkEvery = 600 * time.Millisecond
	// warningFor is how long a warning of the start stays without a key.
	warningFor = 8 * time.Second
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

// Connect returns a new connection, already past hello, and the reply to it.
type Connect func() (Link, protocol.Msg, error)

// Config is what the screen starts with: the live sessions and, maybe, one to
// open.
type Config struct {
	Conn     Link
	Connect  Connect
	Open     *protocol.Msg // size and colors are filled in by the screen
	Sessions []protocol.SessionInfo
	Panes    int              // how many sessions the process shows at once, 0 for one
	Layout   string           // the division the window before left
	Env      []string         // of this window, for sessions it opens
	Dir      string           // the folder this window was started in
	Hangup   <-chan os.Signal // signals that ask the screen to leave
	Settings string           // the file of the settings, empty for the defaults only
	// PickFolder opens the folder dialog of the system, nil where there is none.
	PickFolder PickFolder
}

// incoming is one result of Recv; conn tells an old connection apart.
type incoming struct {
	conn Link
	msg  protocol.Msg
	err  error
}

type reconnected struct {
	conn  Link
	reply protocol.Msg
	err   error
}

type (
	colorsTimedOut struct{}
	retry          struct{}
	blink          struct{}
	minute         struct{} // the ages on screen moved on
	hushed         struct{} // the warning of the start was told for long enough
)

type model struct {
	conn    Link
	connect Connect
	open    *protocol.Msg

	cards  []card // newest first, none in the background
	sel    string // the id of the shown session, empty when none
	roll   int    // the first card in view
	hidden []card // the sessions in the background

	// The division of the screen, see panes.go.
	split     split
	splitting *dividing // the direction is being chosen
	maxPanes  int       // how many sessions the process shows at once
	openOver  string    // the focus kept, whose pane the command takes
	drag      *int      // the divider is held; the share it had then

	activity []protocol.Event // as the background process told, oldest first
	past     pastList         // see past.go
	appr     approval         // see approval.go
	// The window has no focus; a terminal that does not tell counts as having it.
	// watched is what the process was last told is looked at.
	blurred bool
	watched string
	row     mark // the chosen row of the overview

	screen  screen
	help    bool
	confirm *confirm
	form    form
	asked   *protocol.Msg // the open the form is waiting for
	away    bool          // the owner left the form before it came
	backID  string        // chosen on the background screen
	backEnd bool          // "Encerrar" has the focus there
	peek    string        // the preview of the chosen one
	want    string        // the session to show once it is back from the background
	env     []string
	dir     string
	pickState

	width, height int
	sized         bool
	fg, bg        string // #rrggbb, empty while not informed
	waited        bool   // the colors are not waited for any longer
	attached      bool   // open or show was sent

	settings string        // the path of the settings file
	set      config.Config // the settings in effect
	opts     prefs         // the settings screen
	hist     history       // the history screen

	down   bool // the connection dropped
	prefix bool // the prefix was pressed
	notice string
	// What is ignored for a moment, see quiet.go.
	quietUntil time.Time // everything sent to the program
	ticking    bool      // a minute timer is on its way
	clickUntil time.Time // clicks on the program, after one that opened it
	// For the session of want: the screen it was asked on, what was typed there
	// since, and that the last event brought it.
	wantOn     screen
	queued     []protocol.Msg
	queueUntil time.Time
	shut       bool // nothing more is queued
	arrived    bool
	warning    string // of the settings, told at the start for a while
	// The letter of a shortcut, see quiet.go.
	late         late
	letter       bool      // the last key was the letter of a shortcut
	tellsRepeats bool      // the terminal tells the repeats of a key
	keyUntil     time.Time // quietKey only
	quietKey     rune
	closed       bool           // the last key closed a dialog or a form
	held         uint16         // mouse buttons pressed in the area, one bit each
	last         terminal.Mouse // the last mouse event sent
	marked       *selection     // the left button held on a pane

	// A timer runs only while a card needs the owner.
	blinking, faded bool

	farewell string // said after leaving
	err      error  // the failure that made the screen leave
}

func newModel(cfg Config) *model {
	m := &model{conn: cfg.Conn, connect: cfg.Connect, open: cfg.Open, env: cfg.Env, dir: cfg.Dir}
	// A command is shown at once; without one the window opens on the overview.
	if cfg.Open == nil {
		m.screen = screenOverview
	}
	// Before the first show, which erases the one kept.
	if m.maxPanes = cfg.Panes; m.maxPanes >= 2 {
		m.restore(cfg.Layout)
	}
	// Nothing is in front, and takes what is typed, before the command opens.
	if cfg.Open != nil {
		m.openOver, m.sel = m.sel, ""
	}
	m.list(cfg.Sessions)
	m.settings, m.pickFolder = cfg.Settings, cfg.PickFolder
	m.loadSettings()
	// Said at once: the owner may not open the settings screen.
	if warnings := slices.Concat(m.opts.warnings, config.Conflicts(m.set)); len(warnings) > 0 {
		m.warning = warnings[0] // apart from notice, which a session shown clears
	}
	return m
}

// Init reads the connection and asks the outer terminal for its colors.
func (m *model) Init() tea.Cmd {
	var hush tea.Cmd
	if m.warning != "" {
		hush = tea.Tick(warningFor, func(time.Time) tea.Msg { return hushed{} })
	}
	return tea.Batch(hush, recv(m.conn), graphemeWidth, tea.RequestBackgroundColor, tea.RequestForegroundColor,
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
	cmd = m.followPick(cmd)
	// Walked away from, the session asked for is not put in front later.
	m.away = m.asked != nil && (m.away || m.screen != screenNew)
	m.pickFollow()
	m.syncApproval()
	// What the choice was about is gone.
	if d := m.splitting; d != nil && (m.screen != screenSession || m.sel != d.from) {
		m.splitting = nil
	}
	m.tellWatched()
	// The overview and the background show ages, which move by the minute.
	if !m.ticking && (m.screen == screenOverview || m.screen == screenBack) {
		m.ticking = true
		cmd = tea.Batch(cmd, tea.Tick(time.Minute, func(time.Time) tea.Msg { return minute{} }))
	}
	switch {
	case m.err != nil:
		cmd = tea.Quit
	case !m.blinking && m.waiting() > 0:
		m.blinking = true
		cmd = tea.Batch(cmd, tea.Tick(blinkEvery, func(time.Time) tea.Msg { return blink{} }))
	}
	return m, cmd
}

func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		was, sized := m.views()[0].area, m.sized
		m.width, m.height, m.sized = msg.Width, msg.Height, true
		if sized {
			m.pauseIfMoved(was)
		}
		m.reveal()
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
		m.flush() // typed before
		m.prefix, m.notice = false, ""
		switch {
		case m.awaiting():
			m.shut = true
		case m.holding():
		case m.onCLI():
			m.input(protocol.Msg{Type: protocol.TypePaste, Text: msg.Content})
		case m.screen == screenNew && m.confirm == nil && !m.help:
			m.form.add(msg.Content)
		case m.screen == screenHistory && m.hist.searching && m.confirm == nil && !m.help:
			m.addQuery(msg.Content)
		}
	case picked:
		m.takeFolder(msg)
	case heldDue:
		m.due(msg)
	case hushed:
		m.warning = ""
	case tea.MouseClickMsg:
		return m.mouse(terminal.MousePress, msg.Mouse())
	case tea.MouseReleaseMsg:
		return m.mouse(terminal.MouseRelease, msg.Mouse())
	case tea.MouseMotionMsg:
		return m.mouse(terminal.MouseMotion, msg.Mouse())
	case tea.MouseWheelMsg:
		return m.mouse(terminal.MouseWheel, msg.Mouse())
	case tea.FocusMsg:
		m.blurred = false
		m.input(protocol.Msg{Type: protocol.TypeFocus, Focused: true})
	case tea.BlurMsg:
		m.blurred = true
		m.input(protocol.Msg{Type: protocol.TypeFocus})
	case incoming:
		return m.unasked(func() tea.Cmd { return m.receive(msg) })
	case retry:
		connect := m.connect
		return func() tea.Msg {
			c, reply, err := connect()
			return reconnected{c, reply, err}
		}
	case reconnected:
		return m.unasked(func() tea.Cmd { return m.resume(msg) })
	case minute:
		m.ticking = false // Update starts another while it is needed
	case blink:
		m.blinking, m.faded = false, !m.faded && m.waiting() > 0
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
	a := m.viewsOf(m.split, m.openOver)[0].area
	open.Cols, open.Rows = a.w, a.h
	open.Fg, open.Bg = m.fg, m.bg
	m.send(open)
}

// tellWatched says which session the owner is looking at, when that changes.
func (m *model) tellWatched() {
	id := ""
	if m.screen == screenSession && m.confirm == nil && !m.help && m.splitting == nil && !m.blurred {
		id = m.sel
	}
	// An ended one alone in view: the process may still have the one of before as
	// shown, and would take it for looked at.
	if !slices.ContainsFunc(m.views(), func(v view) bool { c := m.card(v.id); return c != nil && !c.exited }) {
		id = ""
	}
	// Not while a command is being opened: an error of an older process would
	// then be taken for one of the open.
	if m.attached && !m.down && m.open == nil && id != m.watched {
		m.watched = id
		m.send(protocol.Msg{Type: protocol.TypeWatch, ID: protocol.WatchID, Text: id})
	}
}

// input sends an event to the live session.
func (m *model) input(msg protocol.Msg) {
	if m.sel == "" || !m.attached || m.ended() {
		return
	}
	msg.ID = m.sel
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
	case errors.Is(err, protocol.ErrTooLarge) && msg.Type == protocol.TypeOpen && m.open == nil:
		m.asked, m.form.fail = nil, "o comando e o ambiente são grandes demais"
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
	case msg.Type == protocol.TypeError && m.want != "" && msg.ID == m.want:
		m.want = "" // it will not come
	case msg.Type == protocol.TypeRequest:
		m.takeRequests(msg)
	case msg.Type == protocol.TypeHistory:
		m.found(msg)
	case msg.Type == protocol.TypeWarning:
		m.notice = protocol.Clean(msg.Text)
	// A process of the version before does not know the history.
	case msg.Type == protocol.TypeError && msg.ID == "" && msg.Text == unknownType && m.hist.waiting:
		m.hist.waiting, m.hist.fail = false, msgOld
	case msg.Type == protocol.TypeSessions:
		m.activity, m.past.entries = msg.Activity, msg.Past
		m.list(msg.Sessions)
	case msg.Type == protocol.TypeOpened && msg.Text != "" && msg.Text == m.past.sending:
		m.reopened(msg.ID)
	case msg.Type == protocol.TypeError && msg.ID != "" && msg.ID == m.past.sending && msg.Code == protocol.ConfirmFolder:
		m.doubted(msg.Text)
	case msg.Type == protocol.TypeError && msg.ID != "" && msg.ID == m.past.sending:
		m.refused(msg.Text)
	case msg.Type == protocol.TypeOpened && m.open != nil:
		m.sel = cmp.Or(m.sel, m.openOver) // the command takes the focused pane, as any session chosen
		m.opened(msg.ID, m.open)
		m.open = nil
	case msg.Type == protocol.TypeOpened && m.asked != nil && m.away:
		m.asked = nil // the list brings it
	case msg.Type == protocol.TypeOpened && m.asked != nil:
		m.screen = screenSession
		m.part(m.form.split, msg.ID)
		m.opened(msg.ID, m.asked)
		m.asked = nil
		// The Enter that sent the form may still be down.
		m.waitFor(tea.KeyEnter)
	case msg.Type == protocol.TypePeek && msg.ID == m.backID:
		m.peek = msg.Text
	// Also of a session not in front: the process does not send it again while it
	// stays as it is.
	case msg.Type == protocol.TypeFrame && msg.Frame != nil:
		if i := m.index(msg.ID); i >= 0 {
			m.cards[i].frame = *msg.Frame
		}
	case msg.Type == protocol.TypeExited:
		if m.screen == screenHistory {
			m.search() // its end is already written
		}
		if i := m.index(msg.ID); i >= 0 {
			c := &m.cards[i]
			c.exited, c.code = true, msg.Code
			if msg.Frame != nil {
				c.frame = *msg.Frame
			}
			if msg.ID == m.sel {
				m.prefix = false
			}
			// Closed from the dialog: its card goes too.
			switch {
			case c.closing:
				m.closeCard(msg.ID)
			case m.split.has(msg.ID) && m.attached:
				m.show() // of those still live
			}
		}
	case msg.Type == protocol.TypeError && m.open != nil:
		m.err = errors.New(protocol.Clean(msg.Text))
		return tea.Quit
	case msg.Type == protocol.TypeError && msg.ID == "" && msg.Text == protocol.Cancelled:
		m.asked = nil
	case msg.Type == protocol.TypeError && m.asked != nil && msg.ID == "":
		if m.away {
			m.notice = "não abriu: " + msg.Text
		}
		m.asked, m.form.fail = nil, "não abriu: "+msg.Text
	case msg.Type == protocol.TypeError && msg.ID == m.sel && !m.ended():
		m.notice = msg.Text
	}
	return recv(m.conn)
}
