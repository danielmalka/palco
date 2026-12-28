package prova1

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The card says what the program reports, following the lines that the real
// CLIs wrote in the second proof, one for each Enter.
func TestStateFromTheSamples(t *testing.T) {
	const (
		none, idle, working = "? sem dado", "○ ocioso", "⠿ trabalhando"
		needs, done         = "! PRECISA DE VOCÊ", "✓ terminou"
	)
	for _, c := range []struct {
		program, sample, topic string
		want                   []string // after each line
	}{
		{"claude", "claude-osc7501.txt", "", []string{
			none, idle, working, needs,
			needs, needs, // a background task and its clear change nothing
			done, none,
		}},
		{"codex", "codex-osc.txt", "", []string{
			none, idle, working,
			working, needs, needs, needs, // the title and the two OSC 9
			needs, needs, // the folder trust record, on top of the root one
			done,
		}},
	} {
		t.Run(c.program, func(t *testing.T) {
			t.Parallel()
			p := newProof(t, "status", "cvt")
			sample, err := filepath.Abs(filepath.Join("../fakecli/testdata", c.sample))
			if err != nil {
				t.Fatal(err)
			}
			// The name of the program is what tells the CLIs apart.
			program := p.path(c.program)
			if err := os.Symlink(fakeBin, program); err != nil {
				t.Fatal(err)
			}
			log := p.path("input")
			w := p.run(120, 30, "--", program, "-replay", sample, "-log", log, "-done", p.path("ready"))
			p.until("the program", "Palco", exists(p.path("ready")))
			card := func() string { return ansi.Strip(strings.Join(column(w), "\n")) }
			w.expect("the card", func(grid) bool { return strings.Contains(card(), none) })
			lines, err := os.ReadFile(sample)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(slices.Collect(strings.Lines(string(lines)))); n != len(c.want) {
				t.Fatalf("%d lines, %d states", n, len(c.want))
			}
			for i, line := range slices.Collect(strings.Lines(string(lines))) {
				w.typed("\r")
				// A line that changes nothing is checked by the ones after it.
				p.until("Enter to arrive", "Palco", func() bool {
					data, _ := os.ReadFile(log)
					return strings.Count(string(data), "\r") > i
				})
				w.expect("line "+line, func(grid) bool {
					return strings.Contains(card(), c.want[i])
				})
			}
			// The query is answered byte for byte.
			if c.program == "claude" {
				data, _ := os.ReadFile(log)
				if !strings.Contains(string(data), "\x1b]7501;?\x1b\\") {
					t.Errorf("the program read %q", data)
				}
			}
		})
	}
}

// column is the sidebar, apart from the header of the session.
func column(w *window) []string {
	var lines []string
	for _, line := range w.frame().Lines {
		lines = append(lines, ansi.Truncate(line, left(w.cols)-1, ""))
	}
	return lines
}
