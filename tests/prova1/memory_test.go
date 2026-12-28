package prova1

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// limitMB is the ceiling per session of ADR-001.
const limitMB = 100

// resident is the resident memory of a process, in MB.
func (p *proof) resident(pid int) float64 {
	p.Helper()
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		p.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(status), "VmRSS:")
	kb, err := strconv.Atoi(strings.Fields(rest)[0])
	if err != nil {
		p.Fatal(err)
	}
	return float64(kb) / 1024
}

// Memory of the background process with a full history of 120 columns, every
// cell with its own color (the worst case), and after much more output. Passing
// the ceiling fails, and so does memory that does not stop growing.
func TestMemoria(t *testing.T) {
	for _, lib := range libs {
		t.Run(lib, func(t *testing.T) { // one at a time, so that the numbers are steady
			p := newProof(t, "Memória", lib)
			var chunk strings.Builder
			for y := range history + 30 {
				for x := range 120 {
					fmt.Fprintf(&chunk, "\x1b[38;2;%d;%d;%dm%c", y%256, x, (x+y)%256, 'a'+(x+y)%26)
				}
				chunk.WriteString("\r\n")
			}
			p.write("paint", chunk.String()+"FULL>")
			w := p.run(144, 30, "--emulator", lib, "--", "/bin/sh", "-c",
				`stty raw -echo; printf 'EMPTY>'; while [ ! -e gate ]; do sleep 0.01; done; cat paint; while [ ! -e more ]; do sleep 0.01; done; cat paint paint paint paint; printf 'LATER>'; while [ ! -e most ]; do sleep 0.01; done; cat paint paint paint paint; printf 'LAST>'; exec sleep 100`)
			w.see("EMPTY>")
			empty := p.resident(p.daemon())
			p.write("gate", "")
			w.see("FULL>")
			filled := p.resident(p.daemon())
			p.write("more", "")
			w.see("LATER>")
			later := p.resident(p.daemon())
			p.write("most", "")
			w.see("LAST>")
			last := p.resident(p.daemon())
			t.Logf("memória %s: vazio %.1f MB, histórico cheio %.1f MB, depois de mais 4x %.1f MB, de mais 8x %.1f MB",
				lib, empty, filled, later, last)
			if max(filled, later, last) > limitMB {
				p.bad("biblioteca", "%s passes the ceiling of %d MB per session of ADR-001", lib, limitMB)
			}
			if last > later*1.15 {
				p.bad("biblioteca", "memory keeps growing: %.1f MB, then %.1f MB", later, last)
			}
		})
	}
}

// The delay from a key typed to its echo on the outer screen, for the record.
func TestAtraso(t *testing.T) {
	for _, lib := range libs {
		t.Run(lib, func(t *testing.T) {
			p := newProof(t, "Atraso", lib)
			w := p.start("-modes", ">", "-echo", "text")
			w.see(">")
			var took []time.Duration
			typed := ">"
			for i := range 60 {
				typed += string(rune('a' + i%26))
				start := time.Now()
				w.typed(typed[len(typed)-1:])
				for !strings.Contains(w.grid().text(), typed[1:]) {
					if time.Since(start) > deadline {
						p.Fatal("no echo")
					}
					time.Sleep(time.Millisecond)
				}
				took = append(took, time.Since(start))
			}
			slices.Sort(took)
			t.Logf("atraso %s: mediana %v, p95 %v, máximo %v", lib, took[30], took[57], took[59])
		})
	}
}
