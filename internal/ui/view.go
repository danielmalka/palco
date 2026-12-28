package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/terminal"
)

// barWidth is the columns of the bar; its last one stays blank.
const barWidth = 24

// Clean replaces what a terminal could obey or hide, such as control and
// direction characters, in text that did not come from the screen.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsGraphic(r) {
			return r
		}
		return '?'
	}, s)
}

// View draws the bar beside the frame. Until there is a session to show it
// leaves the terminal as it was, so that a failure to open changes nothing.
func (m *model) View() tea.View {
	var v tea.View
	if m.id == "" || !m.attached {
		return v
	}
	v.AltScreen, v.ReportFocus, v.MouseMode = true, true, tea.MouseModeCellMotion

	bar := m.bar()
	lines := make([]string, max(0, min(m.height, maxSide)))
	for y := range lines {
		var text, line string
		if y < len(bar) {
			text = bar[y]
		}
		if y < len(m.frame.Lines) {
			line = m.frame.Lines[y]
		}
		lines[y] = text + strings.Repeat(" ", max(0, barWidth-ansi.StringWidth(text))) + line
	}
	v.Content = strings.Join(lines, "\n")

	x, y := barWidth+m.frame.CursorX, m.frame.CursorY
	if m.frame.CursorVisible && !m.exited && !m.down && x < m.width && y < m.height {
		v.Cursor = tea.NewCursor(x, y)
		v.Cursor.Blink = !m.frame.CursorSteady
		switch m.frame.CursorShape {
		case terminal.CursorUnderline:
			v.Cursor.Shape = tea.CursorUnderline
		case terminal.CursorBar:
			v.Cursor.Shape = tea.CursorBar
		}
	}
	return v
}

// bar is the lines of the bar, the state first so that a short window shows it.
func (m *model) bar() []string {
	lines := []string{"palco"}
	add := func(s string) {
		lines = append(lines, strings.Split(ansi.Wrap(Clean(s), barWidth-1, ""), "\n")...)
	}
	switch {
	case m.farewell != "":
		add(m.farewell)
	case m.exited:
		add(fmt.Sprintf("terminou: código %d", m.code))
		add("q: sair")
	case m.down:
		add("sem conexão, tentando de novo")
		add("ctrl+] q: sair")
	case m.prefix:
		add("q: sair  x: encerrar")
	}
	if m.notice != "" {
		add(m.notice)
	}
	lines = append(lines, "")
	add(m.id)
	lines = append(lines, "")
	add(m.program)
	return lines
}
