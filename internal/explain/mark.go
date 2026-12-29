package explain

import (
	"slices"
	"strings"
)

// What a line may hold for its parts to be searched for the cause of a danger:
// each part costs a reading of the whole.
const (
	markParts = 100
	markBytes = 4 << 10
)

// mark says which parts cause the dangers: those without which the danger is no
// longer found. A program is only blamed for what none of its words explains.
func mark(line string, parts []Part) {
	if len(parts) > markParts || len(line) > markBytes || len(direct(line)) == 0 {
		return
	}
	program := func(p Part) bool { return p.Kind == "programa" || p.Kind == "subcomando" }
	word := func(p Part) bool { return !program(p) && p.Kind != "espaço" && p.Kind != "redirecionamento" }
	// lost is what stops being found in parts[from:to] without parts[i]. With
	// alone, the other words are left out too: two that cause the same danger
	// would hide one another.
	lost := func(from, to, i int, alone bool) []string {
		var with, without strings.Builder
		for j := from; j < to; j++ {
			text := parts[j].Text
			if alone && j != i && word(parts[j]) {
				text = " "
			}
			with.WriteString(text)
			if j == i {
				text = " "
			}
			without.WriteString(text)
		}
		left := direct(without.String())
		return slices.DeleteFunc(direct(with.String()), func(d string) bool { return slices.Contains(left, d) })
	}
	var explained []string
	blame := func(from, to, i int) {
		if found := lost(from, to, i, false); slices.ContainsFunc(found, func(d string) bool { return !slices.Contains(explained, d) }) {
			parts[i].Danger = true
		}
	}
	// Each command apart, so that one said twice is marked twice.
	for from := 0; from < len(parts); {
		to := from
		for to < len(parts) && parts[to].Kind != "operador" {
			to++
		}
		var words []string
		for i := from; i < to; i++ {
			if word(parts[i]) {
				if found := append(lost(from, to, i, false), lost(from, to, i, true)...); len(found) > 0 {
					parts[i].Danger = true
					words = append(words, found...)
				}
			}
		}
		explained = words
		for i := from; i < to; i++ {
			if program(parts[i]) {
				blame(from, to, i)
			}
		}
		from = to + 1
	}
	// What only the line as a whole shows, such as a download into a shell.
	explained = nil
	var text strings.Builder
	for _, p := range parts {
		if p.Kind == "operador" {
			explained = append(explained, direct(text.String())...)
			text.Reset()
			continue
		}
		text.WriteString(p.Text)
	}
	explained = append(explained, direct(text.String())...)
	for i := range parts {
		if program(parts[i]) {
			blame(0, len(parts), i)
		}
	}
}
