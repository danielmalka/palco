package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const locks = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// key handles the prefix, ctrl+], and sends the rest to the program.
func (m *model) key(k tea.Key) tea.Cmd {
	mod := k.Mod &^ locks
	isPrefix := k.Code == ']' && mod == tea.ModCtrl
	m.notice = ""
	switch {
	case m.prefix:
		m.prefix = false
		if isPrefix {
			break // twice sends one
		}
		if mod == 0 && k.Code == 'q' {
			return tea.Quit
		}
		if mod == 0 && k.Code == 'x' {
			m.input(protocol.Msg{Type: protocol.TypeClose})
		}
		return nil
	case isPrefix:
		m.prefix = true
		return nil
	case m.exited && mod == 0 && k.Code == 'q':
		return tea.Quit
	}
	m.input(protocol.Msg{Type: protocol.TypeKey, Key: &terminal.Key{
		Code: k.Code, ShiftedCode: k.ShiftedCode, BaseCode: k.BaseCode,
		Mod: int(k.Mod), Text: k.Text, IsRepeat: k.IsRepeat,
	}})
	return nil
}

// mouse sends an event over the program's area, in its coordinates. A button
// pressed there stays the program's until released: over the bar or beyond the
// area it is held at the edge. What starts on the bar never reaches the program.
func (m *model) mouse(kind terminal.MouseKind, e tea.Mouse) {
	x, y := e.X-barWidth, e.Y
	cols, rows := m.area()
	inside := x >= 0 && x < cols && y >= 0 && y < rows
	bit := uint16(1) << e.Button
	held := m.held&bit != 0
	switch kind {
	case terminal.MousePress:
		if !inside || m.down {
			return
		}
		m.held |= bit
	case terminal.MouseMotion:
		if !held && (e.Button != tea.MouseNone || !inside) {
			return
		}
	case terminal.MouseRelease:
		// A release without a button, as old terminals send, ends them all.
		if e.Button == tea.MouseNone {
			held, bit = m.held != 0, m.held
		}
		if !held || m.down {
			return // while down, resume releases it
		}
		m.held &^= bit
	case terminal.MouseWheel:
		if !inside {
			return
		}
	}
	m.last = terminal.Mouse{Kind: kind, Button: int(e.Button), X: max(0, min(x, cols-1)), Y: max(0, min(y, rows-1)), Mod: int(e.Mod)}
	ev := m.last
	m.input(protocol.Msg{Type: protocol.TypeMouse, Mouse: &ev})
}

// releaseHeld releases, where the mouse last was, the buttons whose release the
// program did not get while the connection was down.
func (m *model) releaseHeld() {
	for button := range 16 {
		if m.held&(1<<button) != 0 {
			ev := m.last
			ev.Kind, ev.Button, ev.Mod = terminal.MouseRelease, button, 0
			m.input(protocol.Msg{Type: protocol.TypeMouse, Mouse: &ev})
		}
	}
	m.held = 0
}
