package ui

import (
	"cmp"
	"context"
	"os"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
)

// PickFolder asks the owner for a folder with a dialog that starts at start. It
// returns when the dialog is answered or ctx ends.
type PickFolder func(ctx context.Context, start string) (string, error)

// pickState is the folder dialog of the new-session form.
type pickState struct {
	pickFolder PickFolder // nil where there is no dialog
	picking    *pick      // the dialog open
	pickCmd    tea.Cmd    // waits for it, handed over by Update
	picks      sync.WaitGroup
}

// pick is a dialog open and the folder choice of the form when it was asked: an
// answer for a form left or changed since is dropped.
type pick struct {
	stop context.CancelFunc
	dir  int
	path string
}

type picked struct {
	of  *pick
	dir string // empty when cancelled or failed
}

// browse opens the dialog, one at a time, on the folder of the form.
func (m *model) browse() {
	f := &m.form
	if m.pickFolder == nil || m.picking != nil || m.asked != nil {
		return
	}
	start := m.folder()
	if info, err := os.Stat(start); err != nil || !info.IsDir() {
		home, _ := os.UserHomeDir()
		start = cmp.Or(home, "/")
	}
	ctx, stop := context.WithCancel(context.Background())
	p := &pick{stop, f.dir, f.path}
	m.picking = p
	answer, ask := make(chan string, 1), m.pickFolder
	// Started here, so that leaving the window can wait for the dialog to die.
	m.picks.Go(func() {
		dir, err := ask(ctx, start)
		if err != nil {
			dir = ""
		}
		answer <- dir
	})
	m.pickCmd = func() tea.Msg { return picked{p, <-answer} }
}

// stopPick closes the dialog open, if any.
func (m *model) stopPick() {
	if m.picking != nil {
		m.picking.stop()
		m.picking = nil
	}
}

// followPick adds the wait for a dialog just opened to cmd. A form left takes
// its dialog with it.
func (m *model) followPick(cmd tea.Cmd) tea.Cmd {
	if m.pickCmd != nil {
		cmd, m.pickCmd = tea.Batch(cmd, m.pickCmd), nil
	}
	if m.screen != screenNew {
		m.stopPick()
	}
	return cmd
}

// takeFolder puts the answer of the dialog in the form that asked for it.
func (m *model) takeFolder(msg picked) {
	if msg.of != m.picking {
		return
	}
	m.stopPick()
	f := &m.form
	// What could not be typed or pasted does not come in by here either.
	if msg.dir == "" || protocol.Clean(msg.dir) != msg.dir || f.dir != msg.of.dir || f.path != msg.of.path {
		return
	}
	f.dir, f.path = len(f.dirs), msg.dir
	if f.field == fieldBrowse { // Enter now opens the session
		f.field = fieldDir
	}
}
