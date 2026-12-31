package ui

import (
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

const locks = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// isPrefix reports that k is the prefix of the settings.
func (m *model) isPrefix(k tea.Key) bool {
	code, _ := config.PrefixKey(m.set.Prefix)
	return k.Code == code && k.Mod&^locks == tea.ModCtrl
}

// key drops what quiet.go asks for and acts on the rest.
func (m *model) key(k tea.Key) tea.Cmd {
	m.tellsRepeats = m.tellsRepeats || k.IsRepeat
	if done, cmd := m.again(k); done {
		return cmd
	}
	m.flush() // another key: the one held comes first
	// ctrl+c, the prefix and the key after it are asked for on purpose.
	if m.isPrefix(k) || m.prefix || k.Code == 'c' && k.Mod&^locks == tea.ModCtrl {
		m.keyUntil = time.Time{}
	} else if m.drop(k.Code) {
		return nil
	}
	m.closed, m.letter = false, false
	cmd := m.act(k)
	if m.closed {
		m.waitFor(k.Code)
		m.late.on = m.letter
	}
	return cmd
}

// act handles the prefix and sends the rest to the program.
func (m *model) act(k tea.Key) tea.Cmd {
	isPrefix := m.isPrefix(k)
	m.notice, m.warning = "", ""
	switch {
	case m.prefix:
		m.prefix = false
		if isPrefix && m.onCLI() {
			break // twice sends one
		}
		cmd := m.command(k)
		// Held, the key must not reach the program it left in front, where a
		// repeated "1" approves a command.
		if m.onCLI() {
			m.closed, m.letter = true, unicode.IsLetter(k.Code)
		}
		return cmd
	// The key being recorded may be the prefix.
	case m.screen == screenSettings && m.opts.recording != "" && m.confirm == nil && !m.help:
		m.record(k)
		return nil
	case isPrefix:
		m.prefix = true
		return nil
	case m.confirm != nil && m.confirm.again == nil && m.target() == nil:
		m.closeConfirm() // any key: it has nothing left to ask
		return nil
	case m.confirm != nil:
		m.confirmKey(k)
		return nil
	case m.splitting != nil:
		m.divideKey(k)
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
	case m.screen == screenApproval:
		m.approvalKey(k)
		return nil
	case m.screen == screenHistory:
		m.historyKey(k)
		return nil
	case m.screen == screenSettings:
		m.settingsKey(k)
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
// The left button is the exception: see selection.go.
func (m *model) mouse(kind terminal.MouseKind, e tea.Mouse) tea.Cmd {
	m.flush() // typed before
	if m.dragged(kind, e) {
		return nil
	}
	// Not done with others held: what follows releases them, and cmd still goes.
	done, cmd := m.marking(kind, e)
	if done {
		return cmd
	}
	focused := m.views()[0].area
	x, y := e.X-focused.x, e.Y-focused.y
	cols, rows := focused.w, focused.h
	inside := m.onCLI() && x >= 0 && x < cols && y >= 0 && y < rows && e.Y < m.height-1
	bit := uint16(1) << e.Button
	held := m.held&bit != 0
	switch kind {
	case terminal.MousePress:
		if !inside && m.paneClick(e) {
			return nil
		}
		if !inside && e.Button == tea.MouseLeft {
			m.press(e.X, e.Y)
		}
		if !inside || m.down || m.holding() || now().Before(m.clickUntil) {
			return nil
		}
		if e.Button == tea.MouseLeft {
			m.mark(m.views()[0], e, true)
			return nil
		}
		m.held |= bit
	case terminal.MouseMotion:
		if !held && (e.Button != tea.MouseNone || !inside) {
			return nil
		}
	case terminal.MouseRelease:
		// A release without a button, as old terminals send, ends them all.
		if e.Button == tea.MouseNone {
			held, bit = m.held != 0, m.held
		}
		if !held || m.down {
			return cmd // while down, resume releases it
		}
		m.held &^= bit
	case terminal.MouseWheel:
		if !inside {
			if e.X >= m.left() && m.confirm == nil && !m.help {
				switch e.Button {
				case tea.MouseWheelUp:
					m.wheel(-1)
				case tea.MouseWheelDown:
					m.wheel(1)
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
			return nil
		}
	}
	m.last = terminal.Mouse{Kind: kind, Button: int(e.Button), X: max(0, min(x, cols-1)), Y: max(0, min(y, rows-1)), Mod: int(e.Mod)}
	ev := m.last
	m.input(protocol.Msg{Type: protocol.TypeMouse, Mouse: &ev})
	return cmd
}

// wheel moves what the screen of Palco in front lists.
func (m *model) wheel(d int) {
	switch m.screen {
	case screenOverview:
		m.pickStep(d)
	case screenApproval:
		m.approvalScroll(d)
	case screenHistory:
		m.historyScroll(d)
	case screenSettings:
		m.settingsStep(d)
	}
}

// paneClick acts on a button pressed on the divider or on the pane out of focus,
// and reports whether it was there. Neither reaches a program.
func (m *model) paneClick(e tea.Mouse) bool {
	views := m.views()
	if !m.onCLI() || len(views) < 2 || e.Y >= m.height-1 {
		return false
	}
	first, second := views[0].area, views[1].area
	if second.x < first.x || second.y < first.y {
		first, second = second, first
	}
	divider := e.X == second.x-1 && e.Y >= 2
	if first.x == second.x {
		divider = e.X >= second.x && e.Y == second.y-1
	}
	if divider && e.Button == tea.MouseLeft {
		share := m.split.share
		m.drag = &share
		return true
	}
	other := views[1]
	if a := other.area; e.X < a.x || e.X >= a.x+a.w || e.Y < a.y || e.Y >= a.y+a.h {
		return false
	}
	if !m.holding() && !now().Before(m.clickUntil) {
		m.clicked(func() { m.visit(other.id) })
		// It may be dragged to copy; the click itself only moved the focus.
		if e.Button == tea.MouseLeft && m.sel == other.id {
			m.mark(m.views()[0], e, false)
		}
	}
	return true
}

// dragged follows the divider held, and reports whether the event was of it. The
// sizes are sent on release only, so that no program redraws at each column.
func (m *model) dragged(kind terminal.MouseKind, e tea.Mouse) bool {
	was := m.drag
	switch {
	case was == nil:
		return false
	case !m.split.on():
		m.drag = nil
		return false
	case kind == terminal.MouseMotion && e.Button != tea.MouseNone:
		m.dragTo(e.X, e.Y)
		return true
	case kind == terminal.MouseWheel:
		return true
	}
	// Released, or the release was lost.
	m.drag = nil
	if kind == terminal.MouseRelease {
		m.dragTo(e.X, e.Y)
	}
	if m.split.share != *was {
		m.redivided()
	}
	return kind != terminal.MousePress
}

// dragTo moves the divider to the cell at x, y.
func (m *model) dragTo(x, y int) {
	views := m.views()
	if len(views) < 2 {
		return
	}
	a, b := views[0].area, views[1].area
	cells := x - min(a.x, b.x)
	if a.y != b.y {
		cells = y - min(a.y, b.y)
	}
	usable, least := room(views)
	m.split.share = bounded((cells*100+usable-1)/usable, usable, least)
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

// gridSize is the window as Palco draws it.
func (m *model) gridSize() (w, h int) {
	return min(m.width, maxSide+m.left()), min(m.height, maxSide+areaTop+1)
}

// press acts on a click on what Palco draws.
func (m *model) press(x, y int) {
	if !m.attached || y >= m.height-1 {
		return
	}
	m.opts.recording = "" // any click ends it; a row then starts its own
	if do := m.chrome(m.gridSize()).hit(x, y); do != nil {
		do()
	}
}
