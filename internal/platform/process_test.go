package platform

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStartGivesOnlyTheGivenEnvironment(t *testing.T) {
	t.Setenv("PALCO_CALLER", "leaked")
	p, err := Start([]string{"/bin/sh", "-c", `echo "[$PALCO_CALLER]"`}, t.TempDir(), nil, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(5*time.Second, p.Kill)
	defer timer.Stop()
	out, _ := io.ReadAll(p) // ends with an error once the program is gone
	if code := p.Wait(); code != 0 || strings.TrimSpace(string(out)) != "[]" {
		t.Errorf("code %d, output %q", code, out)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStartDetachedInheritsNothing(t *testing.T) {
	dir := t.TempDir()
	// A descriptor without close-on-exec, as one inherited from a shell.
	fd, err := syscall.Open(filepath.Join(dir, "held"), syscall.O_CREAT|syscall.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Close(fd) }()
	out := filepath.Join(dir, "out")
	// The report ends when the program releases its standard error.
	script := `{ ls -l /proc/$$/fd; cut -d' ' -f6 /proc/$$/stat; echo $$; } > "$0.tmp"; mv "$0.tmp" "$0"; echo why >&2`
	report, err := StartDetached("/bin/sh", "-c", script, out)
	if err != nil || report != "why" {
		t.Fatalf("report %q, %v", report, err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data))
	if strings.Contains(string(data), "held") {
		t.Errorf("descriptor inherited:\n%s", data)
	}
	if session, pid := fields[len(fields)-2], fields[len(fields)-1]; session != pid {
		t.Errorf("session %s of process %s", session, pid)
	}
}
