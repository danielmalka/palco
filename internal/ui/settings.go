package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/danielmalka/palco/internal/config"
)

// The settings, as docs/prototipo/app.js lays out "config".

// prefs is the settings screen. Its rows are the prefix, the actions, the two
// switches, the ways of being warned and the warning of the end.
type prefs struct {
	row       int
	recording string   // the action, or "prefixo", that takes the next key
	warnings  []string // of reading the file
	fail      string   // of the last change
}

// optionRows are the rows that change something; the notes that do not fit
// under them come after, to be scrolled to.
var optionRows = 1 + len(config.Actions) + 2 + len(config.Notices) + 1

const maxNotes = 4 // lines that stay in view under the rows

func (m *model) loadSettings() {
	m.set, m.opts.warnings = config.Load(m.settings)
}

func (m *model) openSettings() {
	m.releaseHeld()
	m.screen, m.want, m.opts = screenSettings, "", prefs{}
	m.loadSettings() // as the file is now
}

func (m *model) settingsStep(d int) {
	rows := optionRows
	if notes := m.noteLines(); len(notes) > maxNotes {
		rows += len(notes)
	}
	m.opts.row = (m.opts.row + d + rows) % rows
	m.opts.recording = ""
}

// chooseOption records the key of the row, or turns its switch.
func (m *model) chooseOption() {
	m.opts.fail, m.opts.recording = "", ""
	switch row := m.opts.row - 1 - len(config.Actions); {
	case row > 2+len(config.Notices): // a note
	case row == 2+len(config.Notices):
		m.change(func(c *config.Config) { c.NoticeDone = !c.NoticeDone })
	case row >= 2:
		m.change(func(c *config.Config) { c.Notice = config.Notices[row-2].ID })
	case row == 0:
		m.change(func(c *config.Config) { c.Extras = !c.Extras })
	case row == 1:
		m.change(func(c *config.Config) { c.Tasks = !c.Tasks })
	case m.opts.row == 0:
		m.opts.recording = "prefixo"
	default:
		m.opts.recording = config.Actions[m.opts.row-1].ID
	}
}

func (m *model) settingsKey(k tea.Key) {
	switch k.Code {
	case tea.KeyEscape:
		m.leave()
	case tea.KeyUp:
		m.settingsStep(-1)
	case tea.KeyDown:
		m.settingsStep(1)
	case tea.KeyEnter:
		m.closed = true // held, it must not be the key recorded
		m.chooseOption()
	}
}

// record takes k as the new key of what is being recorded.
func (m *model) record(k tea.Key) {
	id := m.opts.recording
	m.opts.recording, m.closed = "", true
	mod := k.Mod &^ locks
	switch {
	case k.Code == tea.KeyEscape:
	case id == "prefixo":
		name := string(k.Code)
		if k.Code == tea.KeySpace {
			name = "space"
		}
		prefix := "ctrl+" + name
		if _, ok := config.PrefixKey(prefix); !ok || mod != tea.ModCtrl {
			m.opts.fail = `o prefixo é ctrl + letra (menos h, i, j e m), espaço, \, ], ^ ou _`
			return
		}
		m.change(func(c *config.Config) { c.Prefix = prefix })
	case m.isPrefix(k):
		m.prefix = true // gives up recording
	default:
		key := k.Text
		// Unshifted, the key itself; with caps lock, what it types.
		if r, _ := utf8.DecodeRuneInString(key); mod == 0 && !unicode.IsUpper(r) {
			key = string(k.Code)
		}
		if !config.ValidKey(key) || mod&^tea.ModShift != 0 || k.Text == "" {
			m.opts.fail = "o atalho é uma tecla que escreve, fora de 1 a 9"
			return
		}
		m.change(func(c *config.Config) { c.Keys[id] = key })
	}
}

// change applies one change to the file as it is now, and takes what it then
// says.
func (m *model) change(apply func(*config.Config)) {
	c, _ := config.Load(m.settings)
	apply(&c)
	if c.Keys["sair"] == c.Keys["config"] {
		m.opts.fail = "sair e configurações não podem ter a mesma tecla"
		return
	}
	if err := config.Save(m.settings, c); err != nil {
		m.opts.fail = err.Error()
		return
	}
	m.loadSettings()
}

// optionLines are the rows with their headers, and where the chosen one is.
func (m *model) optionLines(g *grid, x, w int) (lines []line, at int) {
	blank := func() { lines = append(lines, line{}) }
	title := func(text string) {
		lines = append(lines, line{draw: func(y int) { g.text(x+1, y, text, bold(colCyan), w-1) }})
	}
	row := 0
	add := func(label, value string) {
		i, width := row, min(w-2, 62)
		row++
		on := i == m.opts.row
		if on {
			at = len(lines)
		}
		lines = append(lines, line{draw: func(y int) {
			st, shown, color := fg(colText), value, bold(colCyan)
			if on {
				g.fill(x+1, y, width, 1, colSel)
				g.text(x+2, y, "❯", bold(colBlue), 1)
				st = bold(colText)
				if m.opts.recording != "" {
					shown, color = "aperte a tecla…", bold(colAmber)
				}
			}
			g.text(x+4, y, label, st, min(34, w-22))
			g.text(x+min(40, w-18), y, shown, color, 17)
			g.click(x+1, y, w-2, 1, func() {
				m.opts.row = i
				m.chooseOption()
			})
		}})
	}
	title("Tecla de prefixo")
	add("antes de todo atalho do Palco", m.set.Prefix)
	blank()
	title("Atalhos (depois do prefixo)")
	for _, a := range config.Actions {
		label := a.Label
		if a.ID == "busca" {
			label += " (sem prefixo)"
		}
		add(label, m.set.Keys[a.ID])
	}
	blank()
	title("Sessões abertas daqui em diante")
	onOff := map[bool]string{true: "ligado", false: "desligado"}
	add("dados extras (modelo, contexto)", onOff[m.set.Extras])
	add("tarefas das CLIs", onOff[m.set.Tasks])
	blank()
	title("Quando uma sessão precisar de você")
	for _, n := range config.Notices {
		mark := "( ) "
		if m.set.Notice == n.ID {
			mark = "(•) "
		}
		add(mark+n.Label, "")
	}
	add("avisar também quando terminar", onOff[m.set.NoticeDone])
	return lines, at
}

// noteLines are the notes as wide as they are drawn: a long refusal takes more
// than one line.
func (m *model) noteLines() (lines []string) {
	for _, s := range m.notes() {
		lines = append(lines, twoLines(s, max(1, m.width-m.left()-3))...)
	}
	return lines
}

// notes are what to tell about the settings.
func (m *model) notes() (notes []string) {
	for _, s := range m.opts.warnings {
		notes = append(notes, "▲ "+s)
	}
	for _, s := range config.Conflicts(m.set) {
		notes = append(notes, "▲ conflito: "+s)
	}
	if m.opts.fail != "" {
		notes = append([]string{"✗ " + m.opts.fail}, notes...)
	}
	return notes
}

func (m *model) drawSettings(g *grid, x, w, h int) {
	g.text(x+1, 2, "CONFIGURAÇÕES", bold(colText), w-1)
	g.text(x+17, 2, "↑ ↓ escolhem · Enter altera · Esc volta", fg(colDim), w-18)

	notes := m.noteLines()
	var all []string
	if len(notes) > maxNotes {
		all = notes
		notes = append(slices.Clone(notes[:maxNotes-1]), fmt.Sprintf("▲ e mais %d, no fim da lista (↓)", len(notes)-maxNotes+1))
	}
	const top = 4
	lines, at := m.optionLines(g, x, w)
	for i, s := range all {
		if m.opts.row == optionRows+i {
			at = len(lines)
		}
		lines = append(lines, line{draw: func(y int) { g.text(x+2, y, s, fg(colAmber), w-3) }})
	}
	room := h - 2 - top - max(1, len(notes))
	if room < 1 {
		return
	}
	drawLines(g, lines, follow(at, at, len(lines), room), at, x, top, w, room)
	y := top + min(room, len(lines))
	if len(notes) == 0 {
		g.text(x+2, y, "✓ nenhum conflito conhecido", fg(colGreen), w-3)
	}
	for i, s := range notes {
		color := bold(colAmber)
		if strings.HasPrefix(s, "✗") {
			color = bold(colRed)
		}
		g.text(x+2, y+i, s, color, w-3)
	}
	y += max(1, len(notes)) + 1

	file := []string{`prefixo = "` + m.set.Prefix + `"`, `notificacao = "` + m.set.Notice + `"`,
		"avisar_ao_terminar = " + strconv.FormatBool(m.set.NoticeDone), "", "[atalhos]"}
	for _, a := range config.Actions {
		file = append(file, a.ID+` = "`+m.set.Keys[a.ID]+`"`)
	}
	height := min(len(file)+2, h-1-y)
	if height < 4 {
		g.text(x+1, h-2, "arquivo: ~/.palco/config.toml", fg(colDim), w-2)
		return
	}
	g.box(x+1, y, min(w-2, 62), height, fg(colDim))
	g.text(x+3, y, " ~/.palco/config.toml ", bold(colDim), w-6)
	for i, s := range file[:height-2] {
		g.text(x+3, y+1+i, s, fg(colDim), w-6)
	}
}
