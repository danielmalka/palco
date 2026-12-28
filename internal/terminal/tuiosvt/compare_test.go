package tuiosvt

import (
	"reflect"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

type view struct {
	lines, top  []string
	offset, len int
	visible     bool
	cursor      [2]int
}

// shown writes history, scrolls back, applies the steps and describes the view.
func shown(newEmulator func(terminal.Size) terminal.Emulator, steps []string) view {
	e := newEmulator(terminal.Size{Cols: 20, Rows: 4})
	defer func() { _ = e.Close() }()
	go func() {
		buf := make([]byte, 256)
		for {
			if _, err := e.Read(buf); err != nil {
				return
			}
		}
	}()
	_, _ = e.Write([]byte("line 00" + numbered(1, 30)))
	e.Scroll(5)
	for _, s := range steps {
		_, _ = e.Write([]byte(s))
	}
	trimmed := func() []string {
		lines := e.Frame().Lines
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " ")
		}
		return lines
	}
	f := e.Frame()
	v := view{lines: trimmed(), offset: f.ScrollOffset, len: f.ScrollLen, visible: f.CursorVisible}
	if f.CursorVisible {
		v.cursor = [2]int{f.CursorX, f.CursorY}
	}
	// And what the history holds afterwards.
	e.Scroll(1000)
	v.top = trimmed()
	return v
}

// What may differ, as the libraries themselves differ.
const (
	// cvt saves the lines of ED 2 and of a delete at the top to the history,
	// tuios.dev/vt does not: the offset that holds the same view is not the same.
	history = 1 << iota
	// cvt homes the cursor on entering the alternate screen and restores it
	// on leaving 1047; tuios.dev/vt carries it across, as xterm does.
	altCursor
)

// Whatever changes the screen or the history with the view scrolled back must
// leave it as cvt does.
func TestScrolledViewMatchesCvt(t *testing.T) {
	type c struct {
		steps []string
		cvt   []string // nil: the same steps
		may   int
	}
	cases := map[string]c{
		"output":                   {steps: []string{numbered(30, 33)}},
		"DECSTR":                   {steps: []string{"\x1b[!p"}},
		"ED 0":                     {steps: []string{"\x1b[J"}},
		"ED 1":                     {steps: []string{"\x1b[1J"}},
		"ED 2":                     {steps: []string{"\x1b[2J"}, may: history},
		"ED 2 then output":         {steps: []string{"\x1b[2J\x1b[H", "new"}, may: history},
		"ED 3":                     {steps: []string{"\x1b[3J"}},
		"ED 3 then output":         {steps: []string{"\x1b[3J" + numbered(30, 40)}},
		"output then ED 3":         {steps: []string{numbered(30, 40) + "\x1b[3J"}},
		"clear":                    {steps: []string{"\x1b[H\x1b[2J\x1b[3J" + numbered(30, 45)}},
		"RIS":                      {steps: []string{"\x1bc"}},
		"RIS then output":          {steps: []string{"\x1bc" + numbered(30, 45)}},
		"region at the top":        {steps: []string{"\x1b[1;2r\x1b[2;1H\n\n\n"}},
		"region below the top":     {steps: []string{"\x1b[2;4r\x1b[4;1H\n\n\n"}},
		"region reset":             {steps: []string{"\x1b[r"}},
		"scroll up":                {steps: []string{"\x1b[3S"}},
		"scroll down":              {steps: []string{"\x1b[2T"}},
		"insert lines":             {steps: []string{"\x1b[H\x1b[2L"}},
		"delete lines":             {steps: []string{"\x1b[H\x1b[2M"}, may: history},
		"reverse index":            {steps: []string{"\x1b[H\x1bM"}},
		"DECALN":                   {steps: []string{"\x1b#8"}},
		"full history of one line": {steps: []string{strings.Repeat("\r\nx", terminal.ScrollbackLines) + "\x1b[3J\r\ny"}},
	}
	for _, mode := range []string{"47", "1047", "1049"} {
		steps := func(mode string) map[string][]string {
			on, off := "\x1b[?"+mode+"h", "\x1b[?"+mode+"l"
			return map[string][]string{
				"enter":               {on},
				"enter and leave":     {on, off},
				"output":              {on, "alt" + numbered(0, 9), off},
				"output in one write": {on + "alt" + off},
				"stay":                {on + "\x1b[2J\x1b[Halt"},
				"leave when not on":   {off},
			}
		}
		// cvt does not know ?47: it is compared as 1047, its successor.
		like := mode
		if mode == "47" {
			like = "1047"
		}
		for name, s := range steps(mode) {
			may := 0
			if name == "enter" || (name == "output in one write" && mode != "1049") {
				may = altCursor
			}
			cases[mode+" "+name] = c{steps: s, cvt: steps(like)[name], may: may}
		}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tc.cvt == nil {
				tc.cvt = tc.steps
			}
			want, got := shown(cvtterm.New, tc.cvt), shown(New, tc.steps)
			if tc.may&history != 0 {
				want.offset, want.len = got.offset, got.len
			}
			if tc.may&altCursor != 0 {
				want.cursor = got.cursor
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("\n got %+v\nwant %+v", got, want)
			}
		})
	}
}
