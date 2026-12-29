package ui

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/danielmalka/palco/internal/provider"
)

// The colors of the approved prototype, docs/prototipo/estilo.css. They paint
// what Palco draws only, never the program's area.
var (
	colBase   = rgb(0x16171d)
	colSide   = rgb(0x1e1f27)
	colSel    = rgb(0x2e3040)
	colText   = rgb(0xd5d7e0)
	colDim    = rgb(0x878ba0)
	colOrange = rgb(0xe8926a)
	colGreen  = rgb(0x6fce8a)
	colAmber  = rgb(0xe9c46a)
	colRed    = rgb(0xf07178)
	colBlue   = rgb(0x7aa2f7)
	colCyan   = rgb(0x5fd0c5)
	colPurple = rgb(0xbb9af7)
	colAlert  = rgb(0x3a2c17) // behind the card that needs the owner
	colFaded  = rgb(0x66522c) // amber at a quarter over it: the off half of a blink
	colAdd    = rgb(0x163824) // behind a line that comes, and one that goes
	colDel    = rgb(0x43202a)
	colDanger = rgb(0x4a1d24) // behind a command, dangerous or not
	colCode   = rgb(0x23252f)
)

func rgb(v uint32) color.Color {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

func fg(c color.Color) uv.Style { return uv.Style{Fg: c} }

func bold(c color.Color) uv.Style { return uv.Style{Fg: c, Attrs: uv.AttrBold} }

func providerColor(k provider.Kind) color.Color {
	switch k {
	case provider.Claude:
		return colOrange
	case provider.Codex:
		return colCyan
	case provider.OpenCode:
		return colPurple
	case provider.Pi:
		return colGreen
	case provider.Antigravity:
		return colBlue
	}
	return colDim
}
