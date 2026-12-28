package terminal

import (
	"bytes"
	"strings"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
)

// What the output of a program may make Palco keep and send. Both adapters use
// it, as the libraries bound neither.
const (
	// maxLink is the longest address, or parameters, of a link in bytes: VTE's
	// limit for an address.
	maxLink = 2083
	// maxContent is the longest text of one cell, in bytes: room for any
	// composed emoji, and what tuios.dev/vt keeps.
	maxContent = 64
	// The ceilings of a rendered screen, in the bytes it takes in the JSON of
	// the protocol. A link is written again every time it restarts in a row:
	// past maxFrame the screen loses its links. Past maxStyled, short of the
	// protocol's message limit, its styles too.
	// shortcut: the emulators still keep every distinct link the output sends,
	// so their memory grows with it; bound it if real output gets there.
	maxFrame  = 2 << 20
	maxStyled = 7 << 20
	// styleCost and linkCost are at least what a style change and the
	// sequences around an address take in JSON.
	styleCost = 96
	linkCost  = 32
)

// LinkTooLong reports whether the data of an OSC 8, "8;params;address", holds
// a link too long to be kept.
func LinkTooLong(data []byte) bool {
	parts := bytes.SplitN(data, []byte{';'}, 3)
	return len(parts) == 3 && (len(parts[1]) > maxLink || len(parts[2]) > maxLink)
}

// Render returns the styled text of the lines, without C1 controls, which the
// outer terminal would obey, and with each cell's text cut to maxContent. A
// screen that would pass maxFrame loses its links, and one that would pass
// maxStyled its styles. Text that alone passes maxStyled keeps the first
// character of each cell. It may change the cells of lines.
func Render(lines []uv.Line) []string {
	var text, links, styles int
	for _, line := range lines {
		var last uv.Cell
		for x := range line {
			line[x].Content = cut(line[x].Content)
			c := line[x]
			if c.IsZero() {
				continue
			}
			text += jsonLen(c.Content)
			// Once past the ceiling there is no need to measure more.
			if c.Link != last.Link && links <= maxFrame {
				links += jsonLen(c.Link.URL) + jsonLen(c.Link.Params) + linkCost
			}
			if !c.Style.Equal(&last.Style) {
				styles += styleCost
			}
			last = c
		}
	}
	dropLinks, dropStyles := text+links+styles > maxFrame, text+styles > maxStyled
	// Last step: one character a cell fits the largest screen in a message.
	bare := text > maxStyled
	out := make([]string, len(lines))
	for y, line := range lines {
		for x := range line {
			if dropLinks {
				line[x].Link = uv.Link{}
			}
			if dropStyles {
				line[x].Style = uv.Style{}
			}
			if bare {
				_, n := utf8.DecodeRuneInString(line[x].Content)
				line[x].Content = line[x].Content[:n]
			}
		}
		out[y] = strings.Map(withoutC1, line.Render())
	}
	return out
}

// cut shortens s to maxContent bytes, between runes.
func cut(s string) string {
	if len(s) <= maxContent {
		return s
	}
	n := maxContent
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// jsonLen is the length of s inside a JSON string, HTML left unescaped.
func jsonLen(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r == '\n' || r == '\r' || r == '\t' || r == '\b' || r == '\f':
			n += 2
		case r < 0x20 || r == '\u2028' || r == '\u2029':
			n += 6
		default:
			n += utf8.RuneLen(r)
		}
	}
	return n
}

func withoutC1(r rune) rune {
	if r >= 0x80 && r <= 0x9f {
		return -1
	}
	return r
}
