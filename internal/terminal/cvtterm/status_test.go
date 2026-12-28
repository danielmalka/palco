package cvtterm

import (
	"encoding/base64"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"tuios.dev/progstatus"

	"github.com/danielmalka/palco/internal/terminal"
)

func report(body string) string { return "\x1b]7501;" + body + "\x1b\\" }

func (h *harness) status(t *testing.T, output string, want terminal.Status) {
	t.Helper()
	h.write(output)
	if got := h.Status(); got != want {
		t.Errorf("after %q: %+v, want %+v", output, got, want)
	}
}

func TestStatusQuery(t *testing.T) {
	h := newHarness(t, 20, 5)
	// Cut between two writes, and ended by BEL.
	h.write("\x1b]75")
	h.write("01;?\a")
	want := "\x1b]7501;?\x1b\\"
	var got []byte
	for range len(want) {
		select {
		case b := <-h.out:
			got = append(got, b)
		case <-h.done:
			t.Fatal("closed")
		}
	}
	if string(got) != want {
		t.Errorf("reply %q", got)
	}
}

func TestStatus(t *testing.T) {
	var (
		none    = terminal.Status{}
		idle    = terminal.Status{State: "idle"}
		working = terminal.Status{State: "working", Busy: true}
		blocked = terminal.Status{State: "blocked", Busy: true}
	)
	h := newHarness(t, 20, 5)
	h.status(t, "text", none)
	h.status(t, report("state=idle"), idle)
	h.status(t, report("state=working:id=bg"), terminal.Status{State: "idle", Busy: true})
	h.status(t, report("state=clear:id=bg"), idle)
	h.status(t, report("state=error"), terminal.Status{State: "error"})
	// A finished root does not hide that something is still working.
	h.status(t, report("state=working:id=bg")+report("state=done"), terminal.Status{State: "done", Busy: true})
	h.status(t, report("state=clear"), none)
	// The trust screen of Codex, the refusal and the interruption.
	h.status(t, report("state=blocked:kind=permission:id=startup/trust"), blocked)
	h.status(t, report("state=clear:id=startup/trust")+report("state=idle"), idle)
	h.status(t, report("state=blocked"), blocked)
	h.status(t, report("state=working"), working)
	h.status(t, report("state=blocked"), blocked)
	h.status(t, report("state=idle"), idle)
	// A shell prompt ends what a program left, not how it finished.
	h.status(t, report("state=blocked:id=child")+"\x1b]133;A\x1b\\", none)
	h.status(t, report("state=working")+"\x1b]133;B\x07", working)
	h.status(t, "\x1b]133;A;cl=m\x07", none)
	h.status(t, report("state=done")+"\x1b]133;A\x07", terminal.Status{State: "done"})
	// A full reset forgets everything.
	h.status(t, "\x1bc", none)
}

func TestStatusHostile(t *testing.T) {
	h := newHarness(t, 20, 5)
	for _, bad := range []string{
		"", "state", "state=nothing", "state=idle:id=bad id", "state=idle:msg=a=b", "state=idle:title=Gw==",
		"state=idle:x=" + strings.Repeat("a", 1<<20),
	} {
		h.write(report(bad))
		if got := h.Status(); got != (terminal.Status{}) {
			t.Fatalf("after %.60q: %+v", bad, got)
		}
	}
	for i := range 5000 {
		h.write(report(fmt.Sprintf("state=working:id=a%d:msg=aGVsbG8=", i)))
	}
	if n := h.Emulator.(*emulator).status.records.Len(); n != 256 {
		t.Errorf("%d records", n)
	}
	for _, r := range h.Emulator.(*emulator).status.records.Records() {
		if r.Msg != "" || r.Title != "" {
			t.Fatalf("kept %+v", r)
		}
	}
}

// A program that fills the store with records keeps neither a real one from
// showing nor a clear from removing: the oldest record gives way.
func TestStatusFullStore(t *testing.T) {
	h := newHarness(t, 20, 5)
	for i := range 256 {
		h.write(report(fmt.Sprintf("state=idle:id=fake%d", i)))
	}
	h.status(t, report("state=blocked"), terminal.Status{State: "blocked", Busy: true})
	h.status(t, report("state=clear"), terminal.Status{})
	for i := range 256 {
		h.write(report(fmt.Sprintf("state=blocked:id=fake%d", i)))
	}
	h.status(t, report("state=blocked:id=real"), terminal.Status{State: "blocked", Busy: true})
	h.status(t, report("state=clear"), terminal.Status{})
}

// What reaches the parser is whatever a program prints.
func TestParseHostileInput(t *testing.T) {
	seeds := []string{
		"", ":", "=", "::==::", "state", "state=", "=state", "state=working:id=", "state=working:id=/",
		"state=working:id=a//b", "state=blocked:progress=-1", "state=blocked:progress=99999999999999999999",
		"state=idle:msg=", "state=idle:msg==", "state=idle:msg====", "state=idle:title=A", "state=idle:app=",
		"state=clear:id=" + strings.Repeat("a/", 500), strings.Repeat("k", 5000) + "=v",
		"state=idle:msg=" + strings.Repeat("QUFB", 2000), "\x00\xff\x1b\u009b", "?",
	}
	random := rand.New(rand.NewPCG(1, 2))
	const alphabet = "stateidmsgprogresskndapl=:=/:?+.-_ 019AZ\x00\x1b\xff"
	for range 20000 {
		b := make([]byte, random.IntN(64))
		for i := range b {
			b[i] = alphabet[random.IntN(len(alphabet))]
		}
		seeds = append(seeds, "state=idle:"+string(b), string(b))
	}
	var store progstatus.Store
	for _, body := range seeds {
		progstatus.IsQuery([]byte(body))
		for _, n := range []int{-1, 0, len(body), 1 << 30} {
			if r, ok := progstatus.Parse([]byte(body), n); ok {
				store.Apply(r, 0)
			}
		}
	}
	if store.Len() > progstatus.MaxRecords {
		t.Errorf("%d records", store.Len())
	}
}

// Only a blocked record keeps its message, and it is the one shown.
func TestStatusNote(t *testing.T) {
	h := newHarness(t, 20, 5)
	msg := ":msg=" + base64.StdEncoding.EncodeToString([]byte("run rm"))
	h.status(t, report("state=working"+msg), terminal.Status{State: "working", Busy: true})
	h.status(t, report("state=blocked"+msg), terminal.Status{State: "blocked", Busy: true, Note: "run rm"})
	h.status(t, report("state=working"), terminal.Status{State: "working", Busy: true})
	h.status(t, report("state=blocked:id=sub"+msg), terminal.Status{State: "blocked", Busy: true, Note: "run rm"})
	h.status(t, report("state=clear:id=sub"), terminal.Status{State: "working", Busy: true})
	h.write(report("state=blocked:msg=" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("é", 900)))))
	if got := h.Status().Note; len(got) > maxNote || len(got) < maxNote-2 {
		t.Errorf("%d bytes", len(got))
	}
}
