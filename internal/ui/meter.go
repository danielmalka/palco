package ui

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The use of the machine, beside the name in the sidebar. Linux only, read by
// the window itself.

const meterEvery = 2 * time.Second

// sample is one reading: the CPU time counted since the start of the machine,
// busy and in total, and the memory in use. total is 0 and mem is -1 when not
// read.
type sample struct {
	busy, total uint64
	mem         int // percent
}

type meter struct {
	last sample
	text string // empty without data
}

func readMeter() tea.Msg {
	// A file that cannot be read gives no bytes, which parse as no data.
	stat, _ := os.ReadFile("/proc/stat")
	mem, _ := os.ReadFile("/proc/meminfo")
	s := sample{mem: parseMem(mem)}
	s.busy, s.total = parseStat(stat)
	return s
}

// measure shows s, the CPU as used since the reading before, and asks for the
// next one.
func (m *model) measure(s sample) tea.Cmd {
	var parts []string
	// The counters may go back, as iowait does: then there is no number.
	if last := m.meter.last; last.total > 0 && s.total > last.total && s.busy >= last.busy {
		used, all := s.busy-last.busy, s.total-last.total
		parts = append(parts, fmt.Sprintf("cpu %d%%", min(100, (used*100+all/2)/all)))
	}
	if s.mem >= 0 {
		parts = append(parts, fmt.Sprintf("mem %d%%", s.mem))
	}
	m.meter = meter{s, strings.Join(parts, " · ")}
	return tea.Tick(meterEvery, func(time.Time) tea.Msg { return readMeter() })
}

// parseStat reads the first line of /proc/stat: user nice system idle iowait irq
// softirq steal. The guest times that follow are counted in user already.
func parseStat(data []byte) (busy, total uint64) {
	first, _, _ := bytes.Cut(data, []byte("\n"))
	f := strings.Fields(string(first))
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0
	}
	var idle uint64
	for i, s := range f[1:min(len(f), 9)] {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0
		}
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return total - idle, total
}

// parseMem is the percentage of the memory in use as /proc/meminfo tells, -1
// when it does not.
func parseMem(data []byte) int {
	var total, free uint64
	found := 0
	for l := range strings.Lines(string(data)) {
		f := strings.Fields(l)
		if len(f) < 2 || f[0] != "MemTotal:" && f[0] != "MemAvailable:" {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			return -1
		}
		if f[0] == "MemTotal:" {
			total = n
		} else {
			free = n
		}
		found++
	}
	if found != 2 || total == 0 || free > total {
		return -1
	}
	return int(((total-free)*100 + total/2) / total)
}
