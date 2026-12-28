package protocol

import (
	"errors"
	"image/color"
	"io"
	"net"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/terminal"
)

// No screen Render builds is refused for its size, whatever JSON has to escape
// in its links or its text.
func TestRenderedFrameAlwaysFits(t *testing.T) {
	for name, tc := range map[string]struct {
		cols, rows   int
		content, url string
		links        bool
	}{
		"html in links":     {100, 30, "x", strings.Repeat("&<>", 330), true},
		"quotes in links":   {100, 30, "x", strings.Repeat(`"\`, 1000), false},
		"controls in links": {100, 30, "x", strings.Repeat("\x01\u2028", 500), false},
		"all styled":        {500, 150, `"`, "", false},
		// Under the links' ceiling as raw bytes, over the message limit escaped.
		"escaped links": {100, 30, "x", strings.Repeat("\x01", 1000), false},
		// The text alone passes the message limit.
		"long text":  {512, 256, "ee" + strings.Repeat("\u0301", 31), "", false},
		"many links": {400, 200, "<", strings.Repeat("&", 2083), false},
	} {
		lines := make([]uv.Line, tc.rows)
		for y := range lines {
			for x := range tc.cols {
				// Every cell changes all its colors, and every other one has a link.
				v := uint8(100 + x%100)
				c := color.RGBA{R: v, G: v, B: v, A: 255}
				cell := uv.Cell{Content: tc.content, Width: 1, Style: uv.Style{Fg: c, Bg: c, UnderlineColor: c, Underline: uv.UnderlineCurly}}
				if x%2 == 0 {
					cell.Link.URL = tc.url
				}
				lines[y] = append(lines[y], cell)
			}
		}
		frame := terminal.Frame{Lines: terminal.Render(lines)}
		if links := strings.Contains(strings.Join(frame.Lines, ""), "\x1b]8;;"+tc.url+"\a"); tc.url != "" && links != tc.links {
			t.Errorf("%s: links = %v", name, links)
		}
		a, b := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, b) }()
		if err := NewConn(a).Send(Msg{Type: TypeExited, Frame: &frame}); errors.Is(err, ErrTooLarge) || err != nil {
			t.Errorf("%s: %v", name, err)
		}
		_, _ = a.Close(), b.Close()
	}
}
