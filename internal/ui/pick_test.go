package ui

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// picker answers what the test sends, and keeps where it was asked to start.
type picker struct {
	starts []string
	answer chan string
}

func (p *picker) pick(ctx context.Context, start string) (string, error) {
	p.starts = append(p.starts, start)
	select {
	case dir := <-p.answer:
		if dir == "" {
			return "", errors.New("cancelled")
		}
		return dir, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func picking(t *testing.T, w, h int) (*model, *picker) {
	t.Helper()
	m, _ := window(t, w, h, three...)
	p := &picker{answer: make(chan string, 1)}
	m.pickFolder = p.pick
	m.openNew()
	return m, p
}

// toIcon moves the focus of the form to the folder icon.
func toIcon(t *testing.T, m *model) {
	t.Helper()
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyDown, 0)
	if m.form.field != fieldBrowse {
		t.Fatalf("field %d", m.form.field)
	}
}

// done runs the command of the dialog asked for, with its answer.
func done(m *model, p *picker, cmd tea.Cmd, dir string) {
	p.answer <- dir
	m.Update(cmd())
}

func TestPickFolderByKeyAndClick(t *testing.T) {
	dir := t.TempDir()
	home, _ := os.UserHomeDir()
	m, p := picking(t, 140, 40)
	m.form.dirs = nil // the typed one, still empty: it starts at home
	wants(t, m, "Enter  abrir")
	toIcon(t, m)
	wants(t, m, "Enter  escolher pasta")
	cmd := press(m, tea.KeyEnter, 0)
	if cmd == nil || press(m, tea.KeyEnter, 0) != nil {
		t.Fatal("not one dialog")
	}
	wants(t, m, "📁", "escolhendo")
	done(m, p, cmd, dir)
	if m.folder() != dir || m.form.field != fieldDir || !slices.Equal(p.starts, []string{home}) {
		t.Fatalf("%q, field %d, starts %v", m.folder(), m.form.field, p.starts)
	}

	for y, row := range rowsOf(m) {
		if at := len(row); at > 0 && slices.Contains([]rune(row), '📁') {
			_, c := m.Update(tea.MouseClickMsg{X: column(t, row, "📁"), Y: y, Button: tea.MouseLeft})
			if c == nil {
				t.Fatal("the click asked for nothing")
			}
			done(m, p, c, "")
		}
	}
	if m.folder() != dir || m.picking != nil || !slices.Equal(p.starts, []string{home, dir}) {
		t.Fatalf("cancelled: %q, starts %v", m.folder(), p.starts)
	}
}

// What comes for a form left or changed touches nothing.
func TestPickFolderLateAnswer(t *testing.T) {
	dir := t.TempDir()
	for name, then := range map[string]func(*model){
		"left":     func(m *model) { press(m, tea.KeyEscape, 0) },
		"reopened": func(m *model) { press(m, tea.KeyEscape, 0); m.openNew() },
		"renewed":  func(m *model) { m.openNew() },
		"typed":    func(m *model) { press(m, tea.KeyUp, 0); m.Update(tea.PasteMsg{Content: "/x"}) },
		"chosen":   func(m *model) { press(m, tea.KeyUp, 0); press(m, tea.KeyRight, 0) },
	} {
		m, p := picking(t, 140, 40)
		toIcon(t, m)
		cmd := press(m, tea.KeyEnter, 0)
		then(m)
		before := m.form
		done(m, p, cmd, dir)
		if m.form.path != before.path || m.form.dir != before.dir {
			t.Errorf("%s: %q, choice %d", name, m.form.path, m.form.dir)
		}
		m.picks.Wait()
	}
}

// What a typed path could not hold does not come in by the dialog.
func TestPickFolderUnseenCharacter(t *testing.T) {
	m, p := picking(t, 140, 40)
	toIcon(t, m)
	done(m, p, press(m, tea.KeyEnter, 0), "/tmp/a\u202eb")
	if m.form.path != "" {
		t.Fatalf("%q", m.form.path)
	}
}

func TestPickFolderIconOnlyWithProgram(t *testing.T) {
	m, _ := window(t, 140, 40, three...)
	m.openNew()
	press(m, tea.KeyDown, 0)
	press(m, tea.KeyDown, 0)
	if m.form.field != fieldModel || slices.Contains([]rune(screenText(m)), '📁') {
		t.Fatalf("field %d:\n%s", m.form.field, screenText(m))
	}
}

// The split form is the same form, and no size breaks it.
func TestPickFolderSplitAndSizes(t *testing.T) {
	m, p := picking(t, 140, 40)
	m.form.split = &dividing{from: m.sel}
	wants(t, m, "📁")
	toIcon(t, m)
	cmd := press(m, tea.KeyEnter, 0)
	for _, w := range []int{1, 8, 20, 59, 80, 113} {
		for _, h := range []int{1, 8, 18, 24} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			rowsOf(m)
		}
	}
	done(m, p, cmd, "")
}
