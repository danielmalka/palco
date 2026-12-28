package tuiosvt

import (
	"testing"

	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

// Palco shows no images: neither adapter may promise, answer or draw them.
func TestAdaptersActAsTerminalsWithoutImages(t *testing.T) {
	adapters := map[string]struct {
		new func(terminal.Size) terminal.Emulator
		da1 string
	}{
		"cvt":     {cvtterm.New, "\x1b[?62;1;22;28c"},
		"tuiosvt": {New, "\x1b[?62;22c"},
	}
	cases := map[string]struct{ in, reply string }{
		"kitty query":         {"\x1b_Gi=1,a=q,s=1,v=1,f=24;AAAA\x1b\\", ""},
		"kitty upload":        {"\x1b_Gi=1,a=T,s=1,v=1,f=24;AAAA\x1b\\", ""},
		"kitty bad payload":   {"\x1b_Gi=1,a=T,f=24;!!!\x1b\\", ""},
		"kitty file":          {"\x1b_Gi=1,a=q,t=f;L2V0Yy9ob3N0bmFtZQ==\x1b\\", ""},
		"sixel":               {"\x1bPq#0;2;0;0;0#0~-~-~-~-~-~-~-~\x1b\\", ""},
		"sixel display mode":  {"\x1b[?80h\x1bPq#0~~~~\x1b\\\x1b[?80$p", "\x1b[?80;0$y"},
		"sixel registers":     {"\x1b[?1;1;0S", "\x1b[?1;3;0S"},
		"sixel geometry":      {"\x1b[?2;1;0S", "\x1b[?2;3;0S"},
		"status report":       {"\x1b[5n", "\x1b[0n"},
		"secondary":           {"\x1b[>c", "\x1b[>1;10;0c"},
		"sixel capability":    {"\x1bP+q53786c\x1b\\", "\x1bP0+r\x1b\\"}, // Sxl
		"primary, attributes": {"\x1b[c", ""},
	}
	for name, adapter := range adapters {
		for what, tc := range cases {
			t.Run(name+"/"+what, func(t *testing.T) {
				h := drained(t, adapter.new(terminal.Size{Cols: 10, Rows: 3}))
				reply := tc.reply
				if what == "primary, attributes" {
					reply = adapter.da1
				}
				// The mark comes right after the reply: nothing else was sent.
				h.write(tc.in + "\x1b[6n")
				h.expect(reply + "\x1b[1;1R")
				h.wantText(10, "", "", "")
			})
		}
	}
}

// drained is a harness over an emulator of either adapter.
func drained(t *testing.T, e terminal.Emulator) *harness {
	t.Helper()
	h := &harness{Emulator: e, t: t, out: make(chan byte, 4096)}
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := e.Read(buf)
			for _, b := range buf[:n] {
				h.out <- b
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = e.Close() })
	return h
}
