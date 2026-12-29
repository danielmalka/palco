package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

var kinds = []provider.Kind{provider.Claude, provider.Codex, provider.OpenCode, provider.Pi, provider.Antigravity,
	provider.Shell, provider.Other}

// The fields of the new-session form.
const (
	fieldCLI = iota
	fieldCommand
	fieldDir
	fieldModel
	fieldBrowse // the folder icon, where there is a dialog
)

const (
	maxField    = 4096 // bytes of a typed field
	liveFolders = 3    // folders of live sessions offered
)

// form is the new-session screen.
type form struct {
	field, kind, dir     int
	command, path, model string
	dirs                 []string // offered; the choice after the last is the typed one
	fail                 string
	split                *dividing // the session asked for goes in a new pane
	browse               bool      // there is a folder dialog
}

func (m *model) openNew() {
	m.releaseHeld()
	dirs := []string{}
	if m.dir != "" {
		dirs = append(dirs, m.dir)
	}
	offered := len(dirs) + liveFolders
	for _, c := range slices.Concat(m.cards, m.hidden) {
		dir := c.folder()
		if !c.exited && dir != "" && !slices.Contains(dirs, dir) && len(dirs) < offered {
			dirs = append(dirs, dir)
		}
	}
	m.stopPick()
	m.screen, m.form = screenNew, form{dirs: dirs, browse: m.pickFolder != nil}
}

// fields are those the chosen kind has, in order.
func (f *form) fields() []int {
	fields := []int{fieldCLI, fieldDir}
	if kinds[f.kind] == provider.Other {
		fields = []int{fieldCLI, fieldCommand, fieldDir}
	}
	if f.browse {
		fields = append(fields, fieldBrowse)
	}
	if kinds[f.kind] != provider.Other && kinds[f.kind] != provider.Shell {
		fields = append(fields, fieldModel)
	}
	return fields
}

// text is the typed value of the field in focus; typing on the folders goes to
// the typed one.
func (f *form) text() *string {
	switch f.field {
	case fieldCommand:
		return &f.command
	case fieldDir:
		return &f.path
	case fieldModel:
		return &f.model
	}
	return nil
}

// add appends what was typed or pasted, without controls.
func (f *form) add(s string) {
	v := f.text()
	s = protocol.Clean(strings.TrimRight(s, "\r\n"))
	if v == nil || s == "" || len(*v)+len(s) > maxField {
		return
	}
	if f.field == fieldDir {
		f.dir = len(f.dirs)
	}
	*v += s
}

func (m *model) formKey(k tea.Key) {
	f := &m.form
	fields := f.fields()
	at := slices.Index(fields, f.field)
	step := func(d int) {
		switch f.field {
		case fieldCLI:
			f.kind = (f.kind + d + len(kinds)) % len(kinds)
		case fieldDir:
			f.dir = (f.dir + d + len(f.dirs) + 1) % (len(f.dirs) + 1)
		}
	}
	switch k.Code {
	case tea.KeyEscape:
		m.cancelOpen()
	case tea.KeyUp:
		f.field = fields[(at+len(fields)-1)%len(fields)]
	case tea.KeyDown, tea.KeyTab:
		f.field = fields[(at+1)%len(fields)]
	case tea.KeyLeft:
		step(-1)
	case tea.KeyRight:
		step(1)
	case tea.KeyEnter:
		if f.field == fieldBrowse {
			m.browse()
		} else {
			m.create()
		}
	case tea.KeyBackspace:
		if v := f.text(); v != nil && *v != "" && (f.field != fieldDir || f.dir == len(f.dirs)) {
			_, n := utf8.DecodeLastRuneInString(*v)
			*v = (*v)[:len(*v)-n]
		}
	default:
		switch {
		case k.Mod&^(locks|tea.ModShift) != 0:
		case f.field == fieldBrowse && k.Code == tea.KeySpace:
			m.browse()
		default:
			f.add(k.Text)
		}
	}
}

// folder is the chosen one, as an absolute path.
func (m *model) folder() string {
	f := &m.form
	if f.dir < len(f.dirs) {
		return f.dirs[f.dir]
	}
	path := f.path
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/') {
		if home, err := os.UserHomeDir(); err == nil {
			path = home + rest
		}
	}
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.Join(m.dir, path)
	}
	return path
}

// create asks for the session of the form. What stops it is said there.
func (m *model) create() {
	f := &m.form
	if m.asked != nil {
		return
	}
	dir := m.folder()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		f.fail = "a pasta não existe: " + cmp.Or(dir, "(vazia)")
		return
	}
	shell := "/bin/sh"
	for _, v := range m.env {
		if s, ok := strings.CutPrefix(v, "SHELL="); ok && s != "" {
			shell = s
		}
	}
	home, _ := os.UserHomeDir()
	argv, err := provider.Argv(kinds[f.kind], strings.TrimSpace(f.model), f.command, shell, home)
	switch {
	case err != nil:
		f.fail = err.Error()
	case len(argv) == 0 || argv[0] == "":
		f.fail = "digite o comando"
	case m.down:
		f.fail = "sem conexão"
	default:
		f.fail = ""
		cols, rows := m.area()
		if f.split != nil { // the size of the pane it will have
			a := m.viewsOf(f.split.with("new"), "new")[0].area
			cols, rows = a.w, a.h
		}
		m.asked = &protocol.Msg{Type: protocol.TypeOpen, Argv: argv, Dir: dir, Env: m.env, Cols: cols, Rows: rows, Fg: m.fg, Bg: m.bg}
		m.send(*m.asked)
	}
}

// cancelOpen leaves the form and drops what it asked for. The process answers:
// with the session, if it is already there, or that it was cancelled.
func (m *model) cancelOpen() {
	if m.asked != nil {
		m.send(protocol.Msg{Type: protocol.TypeCancel})
	}
	m.leave()
}

// short writes the home folder as ~.
func short(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "/" {
		if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || rest[0] == '/') {
			return "~" + rest
		}
	}
	return path
}

// folderLabel is how a folder is offered: what would not be seen in its name is
// marked, and a long path loses its start, so that two are not taken for one.
func folderLabel(dir string, width int) string {
	s := strings.Map(func(r rune) rune {
		unseen := !unicode.IsGraphic(r) || r != ' ' && unicode.IsSpace(r) ||
			unicode.In(r, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
		if unseen {
			return '\uFFFD'
		}
		return r
	}, short(dir))
	if cut := ansi.StringWidth(s) - width; cut > 0 {
		s = ansi.TruncateLeft(s, cut+2, "…") // a wide character may stay whole
	}
	return s
}

func (m *model) drawNew(g *grid, x, w, h int) {
	f := &m.form
	width := min(46, w-2)
	heading := "NOVA SESSÃO"
	if f.split != nil {
		heading += " no painel novo · ou clique numa aberta"
	}
	g.text(x+1, 2, heading, bold(colText), w-1)
	y := 4
	title := func(text string) {
		g.text(x+1, y, text, bold(colCyan), w-1)
		y++
	}
	mark := func(field int) {
		if f.field == field {
			g.text(x+1, y, "❯", bold(colBlue), 1)
		}
	}
	option := func(field int, on bool, text string, choose func()) {
		st := fg(colText)
		radio := "( ) "
		if on {
			g.fill(x+2, y, width, 1, colSel)
			st, radio = bold(colText), "(•) "
			mark(field)
		}
		g.text(x+3, y, radio+text, st, width-2)
		g.click(x+2, y, width, 1, func() { f.field = field; choose() })
		y++
	}
	// input is a field of free text; its end stays in view.
	input := func(field, at int, value, empty string) {
		st := fg(colText)
		g.fill(at, y, x+2+width-at, 1, colSel)
		room := x + 2 + width - at - 2
		if cut := ansi.StringWidth(value) - room; cut > 0 {
			value = ansi.TruncateLeft(value, cut+2, "…") // a wide character may stay whole
		}
		if f.field == field {
			value += "▏"
		} else if value == "" {
			value, st = empty, fg(colDim)
		}
		g.text(at+1, y, value, st, room+1)
		if field >= 0 { // else the option under it takes the click
			g.click(x+2, y, width, 1, func() { f.field = field })
		}
		y++
	}

	title("CLI")
	// In a window too low for one CLI per line they share the lines.
	wrap := h < len(kinds)+len(f.dirs)+17
	for i, at := 0, x+2; i < len(kinds); i++ {
		name := provider.Name(kinds[i])
		if kinds[i] == provider.Other {
			name = "outro comando"
		}
		text := provider.Symbol(kinds[i]) + " " + name
		if !wrap {
			option(fieldCLI, i == f.kind, text, func() { f.kind = i })
			continue
		}
		st, radio := fg(colText), "( ) "
		if i == f.kind {
			st, radio = bold(colText), "(•) "
		}
		n := ansi.StringWidth(radio + text)
		if at > x+2 && at+n+2 > x+w {
			at, y = x+2, y+1
		}
		if i == f.kind {
			g.fill(at, y, n+2, 1, colSel)
			mark(fieldCLI)
		}
		g.text(at+1, y, radio+text, st, x+w-at-1)
		g.click(at, y, n+2, 1, func() { f.field, f.kind = fieldCLI, i })
		at += n + 3
		if i == len(kinds)-1 {
			y++
		}
	}
	if kinds[f.kind] == provider.Other {
		mark(fieldCommand)
		g.text(x+3, y, "comando:", fg(colDim), width)
		input(fieldCommand, x+12, f.command, "programa e argumentos")
	}
	y++
	title("Pasta")
	for i, dir := range f.dirs {
		option(fieldDir, i == f.dir, folderLabel(dir, width-6), func() { f.dir = i })
	}
	typed := f.dir == len(f.dirs)
	option(fieldDir, typed, "outra:", func() { f.dir = len(f.dirs) })
	y--
	field := -1
	if typed {
		field = fieldDir
	}
	if f.browse {
		// The icon takes the end of the line of the typed path.
		row, full := y, width
		width -= 5
		input(field, x+13, f.path, "digite o caminho, aceita ~")
		width = full
		at, st := x+width-2, uv.Style{Fg: colText, Bg: colSel}
		if f.field == fieldBrowse {
			g.text(at-1, row, "❯", bold(colBlue), 1) // a mark besides the color
			st.Bg = colBlue
		}
		g.button(at, row, "📁", st, func() { f.field = fieldBrowse; m.browse() })
	} else {
		input(field, x+13, f.path, "digite o caminho, aceita ~")
	}
	y++
	title("Modelo")
	if slices.Contains(f.fields(), fieldModel) {
		mark(fieldModel)
		input(fieldModel, x+2, f.model, "padrão da CLI")
	} else {
		g.text(x+3, y, "não se aplica", fg(colDim), width)
		y++
	}
	y++
	if m.asked != nil {
		g.text(x+1, min(y, h-3), "⠿ abrindo…", bold(colBlue), w-2)
	} else if m.picking != nil {
		g.text(x+1, min(y, h-3), "⠿ escolhendo a pasta na janela do sistema…", bold(colBlue), w-2)
	} else if f.fail != "" {
		g.text(x+1, min(y, h-3), "✗ "+f.fail, bold(colRed), w-2)
	}
	y = min(y+1, h-2)
	enter, act := "Enter  abrir", m.create
	if f.field == fieldBrowse {
		enter, act = "Enter  escolher pasta", m.browse
	}
	at := g.button(x+1, y, enter, uv.Style{Fg: colBase, Bg: colBlue, Attrs: uv.AttrBold}, act) + 2
	at = g.button(at, y, "Esc  cancelar", uv.Style{Fg: colText, Bg: colSel, Attrs: uv.AttrBold}, m.cancelOpen) + 2
	g.text(at, y, "↑↓ campo · ←→ escolha", fg(colDim), x+w-at)
}
