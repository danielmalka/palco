package ui

import (
	"fmt"
	"image/color"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// input is the terminal's input, telling when it can no longer be read.
type input struct {
	*os.File
	gone chan<- struct{}
}

func (i input) Read(p []byte) (int, error) {
	n, err := i.File.Read(p)
	if err != nil {
		select {
		case i.gone <- struct{}{}:
		default:
		}
	}
	return n, err
}

// Run shows the screen until it leaves, and returns what to tell the user after.
func Run(cfg Config) (farewell string, err error) {
	m := newModel(cfg)
	// The program chose its colors from the same environment as the screen, so
	// they pass through unchanged.
	gone := make(chan struct{}, 1)
	options := []tea.ProgramOption{tea.WithColorProfile(colorprofile.TrueColor)}
	// Otherwise Bubble Tea opens the terminal itself.
	if term.IsTerminal(os.Stdin.Fd()) {
		options = append(options, tea.WithInput(input{os.Stdin, gone}))
	}
	p := tea.NewProgram(m, options...)
	// Bubble Tea does not handle SIGHUP or SIGQUIT, which would kill the screen with
	// the terminal still in its modes, and goes on waiting when reading the terminal
	// ends without a signal.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-cfg.Hangup:
			p.Send(tea.QuitMsg{}) // unlike Quit, waits for Run to start
		case <-gone:
			p.Send(tea.QuitMsg{})
		case <-done:
		}
	}()
	_, err = p.Run()
	// No dialog outlives the window.
	m.stopPick()
	m.picks.Wait()
	if m.attached && m.open == nil {
		// Bubble Tea leaves the cursor style it set for a blinking block.
		_, _ = io.WriteString(os.Stdout, ansi.SetCursorStyle(0))
	}
	if m.err != nil {
		return "", m.err
	}
	return m.farewell, err
}

func (m *model) setColor(dst *string, c color.Color) {
	if c == nil {
		return
	}
	r, g, b, _ := c.RGBA()
	*dst = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
	if m.attached {
		m.show() // the answer came late
	}
	m.start()
}
