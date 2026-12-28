package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const locks = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// key drops what quiet.go asks for and acts on the rest.
func (m *model) key(k tea.Key) tea.Cmd {
	isPrefix := k.Code == ']' && k.Mod&^locks == tea.ModCtrl
	// ctrl+c, the prefix and the key after it are asked for on purpose.
	if isPrefix || m.prefix || k.Code == 'c' && k.Mod&^locks == tea.ModCtrl {
		m.keyUntil = time.Time{}
	} else if m.drop(k.Code) {
		return nil
	}
	m.closed = false
	cmd := m.act(k)
	if m.closed {
		m.waitFor(k.Code)
	}
	return cmd
}

// act handles the prefix, ctrl+], and sends the rest to the program.
func (m *model) act(k tea.Key) tea.Cmd {
	mod := k.Mod &^ locks
	isPrefix := k.Code == ']' && mod == tea.ModCtrl
	m.notice = ""
	switch {
	case m.prefix:
		m.prefix = false
		if isPrefix && m.onCLI() {
			break // twice sends one
		}
		return m.command(k)
	case isPrefix:
		m.prefix = true
		return nil
	case m.confirm != nil && m.target() == nil:
		m.closeConfirm() // any key: it has nothing left to ask
		return nil
	case m.confirm != nil:
		m.confirmKey(k)
		return nil
	case m.help:
		if k.Code == tea.KeyEscape {
			m.closeHelp()
		}
		return nil
	case m.awaiting():
		m.keep(k)
		return nil
	case m.screen == screenNew:
		m.formKey(k)
		return nil
	case m.screen == screenBack:
		m.backKey(k)
		return nil
	case m.screen == screenOverview:
		m.overviewKey(k)
		return nil
	case !m.onCLI():
		return nil
	}
	m.input(keyMsg(k))
	return nil
}

func keyMsg(k tea.Key) protocol.Msg {
	return protocol.Msg{Type: protocol.TypeKey, Key: &terminal.Key{
		Code: k.Code, ShiftedCode: k.ShiftedCode, BaseCode: k.BaseCode,
		Mod: int(k.Mod), Text: k.Text, IsRepeat: k.IsRepeat,
	}}
}

// mouse sends an event over the program's area, in its coordinates. A button
// pressed there stays the program's until released: beyond the area it is held
// at the edge. What starts outside never reaches the program: it is Palco's.
func (m *model) mouse(kind terminal.MouseKind, e tea.Mouse) {
	x, y := e.X-m.left(), e.Y-areaTop
	cols, rows := m.area()
	inside := m.onCLI() && x >= 0 && x < cols && y >= 0 && y < rows && e.Y < m.height-1
	bit := uint16(1) << e.Button
	held := m.held&bit != 0
	switch kind {
	case terminal.MousePress:
		if !inside && e.Button == tea.MouseLeft {
			m.press(e.X, e.Y)
		}
		if !inside || m.down || m.holding() || now().Before(m.clickUntil) {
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
			if m.screen == screenOverview && e.X >= m.left() && m.confirm == nil && !m.help {
				switch e.Button {
				case tea.MouseWheelUp:
					m.pickStep(-1)
				case tea.MouseWheelDown:
					m.pickStep(1)
				}
			}
			if e.X < m.side() && e.Y < m.height-1 && m.confirm == nil && !m.help {
				switch e.Button {
				case tea.MouseWheelUp:
					m.scroll(-1)
				case tea.MouseWheelDown:
					m.scroll(1)
				}
			}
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

// press acts on a click on what Palco draws.
func (m *model) press(x, y int) {
	if !m.attached || y >= m.height-1 {
		return
	}
	if do := m.chrome(min(m.width, maxSide+m.left()), min(m.height, maxSide+areaTop+1)).hit(x, y); do != nil {
		do()
	}
}
