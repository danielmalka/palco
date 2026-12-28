package tuiosvt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

var both = map[string]func(terminal.Size) terminal.Emulator{"cvt": cvtterm.New, "tuiosvt": New}

func eachAdapter(t *testing.T, cols, rows int, f func(t *testing.T, h *harness)) {
	for name, adapter := range both {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f(t, drained(t, adapter(terminal.Size{Cols: cols, Rows: rows})))
		})
	}
}

func frameText(h *harness) string { return strings.Join(h.Frame().Lines, "\n") }

func TestOversizedLinkIsDropped(t *testing.T) {
	long := "https://x.test/" + strings.Repeat("a", 2083-15)
	cases := map[string]struct {
		params, url string
		kept        bool
	}{
		"longest url":     {"", long, true},
		"url too long":    {"", long + "a", false},
		"100 KB url":      {"", "https://x.test/" + strings.Repeat("a", 100<<10), false},
		"params too long": {"id=" + strings.Repeat("p", 2083), "https://x.test/", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			eachAdapter(t, 20, 2, func(t *testing.T, h *harness) {
				seq := "\x1b]8;" + tc.params + ";" + tc.url + "\x07text\x1b]8;;\x07"
				h.write(seq[:len(seq)/2])
				h.write(seq[len(seq)/2:])
				h.wantText(20, "text", "")
				got := frameText(h)
				if kept := strings.Contains(got, "\x1b]8;"); kept != tc.kept || tc.kept && !strings.Contains(got, tc.url) {
					t.Errorf("link kept = %v, want %v (frame of %d bytes)", kept, tc.kept, len(got))
				}
			})
		})
	}
}

func TestFrameWithManyLinksIsBounded(t *testing.T) {
	eachAdapter(t, 100, 30, func(t *testing.T, h *harness) {
		h.write("\x1b]8;;https://x.test/" + strings.Repeat("a", 2000) + "\x07" + strings.Repeat(strings.Repeat("x\x1b[C", 50)+"\r\n", 29) + strings.Repeat("x\x1b[C", 50))
		got := frameText(h)
		t.Logf("frame of %d bytes", len(got))
		// 1500 cells apart, each opening the 2000 bytes again: 3 MB.
		if len(got) > 2<<20 || strings.Contains(got, "\x1b]8;") {
			t.Errorf("frame of %d bytes", len(got))
		}
		if n := strings.Count(ansi.Strip(got), "x"); n != 1500 {
			t.Errorf("%d characters shown, want 1500", n)
		}
	})
}

func TestNoC1ReachesTheFrame(t *testing.T) {
	const in = "é\u009b31m 日本\u009d8;;u\u009c 🚀\u0080\u009f|\r\n" +
		"\x1b]8;id=\u009dp\u009b;https://x.test/\u009c\u009bq\x07açaí\x1b]8;;\x07|"
	for name, adapter := range both {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			for cut := range len(in) {
				h := drained(t, adapter(terminal.Size{Cols: 40, Rows: 4}))
				h.write(in[:cut])
				h.write(in[cut:])
				got := frameText(h)
				if i := strings.IndexFunc(got, func(r rune) bool { return r >= 0x80 && r <= 0x9f }); i >= 0 {
					t.Fatalf("cut at %d: C1 in the frame: %q", cut, got)
				}
				for _, want := range []string{"é", "日本", "🚀", "açaí"} {
					if !strings.Contains(ansi.Strip(got), want) {
						t.Fatalf("cut at %d: %q lost: %q", cut, want, got)
					}
				}
			}
		})
	}
}

func TestUnknownModesAreNotKept(t *testing.T) {
	eachAdapter(t, 20, 2, func(t *testing.T, h *harness) {
		var flood strings.Builder
		for n := 3000; n < 8000; n++ {
			fmt.Fprintf(&flood, "\x1b[?%dh\x1b[%dh", n, n)
		}
		h.write(flood.String())
		h.write("\x1b[?5000$p")
		h.expect("\x1b[?5000;0$y")
		h.write("\x1b[5000$p")
		h.expect("\x1b[5000;0$y")
		// Known modes beside unknown ones still work, also the in-band resize,
		// which has no default.
		h.write("\x1b[?9999;2004;9998h\x1b[?2004$p")
		h.expect("\x1b[?2004;1$y")
		h.write("\x1b[?9999;2004l\x1b[?2004$p")
		h.expect("\x1b[?2004;2$y")
		h.write("\x1b[?2048h")
		h.expect("\x1b[48;2;20;40;200t")
	})
}
