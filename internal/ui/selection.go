package ui

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const msgCopied = "texto copiado"

// selection is the left button held on a pane. Dragged, it marks text to copy;
// released where it was pressed, it is a click.
type selection struct {
	id       string
	area     rect
	from, to cell // in the area
	dragged  bool
	click    bool       // the program gets the click: the pane already had the focus
	mod      tea.KeyMod // of the press
	needed   bool       // the session waited for the owner then
	until    time.Time  // clickUntil then: a later pause ends the selection
}

type cell struct{ x, y int }

func (a rect) clamp(x, y int) cell {
	return cell{max(0, min(x-a.x, a.w-1)), max(0, min(y-a.y, a.h-1))}
}

// mark starts a selection on the pane of v, which has the focus by now.
func (m *model) mark(v view, e tea.Mouse, click bool) {
	at := v.area.clamp(e.X, e.Y)
	m.marked = &selection{id: v.id, area: v.area, from: at, to: at, click: click, until: m.clickUntil,
		mod: e.Mod, needed: m.needsOwner(v.id)}
}

// marking follows the button of a selection, and reports whether the event was
// of it. Nothing reaches the program before the release tells a click from a
// drag.
func (m *model) marking(kind terminal.MouseKind, e tea.Mouse) (bool, tea.Cmd) {
	s := m.marked
	if s == nil || kind == terminal.MouseWheel {
		return false, nil
	}
	// A release without a button, as old terminals send, ends it too.
	ours := e.Button == tea.MouseLeft || kind == terminal.MouseRelease && e.Button == tea.MouseNone
	if kind == terminal.MousePress || !ours {
		// Pressed again, or moved with no button: the release was lost.
		if e.Button == tea.MouseLeft || kind == terminal.MouseMotion && e.Button == tea.MouseNone {
			m.marked = nil
		}
		return false, nil
	}
	// What was under the pointer is not there any more.
	if m.down || m.holding() || !m.clickUntil.Equal(s.until) || !m.onCLI() ||
		m.sel != s.id || m.views()[0].area != s.area {
		m.marked = nil
		return true, nil
	}
	s.to = s.area.clamp(e.X, e.Y)
	s.dragged = s.dragged || s.to != s.from
	if kind != terminal.MouseRelease {
		return true, nil
	}
	m.marked = nil
	// Other buttons held are released by the same event without a button.
	done := e.Button != tea.MouseNone || m.held == 0
	switch {
	case s.dragged:
		text := m.selected(s)
		if text == "" {
			return done, nil // the clipboard is left as it was
		}
		m.notice = msgCopied
		return done, tea.SetClipboard(text)
	// One that came to need the owner meanwhile may take it as an answer.
	case s.click && (s.needed || !m.needsOwner(s.id)):
		for _, k := range []terminal.MouseKind{terminal.MousePress, terminal.MouseRelease} {
			ev := terminal.Mouse{Kind: k, Button: int(tea.MouseLeft), X: s.from.x, Y: s.from.y, Mod: int(s.mod)}
			m.input(protocol.Msg{Type: protocol.TypeMouse, Mouse: &ev})
		}
	}
	return done, nil
}

// span is the columns of line y the selection has, from and up to, as text runs.
func (s *selection) span(y int) (from, to int, ok bool) {
	a, b := s.from, s.to
	if b.y < a.y || b.y == a.y && b.x < a.x {
		a, b = b, a
	}
	from, to = 0, s.area.w
	if y == a.y {
		from = a.x
	}
	if y == b.y {
		to = b.x + 1
	}
	return from, to, s.dragged && y >= a.y && y <= b.y
}

// cellsOf is a line of a frame as cells, w wide.
func cellsOf(line string, w int) uv.ScreenBuffer {
	buf := uv.NewScreenBuffer(w, 1)
	buf.Method = ansi.GraphemeWidth
	uv.NewStyledString(line).Draw(buf, uv.Rect(0, 0, w, 1))
	return buf
}

// selected is the text of s as on screen. A wide character half inside comes
// whole.
//
// shortcut: a line broken by the width comes out as two, as the frame does not
// tell it from two lines (cvt v1.1.0 keeps that to itself); join them when the
// emulator and the protocol say it.
func (m *model) selected(s *selection) string {
	c := m.card(s.id)
	if c == nil {
		return ""
	}
	var out []string
	for y, line := range c.frame.Lines[:min(len(c.frame.Lines), s.area.h)] {
		from, to, ok := s.span(y)
		if !ok {
			continue
		}
		var text strings.Builder
		buf := cellsOf(line, s.area.w)
		for x := 0; x < to; {
			at := buf.CellAt(x, 0)
			width := max(1, at.Width)
			if x+width > from {
				if m.unreadable(at.Style) {
					text.WriteString(strings.Repeat(" ", width))
				} else {
					text.WriteString(at.Content)
				}
			}
			x += width
		}
		out = append(out, strings.TrimRight(protocol.Clean(unseen(text.String())), " "))
	}
	// No newline at the end: pasted in a shell, it would run the line.
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// unreadable reports that text of that style does not show: concealed, or of the
// color behind it. A color not set is the one of the outer terminal.
func (m *model) unreadable(st uv.Style) bool {
	hex := func(c color.Color, unset string) string {
		if c == nil {
			return unset
		}
		r, g, b, _ := c.RGBA()
		return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
	}
	fg := hex(st.Fg, m.fg)
	return st.Attrs&uv.AttrConceal != 0 || fg != "" && fg == hex(st.Bg, m.bg)
}

// Characters that take no place on screen and can carry text: the variation
// selectors of the supplement and the tags. The tags stay in the flags of
// England, Scotland and Wales, the ones Unicode recommends.
var unseenRunes = regexp.MustCompile("\U0001F3F4\U000E0067\U000E0062" +
	"(?:\U000E0065\U000E006E\U000E0067|\U000E0073\U000E0063\U000E0074|\U000E0077\U000E006C\U000E0073)" +
	"\U000E007F|[\\x{E0000}-\\x{E007F}\\x{E0100}-\\x{E01EF}]")

func unseen(s string) string {
	return unseenRunes.ReplaceAllStringFunc(s, func(found string) string {
		if strings.HasPrefix(found, "\U0001F3F4") {
			return found
		}
		return ""
	})
}

// highlight is line y of the pane of id with what is selected in reverse.
func (m *model) highlight(id string, y int, line string) string {
	s := m.marked
	if s == nil || s.id != id {
		return line
	}
	from, to, ok := s.span(y)
	if !ok {
		return line
	}
	buf := cellsOf(line, s.area.w)
	for x := 0; x < to; {
		at := *buf.CellAt(x, 0)
		width := max(1, at.Width)
		if x+width > from {
			at.Style.Attrs ^= uv.AttrReverse
			buf.SetCell(x, 0, &at)
		}
		x += width
	}
	return buf.Line(0).Render()
}
