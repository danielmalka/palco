package ui

import (
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
		out = append(out, strings.TrimRight(unseen(text.String()), " "))
	}
	// No newline at the end: pasted in a shell, it would run the line.
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// minContrast is the least, as WCAG measures it, for text to be taken as seen:
// enough for the gray of a hint. The colors of the palette are nominal, so one
// drawn as the background may not be equal to it here.
const minContrast = 1.6

// unreadable reports that text of that style does not show: concealed, or too
// close to the color behind it. A color not set is the one of the outer
// terminal. With a hue of the palette only the same color is unreadable: each
// terminal draws its own, far from the nominal one, as the blue of a folder.
func (m *model) unreadable(st uv.Style) bool {
	if st.Attrs&uv.AttrConceal != 0 {
		return true
	}
	fg, ok := resolved(st.Fg, m.fg)
	bg, known := resolved(st.Bg, m.bg)
	if !ok || !known {
		return false
	}
	if hue(st.Fg) || hue(st.Bg) {
		r, g, b, _ := fg.RGBA()
		r2, g2, b2, _ := bg.RGBA()
		return r == r2 && g == g2 && b == b2
	}
	l, l2 := luminance(fg), luminance(bg)
	return (max(l, l2)+0.05)/(min(l, l2)+0.05) < minContrast
}

// hue reports one of the colored entries of the palette, 1 to 6 and 9 to 14.
func hue(c color.Color) bool {
	i := -1
	switch c := c.(type) {
	case ansi.BasicColor:
		i = int(c)
	case ansi.IndexedColor:
		i = int(c)
	}
	return i >= 1 && i <= 6 || i >= 9 && i <= 14
}

// resolved is c, or unset, a #rrggbb that may not be known.
func resolved(c color.Color, unset string) (color.Color, bool) {
	if c != nil {
		return c, true
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(unset, "#"), 16, 32)
	return rgb(uint32(v)), err == nil
}

func luminance(c color.Color) float64 {
	linear := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	r, g, b, _ := c.RGBA()
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// The tags of England, Scotland and Wales, each ended.
var flagTags = regexp.MustCompile("^\U000E0067\U000E0062" +
	"(?:\U000E0065\U000E006E\U000E0067|\U000E0073\U000E0063\U000E0074|\U000E0077\U000E006C\U000E0073)\U000E007F")

// unseen drops what a screen does not show and can carry text, by the criteria
// of protocol.Reveal; a blank of another kind becomes a space. Emoji stay.
func unseen(s string) string {
	// pictured reports a rune that an emoji selector or joiner may follow.
	pictured := func(r rune) bool { return r > 0x7f && unicode.In(r, unicode.So, unicode.Sk, unicode.Sm, unicode.Po) }
	var b strings.Builder
	var last rune // the one before, emoji selectors aside
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		next, size := utf8.DecodeRuneInString(s[i:])
		written, _ := utf8.DecodeLastRuneInString(b.String())
		switch {
		case r == 0x1f3f4:
			tags := flagTags.FindString(s[i:])
			b.WriteRune(r)
			b.WriteString(tags)
			i += len(tags)
		case r == 0x200d && pictured(last) && size > 0 && pictured(next) ||
			(r == 0xfe0f || r == 0xfe0e) && written != 0xfe0f && written != 0xfe0e && // one only
				(pictured(last) || next == 0x20e3):
			b.WriteRune(r)
			continue // last stays
		case r == 0x2800 || r != ' ' && unicode.Is(unicode.Zs, r):
			r = ' '
			b.WriteRune(r)
		case !unicode.IsGraphic(r) || unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			continue
		default:
			b.WriteRune(r)
		}
		last = r
	}
	return b.String()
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
