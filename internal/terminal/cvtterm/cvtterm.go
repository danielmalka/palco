// Package cvtterm implements terminal.Emulator on top of charm.land/cvt.
package cvtterm

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"

	"github.com/danielmalka/palco/internal/terminal"
)

var pasteCleaner = strings.NewReplacer("\x1b", "", "\u009b", "")

// maxText bounds the printed text remembered to rejoin a cluster split between
// two writes. A longer cluster stays split.
const maxText = 128

type emulator struct {
	vt    *cvt.Emulator
	title string
	modes map[ansi.Mode]bool // the modes the CLI has set

	// decoder follows the output like cvt's own parser, to know whether it ends
	// in printed text; text is the end of that text.
	decoder *ansi.Parser
	text    []byte

	// During synchronized output cvt.Emulator.CursorPosition is stale, and
	// cursor is the live one, unless an alternate screen switch lost it.
	lost    bool
	cursor  uv.Position
	partial []byte // an unfinished rune, not yet given to cvt

	status status
}

// New returns an emulator of the given size.
func New(size terminal.Size) terminal.Emulator {
	e := &emulator{vt: cvt.NewEmulator(size.Cols, size.Rows), modes: map[ansi.Mode]bool{}, decoder: ansi.NewParser()}
	e.vt.SetScrollbackSize(terminal.ScrollbackLines)
	withoutImages(e.vt)
	// Consumed here, an oversized link is never stored.
	e.vt.RegisterOscHandler(8, terminal.LinkTooLong)
	withoutUnknownModes(e.vt)
	e.status.watch(e.vt)
	reset := func() { e.text = e.text[:0] }
	e.decoder.SetHandler(ansi.Handler{
		Print: func(r rune) {
			e.text = utf8.AppendRune(e.text, r)
			e.text = e.text[max(len(e.text)-maxText, 0):]
		},
		Execute:   func(byte) { reset() },
		HandleCsi: func(ansi.Cmd, ansi.Params) { reset() },
		HandleEsc: func(ansi.Cmd) { reset() },
		HandleDcs: func(ansi.Cmd, ansi.Params, []byte) { reset() },
		HandleOsc: func(int, []byte) { reset() },
		HandleApc: func([]byte) { reset() },
		HandlePm:  func([]byte) { reset() },
		HandleSos: func([]byte) { reset() },
	})
	e.vt.SetCallbacks(cvt.Callbacks{
		Title:       func(title string) { e.title = title },
		EnableMode:  func(m ansi.Mode) { e.modes[m] = true },
		DisableMode: func(m ansi.Mode) { e.modes[m] = false },

		CursorPosition: func(_, p uv.Position) { e.cursor, e.lost = p, false },
		AltScreen:      func(bool) { e.lost = true },
	})
	return e
}

// withoutImages makes cvt act as a terminal that shows no images, which Palco
// is. Handlers registered later run first. Kitty graphics and sixel are consumed
// unanswered and nothing of them is kept: cvt only buffers a sixel while it
// arrives. The attributes and queries that promise images are answered without
// them.
func withoutImages(vt *cvt.Emulator) {
	reply := func(s string) { _, _ = io.WriteString(vt.InputPipe(), s) }
	vt.RegisterApcHandler(func(data []byte) bool { return len(data) > 0 && data[0] == 'G' })
	vt.RegisterDcsHandler(int(ansi.Command(0, 0, 'q')), func(ansi.Params, []byte) bool { return true })
	// DA1 as cvt's, without 4 (sixel).
	vt.RegisterCsiHandler('c', func(params ansi.Params) bool {
		if n, _, _ := params.Param(0, 0); n != 0 {
			return false
		}
		reply(ansi.PrimaryDeviceAttributes(62, 1, 22, 28))
		return true
	})
	// XTSMGRAPHICS: failure, for every item.
	vt.RegisterCsiHandler(int(ansi.Command('?', 0, 'S')), func(params ansi.Params) bool {
		item, _, _ := params.Param(0, 0)
		reply(fmt.Sprintf("\x1b[?%d;3;0S", item))
		return true
	})
	// DECRQM of ?80, sixel display mode: not recognized.
	vt.RegisterCsiHandler(int(ansi.Command('?', '$', 'p')), func(params ansi.Params) bool {
		if n, _, _ := params.Param(0, 0); n != 80 {
			return false
		}
		reply(ansi.ReportMode(ansi.DECMode(80), ansi.ModeNotRecognized))
		return true
	})
	// cvt answers DSR 5 with the private form, CSI ? 0 n.
	vt.RegisterCsiHandler('n', func(params ansi.Params) bool {
		if n, _, _ := params.Param(0, 0); n != 5 {
			return false
		}
		reply("\x1b[0n")
		return true
	})
}

// knownModes are the modes cvt v1.1.0 acts on or reports.
var knownModes = func() map[ansi.Mode]bool {
	known := map[ansi.Mode]bool{ansi.ModeInsertReplace: true, ansi.ModeLineFeedNewLine: true}
	for _, n := range []int{1, 6, 7, 9, 25, 66, 69, 80, 1000, 1001, 1002, 1003, 1004, 1006, 1007,
		1016, 1047, 1048, 1049, 1070, 2004, 2026, 2027, 2031, 2048} {
		known[ansi.DECMode(n)] = true
	}
	return known
}()

// withoutUnknownModes keeps cvt from storing every mode number the output sets
// or resets. It marks an unknown one as missing, which cvt then skips.
func withoutUnknownModes(vt *cvt.Emulator) {
	for _, private := range []byte{0, '?'} {
		for _, final := range []byte{'h', 'l'} {
			vt.RegisterCsiHandler(int(ansi.Command(private, 0, final)), func(params ansi.Params) bool {
				for i, p := range params {
					n := p.Param(-1)
					var mode ansi.Mode = ansi.ANSIMode(n)
					if private == '?' {
						mode = ansi.DECMode(n)
					}
					if !knownModes[mode] {
						params[i] = ansi.Param(parser.MissingParam)
					}
				}
				return false // cvt's own handler still runs
			})
		}
	}
}

// Write holds back only an unfinished rune, at most 3 bytes: nothing can be
// asked or shown with it, so no reply waits.
func (e *emulator) Write(p []byte) (int, error) {
	data := append(e.partial, p...)
	end := len(data) - unfinishedRune(data)
	data, e.partial = data[:end], slices.Clone(data[end:])
	if len(data) == 0 {
		return len(p), nil
	}
	if _, err := e.vt.Write(e.rejoin(data)); err != nil {
		return 0, err
	}
	for _, c := range data {
		e.decoder.Advance(c)
	}
	return len(p), nil
}

// unfinishedRune returns how many bytes at the end of p start a rune and do not
// complete it.
func unfinishedRune(p []byte) int {
	for n := 1; n < utf8.UTFMax && n <= len(p); n++ {
		if utf8.RuneStart(p[len(p)-n]) {
			if utf8.FullRune(p[len(p)-n:]) {
				return 0
			}
			return n
		}
	}
	return 0
}

// rejoin repairs a grapheme cluster split between two writes: cvt ends the
// cluster at the end of each one. If data extends the cluster just printed, it
// returns data preceded by what erases that cluster and prints it whole.
func (e *emulator) rejoin(data []byte) []byte {
	// In these modes, moving back to the cell and printing it again is not safe.
	if e.modes[ansi.ModeInsertReplace] || e.modes[ansi.ModeOrigin] || e.modes[ansi.ModeLeftRightMargin] {
		return data
	}
	if data[0] < utf8.RuneSelf || e.decoder.State() != parser.GroundState {
		return data
	}
	col, prev, width := e.lastCluster()
	if prev == "" {
		return data
	}
	cluster, _ := ansi.FirstGraphemeCluster(append([]byte(prev), data...), ansi.GraphemeWidth)
	if len(cluster) <= len(prev) {
		return data
	}
	// shortcut: a REP after the rejoined cluster repeats it, not cvt's last rune.
	return fmt.Appendf(nil, "\x1b[%dG\x1b[%dX%s%s", col+1, width, cluster, data[len(cluster)-len(prev):])
}

// lastCluster finds the cell holding the printed text: left of the cursor, or
// under it when the line is full and the wrap is pending. When both cells hold
// it, the wrap may or may not be pending, and neither is taken.
func (e *emulator) lastCluster() (col int, content string, width int) {
	p := e.vt.CursorPosition()
	if e.modes[ansi.ModeSynchronizedOutput] {
		if e.lost {
			return 0, "", 0
		}
		p = e.cursor
	}
	x, y := p.X, p.Y
	cell := func(x int) (string, int) {
		// Text reads the live screen, also during synchronized output.
		s := e.vt.Text(uv.Pos(x, y), uv.Pos(x, y))
		if s == "" || !bytes.HasSuffix(e.text, []byte(s)) {
			return "", 0
		}
		_, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
		return s, w
	}
	under, uw := cell(x)
	pending := under != "" && x+uw >= e.vt.Width()
	var left string
	var lw int
	if x > 0 {
		if s, w := cell(x - 1); x >= w {
			left, lw = s, w
		}
	}
	switch {
	case pending && left == "":
		return x, under, uw
	case !pending && left != "":
		return x - lw, left, lw
	}
	return 0, "", 0
}

func (e *emulator) Read(p []byte) (int, error) { return e.vt.Read(p) }

func (e *emulator) SendKey(k terminal.Key) {
	e.vt.SetScrollOffset(0)
	// cvt's legacy encoding sends nothing for a repeated key without text, such
	// as a held arrow.
	// shortcut: under the kitty protocol such a repeat is reported as a press;
	// forward IsRepeat once cvt encodes it in both modes.
	e.vt.SendKey(uv.KeyPressEvent{
		Code:        k.Code,
		ShiftedCode: k.ShiftedCode,
		BaseCode:    k.BaseCode,
		Mod:         uv.KeyMod(k.Mod),
		Text:        k.Text,
		IsRepeat:    k.IsRepeat && k.Text != "",
	})
}

func (e *emulator) Paste(text string) {
	e.vt.SetScrollOffset(0)
	// Without ESC and the 8-bit CSI, pasted text cannot end the bracketed paste.
	e.vt.Paste(pasteCleaner.Replace(strings.ToValidUTF8(text, "")))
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
}

func (e *emulator) Focus(focused bool) {
	if focused {
		e.vt.Focus()
	} else {
		e.vt.Blur()
	}
}

func (e *emulator) Resize(size terminal.Size) { e.vt.Resize(size.Cols, size.Rows) }

// SetColors sets the outer terminal's colors. They are the defaults, which
// answer color queries without being painted in the frame.
func (e *emulator) SetColors(fg, bg color.Color) {
	e.vt.SetDefaultForegroundColor(fg)
	e.vt.SetDefaultBackgroundColor(bg)
}

func (e *emulator) Scroll(delta int) { e.vt.SetScrollOffset(e.vt.ScrollOffset() + delta) }

// Frame draws the view: unlike Render, Draw honors the scroll offset.
func (e *emulator) Frame() terminal.Frame {
	cols, rows := e.vt.Width(), e.vt.Height()
	buf := uv.NewScreenBuffer(cols, rows)
	e.vt.Draw(buf, uv.Rect(0, 0, cols, rows))
	cursor, offset := e.vt.CursorPosition(), e.vt.ScrollOffset()
	style, blink := e.vt.CursorStyle()
	shape := terminal.CursorBlock
	switch style {
	case cvt.CursorUnderline:
		shape = terminal.CursorUnderline
	case cvt.CursorBar:
		shape = terminal.CursorBar
	}
	return terminal.Frame{
		Lines:         terminal.Render(buf.Lines),
		CursorX:       cursor.X,
		CursorY:       cursor.Y,
		CursorVisible: offset == 0 && !e.vt.CursorHidden(),
		CursorShape:   shape,
		CursorSteady:  !blink,
		ScrollOffset:  offset,
		ScrollLen:     e.vt.ScrollbackLen(),
	}
}

func (e *emulator) Title() string { return e.title }

func (e *emulator) WantsMouse() bool {
	return e.modes[ansi.ModeMouseX10] || e.modes[ansi.ModeMouseNormal] || e.modes[ansi.ModeMouseHighlight] ||
		e.modes[ansi.ModeMouseButtonEvent] || e.modes[ansi.ModeMouseAnyEvent]
}

func (e *emulator) AltScreen() bool { return e.vt.IsAltScreen() }

func (e *emulator) Close() error { return e.vt.Close() }
