// Package terminal defines the terminal emulator Palco embeds, independent of
// the library that implements it.
package terminal

import "image/color"

// ScrollbackLines is the history each emulator adapter keeps per session, so
// that a full one stays within the memory ceiling of ADR-001.
const ScrollbackLines = 4000

// Size is a terminal size in cells.
type Size struct{ Cols, Rows int }

// CursorShape is the shape of the cursor.
type CursorShape int

// Cursor shapes. A terminal starts with a blinking block.
const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

// Frame is what the emulator shows at one moment.
type Frame struct {
	Lines            []string // exactly Rows entries, styled ANSI text
	CursorX, CursorY int
	CursorVisible    bool // false while scrolled back
	CursorShape      CursorShape
	CursorSteady     bool // not blinking
	ScrollOffset     int  // 0 = bottom
	ScrollLen        int
}

// Key is a key press.
type Key struct {
	Code, ShiftedCode, BaseCode rune
	Mod                         int // same bits as ultraviolet KeyMod
	Text                        string
	IsRepeat                    bool
}

// MouseKind is the kind of a mouse event.
type MouseKind int

// Mouse event kinds.
const (
	MousePress MouseKind = iota
	MouseRelease
	MouseMotion
	MouseWheel
)

// Mouse is a mouse event, at a position in cells.
type Mouse struct {
	Kind      MouseKind
	Button    int // ultraviolet MouseButton
	X, Y, Mod int
}

// Status is what the program reports about itself. The zero value means that
// nothing is known.
type Status struct {
	State string // working, idle, done, blocked, error or empty
	Busy  bool   // something of the program is working or blocked
	Note  string // what a blocked program says it waits for; as it came, not cleaned
}

// Emulator is a terminal emulator. The caller serializes every method but Read,
// which runs in another goroutine and must not need the same lock: SendKey,
// Paste and the replies sent by Write block until someone reads them.
type Emulator interface {
	Write(p []byte) (int, error) // bytes coming from the CLI
	Read(p []byte) (int, error)  // bytes to send to the PTY: keys, paste, mouse, query replies
	SendKey(Key)
	Paste(text string)
	SendMouse(Mouse)
	Focus(bool)
	Resize(Size)
	SetColors(fg, bg color.Color)
	Scroll(delta int) // positive = older lines
	Frame() Frame
	Title() string // raw, not sanitised
	Status() Status
	WantsMouse() bool
	AltScreen() bool
	Close() error
}
