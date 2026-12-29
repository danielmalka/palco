package ui

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/danielmalka/palco/internal/protocol"
)

// file draws what an edit does to one file.
func (b *body) file(f protocol.FileChange) {
	removed := fmt.Sprintf("-%d", f.Removed)
	if f.RemovedUnknown {
		removed = "removidas: " + noData
	}
	// The path whole, then the counts.
	rows := hard("▾ "+f.Path, b.w-4)
	for _, row := range rows[:len(rows)-1] {
		b.row(2, row, bold(colText), colSel)
	}
	last := rows[len(rows)-1]
	added := ""
	if len(f.Lines) > 0 || f.Added > 0 {
		added = fmt.Sprintf("+%d", f.Added)
	}
	note := ""
	switch {
	case f.Deleted:
		added, removed = "", "APAGA o arquivo"
	case f.Created:
		note, removed = "cria ou sobrescreve", ""
	case f.All:
		note = "(em cada ocorrência)"
	}
	counts := func(at, y int) {
		at = b.g.text(at, y, added, bold(colGreen), b.x+b.w-1-at)
		if added != "" {
			at += 2
			if !f.RemovedUnknown {
				at--
			}
		}
		if removed != "" && (added != "" || !f.RemovedUnknown || f.Deleted) {
			at = b.g.text(at, y, removed, bold(colRed), b.x+b.w-1-at)
		}
		if note != "" {
			b.g.text(at+1, y, note, fg(colDim), b.x+b.w-2-at)
		}
	}
	// Under the path when they do not fit beside it.
	beside := ansi.StringWidth(last)+2+ansi.StringWidth(added+removed+note)+5 < b.w
	b.add(func(y int) {
		b.g.fill(b.x+1, y, b.w-2, 1, colSel)
		at := b.g.text(b.x+2, y, last, bold(colText), b.w-3)
		if beside {
			counts(at+2, y)
		}
	})
	if !beside {
		b.add(func(y int) { counts(b.x+4, y) })
	}
	if f.MovedTo != "" {
		b.code(4, "move para "+f.MovedTo+", por cima se existir", bold(colAmber), nil)
	}
	// A removal, a move and a new empty file have no lines to tell.
	if len(f.Lines) == 0 && !f.Deleted && !f.Created && f.MovedTo == "" {
		b.text(4, "linhas: "+noData, fg(colDim), nil)
	}
	for _, line := range f.Lines {
		if line == "" {
			continue
		}
		var back color.Color
		sign, st := line[:1], fg(colDim)
		switch sign {
		case "+":
			back, st = colAdd, bold(colGreen)
		case "-":
			back, st = colDel, bold(colRed)
		}
		for i, row := range hard(strings.ReplaceAll(line[1:], "\t", "    "), b.w-7) {
			first := i == 0
			b.add(func(y int) {
				if back != nil {
					b.g.fill(b.x+1, y, b.w-2, 1, back)
				}
				if first {
					b.g.text(b.x+2, y, sign, st, 1)
				}
				b.g.text(b.x+4, y, row, fg(colText), b.w-5)
			})
		}
	}
	b.blank()
}
