package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestMeterParsing(t *testing.T) {
	busy, total := parseStat([]byte("cpu  10 0 20 60 10 0 0 0 5 0\ncpu0 1 2 3 4\n"))
	if busy != 30 || total != 100 {
		t.Errorf("busy %d of %d", busy, total)
	}
	for _, bad := range []string{"", "cpu 1 2", "intr 1 2 3 4 5", "cpu a b c d e"} {
		if _, total := parseStat([]byte(bad)); total != 0 {
			t.Errorf("%q: total %d", bad, total)
		}
	}
	if got := parseMem([]byte("MemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 390 kB\n")); got != 61 {
		t.Errorf("mem %d", got)
	}
	for _, bad := range []string{"", "MemTotal: 1000 kB\n", "MemTotal: 0 kB\nMemAvailable: 0 kB\n", "MemTotal: 1 kB\nMemAvailable: 2 kB\n"} {
		if got := parseMem([]byte(bad)); got != -1 {
			t.Errorf("%q: mem %d", bad, got)
		}
	}
}

func TestMeterBesideTheName(t *testing.T) {
	m, _ := window(t, 140, 40)
	first := func() string { return strings.Split(screenText(m), "\n")[0] }
	none := func() {
		t.Helper()
		if strings.Contains(first(), "%") {
			t.Errorf("a number without data: %q", first())
		}
	}
	none()
	m.Update(sample{mem: -1})
	none()
	m.Update(sample{busy: 100, total: 1000, mem: 61})
	if !strings.Contains(first(), "Palco  mem 61%") {
		t.Errorf("first reading: %q", first())
	}
	_, cmd := m.Update(sample{busy: 123, total: 1100, mem: 61})
	if !strings.Contains(first(), "Palco  cpu 23% · mem 61%") || cmd == nil {
		t.Errorf("second reading: %q", first())
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	none()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.Update(sample{mem: -1})
	none()
}
