// Package tuiosvt implements terminal.Emulator on top of tuios.dev/vt.
package tuiosvt

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"io"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"tuios.dev/vt"

	"github.com/danielmalka/palco/internal/terminal"
)

type emulator struct {
	vt    *vt.Emulator
	title string

	in *input // what Read serves

	// keys encodes the keys tuios.dev/vt leaves to its host: the library only
	// encodes the kitty and modifyOtherKeys protocols. It prints nothing and
	// what it sends is collected in encoded.
	keys    *cvt.Emulator
	encoded sink

	// The library has no view offset. trimmed counts the lines a full history
	// dropped during a Write, so that the view stays on the same text.
	offset, trimmed int

	// held is the screen as the last synchronized update opened. The library
	// only says that an update is open; holding the frame is the host's job.
	held terminal.Frame
	// closing is set while writing what precedes the end of an update, where
	// no update can outlive the Write and no screen needs to be held.
	closing bool
}

// New returns an emulator of the given size.
func New(size terminal.Size) terminal.Emulator {
	e := &emulator{vt: vt.NewEmulator(size.Cols, size.Rows), in: newInput(), keys: cvt.NewEmulator(1, 1)}
	e.vt.SetScrollbackMaxLines(terminal.ScrollbackLines)
	// Replaces the library's hook for OSC 133 marks, which Palco does not read.
	e.vt.Scrollback().SetOnTrim(func(n int) { e.trimmed += n })
	// The library starts with a steady cursor and a full reset (RIS) keeps the
	// shape: a terminal starts, and resets to, a blinking block.
	resetCursor := func() { e.vt.RestoreCursorStyle(vt.CursorBlock, false) }
	resetCursor()
	e.vt.RegisterEscHandler('c', func() bool {
		resetCursor()
		e.offset = 0 // a reset returns to the bottom
		return false // the library's own reset still runs
	})
	// Palco shows no images. Consuming kitty graphics and sixel before the
	// library sees them keeps it from answering that an upload worked, from
	// opening a file the output names and from placing image cells.
	e.vt.RegisterApcHandler(func(data []byte) bool { return len(data) > 0 && data[0] == 'G' })
	e.vt.RegisterDcsHandler('q', func(ansi.Params, []byte) bool { return true })
	// Consumed here, an oversized link is never stored.
	e.vt.RegisterOscHandler(8, terminal.LinkTooLong)
	// Clearing the history (ED 3) returns to the bottom, as in cvt. A full
	// history that only drops its oldest line does not.
	e.vt.RegisterCsiHandler('J', func(params ansi.Params) bool {
		if n, _, _ := params.Param(0, 0); n == 3 {
			e.offset = 0
		}
		return false // the library's own erase still runs
	})
	e.vt.SetCallbacks(vt.Callbacks{
		Title: func(title string) { e.title = title },
		// As in cvt, switching screens returns to the bottom.
		AltScreen: func(bool) { e.offset = 0 },
		// Called before the library marks the update as open, so only the
		// first 2026h of one takes the screen.
		EnableMode: func(m ansi.Mode) {
			// shortcut: a Write that leaves an update open costs one screen
			// drawn, about 0.3 ms at 100x30.
			if m == ansi.ModeSynchronizedOutput && !e.closing && !e.vt.IsSyncActive() {
				e.held = e.draw(0)
			}
		},
	})
	go func() { _, _ = io.Copy(&e.encoded, e.keys) }()
	return e
}

func (e *emulator) Write(p []byte) (int, error) {
	before := e.vt.ScrollbackLen()
	e.trimmed = 0
	cut := max(bytes.LastIndex(p, []byte("\x1b[?2026l")), 0)
	e.closing = true
	_, err := e.vt.Write(p[:cut])
	e.closing = false
	if err != nil {
		return 0, err
	}
	n, err := e.vt.Write(p[cut:])
	e.in.reply(e.vt.TakeResponses())
	if e.offset > 0 {
		e.setOffset(e.offset + e.vt.ScrollbackLen() - before + e.trimmed)
	}
	return cut + n, err
}

// Status knows nothing: only the adapter Palco runs reads reports.
func (e *emulator) Status() terminal.Status { return terminal.Status{} }

func (e *emulator) Read(p []byte) (int, error) { return e.in.Read(p) }

func (e *emulator) SendKey(k terminal.Key) {
	e.offset = 0
	ev := uv.KeyPressEvent{
		Code:        k.Code,
		ShiftedCode: k.ShiftedCode,
		BaseCode:    k.BaseCode,
		Mod:         uv.KeyMod(k.Mod),
		Text:        k.Text,
		IsRepeat:    k.IsRepeat,
	}
	if seq := vt.EncodePaneKey(ev, e.vt.KittyKeyboardFlags(), e.vt.ModifyOtherKeys()); seq != "" {
		e.in.send([]byte(seq))
		return
	}

	// The modes that change cvt's legacy encoding.
	dec, std := e.vt.GetModes(), e.vt.ANSIModes()
	e.setKeyMode("?", ansi.ModeCursorKeys.Mode(), dec[ansi.ModeCursorKeys.Mode()])
	e.setKeyMode("?", ansi.ModeNumericKeypad.Mode(), dec[ansi.ModeNumericKeypad.Mode()])
	e.setKeyMode("", ansi.ModeLineFeedNewLine.Mode(), std[ansi.ModeLineFeedNewLine.Mode()])
	// cvt sends nothing for a repeated key without text.
	ev.IsRepeat = false
	e.encoded.take()
	e.keys.SendKey(ev)
	// An empty write returns once the collector is reading again, that is,
	// after the whole key is in encoded.
	// It fails after Close, when there is nothing left to send.
	if _, err := e.keys.InputPipe().Write(nil); err == nil {
		e.in.send(e.encoded.take())
	}
}

func (e *emulator) setKeyMode(private string, mode int, set bool) {
	action := 'l'
	if set {
		action = 'h'
	}
	_, _ = fmt.Fprintf(e.keys, "\x1b[%s%d%c", private, mode, action)
}

func (e *emulator) Paste(text string) {
	e.offset = 0
	text = vt.SanitizePaste(text)
	if e.vt.BracketedPasteEnabled() {
		text = ansi.BracketedPasteStart + text + ansi.BracketedPasteEnd
	}
	e.in.send([]byte(text))
}

func (e *emulator) SendMouse(m terminal.Mouse) {
	mouse := uv.Mouse{X: m.X, Y: m.Y, Button: uv.MouseButton(m.Button), Mod: uv.KeyMod(m.Mod)}
	switch m.Kind {
	case terminal.MousePress:
		e.vt.SendMouse(uv.MouseClickEvent(mouse))
	case terminal.MouseRelease:
		e.vt.SendMouse(uv.MouseReleaseEvent(mouse))
	case terminal.MouseMotion:
		e.vt.SendMouse(uv.MouseMotionEvent(mouse))
	case terminal.MouseWheel:
		e.vt.SendMouse(uv.MouseWheelEvent(mouse))
	}
	e.in.send(e.vt.TakeResponses())
}

func (e *emulator) Focus(focused bool) {
	if focused {
		e.vt.Focus()
	} else {
		e.vt.Blur()
	}
	e.in.send(e.vt.TakeResponses())
}

func (e *emulator) Resize(size terminal.Size) {
	e.vt.Resize(size.Cols, size.Rows)
	e.in.reply(e.vt.TakeResponses()) // the in-band size report
	// As with cvt, a resize returns to the bottom and ends the held frame.
	e.offset, e.held = 0, terminal.Frame{}
}

// SetColors sets the outer terminal's colors. They are the defaults, which
// answer color queries without being painted in the frame.
func (e *emulator) SetColors(fg, bg color.Color) {
	e.vt.SetDefaultForegroundColor(fg)
	e.vt.SetDefaultBackgroundColor(bg)
}

// Scroll does nothing on the alternate screen, which has no history.
func (e *emulator) Scroll(delta int) {
	if !e.vt.IsAltScreen() {
		e.setOffset(e.offset + delta)
	}
}

func (e *emulator) setOffset(n int) { e.offset = max(min(n, e.vt.ScrollbackLen()), 0) }

func (e *emulator) Frame() terminal.Frame {
	offset := e.offset
	if e.vt.IsAltScreen() {
		offset = 0
	}
	// held has no lines after a resize.
	if offset == 0 && e.vt.IsSyncActive() && len(e.held.Lines) > 0 {
		return e.held
	}
	return e.draw(offset)
}

// draw renders the view offset lines back.
func (e *emulator) draw(offset int) terminal.Frame {
	cols, rows := e.vt.Width(), e.vt.Height()
	history := e.vt.ScrollbackLen()
	// The colors the CLI set with OSC 10 and 11 are painted by the host.
	guest := e.vt.GuestColors()
	buf := uv.NewScreenBuffer(cols, rows)
	for y := range rows {
		var line uv.Line // a line of the history, nil on the live screen
		if y < offset {
			line = vt.ClipHistoryRow(e.vt.ScrollbackLine(history-offset+y), cols)
		}
		for x := range cols {
			var src *uv.Cell
			switch {
			case y >= offset:
				src = e.vt.CellAt(x, y-offset)
			case x < len(line):
				src = &line[x]
			}
			cell := uv.EmptyCell
			if src != nil {
				cell = *src
			}
			// A zero cell continues the wide cell before it.
			if cell.IsZero() {
				continue
			}
			if cell.Style.Fg == nil {
				cell.Style.Fg = guest.Fg
			}
			if cell.Style.Bg == nil {
				cell.Style.Bg = guest.Bg
			}
			buf.SetCell(x, y, &cell)
		}
	}
	cursor := e.vt.CursorPosition()
	style, steady := e.vt.CursorStyle()
	shape := terminal.CursorBlock
	switch style {
	case vt.CursorUnderline:
		shape = terminal.CursorUnderline
	case vt.CursorBar:
		shape = terminal.CursorBar
	}
	return terminal.Frame{
		Lines:         terminal.Render(buf.Lines),
		CursorX:       cursor.X,
		CursorY:       cursor.Y,
		CursorVisible: offset == 0 && !e.vt.IsCursorHidden(),
		CursorShape:   shape,
		CursorSteady:  steady,
		ScrollOffset:  offset,
		ScrollLen:     history,
	}
}

func (e *emulator) Title() string { return e.title }

func (e *emulator) WantsMouse() bool { return e.vt.HasMouseMode() }

func (e *emulator) AltScreen() bool { return e.vt.IsAltScreen() }

// Close releases a parked Read and any input waiting for one. It may run beside
// such a call.
func (e *emulator) Close() error {
	e.in.close()
	return errors.Join(e.keys.Close(), e.vt.Close())
}
