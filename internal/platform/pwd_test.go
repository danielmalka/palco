package platform

import (
	"io"
	"strings"
	"testing"
)

// The program is told the folder it starts in, not the one of who asked.
func TestStartSetsPWD(t *testing.T) {
	dir := t.TempDir()
	p, err := Start([]string{"/usr/bin/env"}, dir, []string{"PWD=/elsewhere", "A=1"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	out, _ := io.ReadAll(p) // ends with an error once the program is gone
	p.Wait()
	if got := strings.ReplaceAll(string(out), "\r", ""); got != "A=1\nPWD="+dir+"\n" {
		t.Errorf("environment %q", got)
	}
}
