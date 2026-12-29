package ui

// Below narrowBelow columns the sidebar is a rail of icons (A11).
const (
	narrowBelow = 112
	railWidth   = 6
	areaTop     = 4
)

// screen is what the right side shows.
type screen int

const (
	screenSession screen = iota // the program, or "no session"
	screenNew
	screenBack
	screenOverview
	screenHistory
	screenSettings
	screenApproval
)

func (m *model) narrow() bool { return m.narrowFor(m.split) }

func (m *model) side() int {
	if m.narrow() {
		return railWidth
	}
	return sideWidth
}

// left is the column where the right side starts, past the divider.
func (m *model) left() int { return m.side() + 1 }

// onCLI reports that the program's area is what is in front: only then do keys,
// pastes and the mouse reach the program.
func (m *model) onCLI() bool {
	return m.screen == screenSession && m.confirm == nil && !m.help && m.splitting == nil && m.current() != nil
}
