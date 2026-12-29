package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The command line of powershell is the same whatever the text is: the text goes
// by the standard input. A command that hangs is killed, and one that fails is
// tried once more.
func TestNotifyCommand(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "powershell")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> '" + dir + "/args'; cat >> '" + dir + "/input'\n"
	old, oldSend, oldWithin := PowerShell, NotifySend, notifyWithin
	t.Cleanup(func() { PowerShell, NotifySend, notifyWithin = old, oldSend, oldWithin })
	PowerShell, NotifySend = fake, ""
	write := func(body string) {
		if err := os.WriteFile(fake, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		_ = os.Remove(filepath.Join(dir, name))
		return string(data)
	}
	write(script)
	if err := Notify("plain"); err != nil {
		t.Fatal(err)
	}
	args := read("args")
	read("input")
	const name = `a"b'; $(touch x) ` + "`y` | z: precisa de você"
	if err := Notify(name); err != nil {
		t.Fatal(err)
	}
	if got := read("args"); got != args || strings.Contains(got, "touch x") {
		t.Errorf("the command line changed:\n%s", got)
	}
	if got := read("input"); got != name {
		t.Errorf("input %q", got)
	}
	write(script + "exit 3\n")
	if err := Notify("x"); err == nil || read("input") != "xx" {
		t.Errorf("a failure: %v", err)
	}
	write("#!/bin/sh\nsleep 30\n")
	notifyWithin = 100 * time.Millisecond
	start := time.Now()
	if err := Notify("x"); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("a command that hangs: %v after %v", err, time.Since(start))
	}
	PowerShell = ""
	if err := Notify("x"); !errors.Is(err, ErrNoNotifier) {
		t.Errorf("nothing to warn with: %v", err)
	}
}

// notify-send reads escapes in the body.
func TestNotifySendBackslash(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "notify-send")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nfor a; do last=$a; done; printf '%s' \"$last\" > '"+dir+"/body'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	old, oldSend := PowerShell, NotifySend
	t.Cleanup(func() { PowerShell, NotifySend = old, oldSend })
	PowerShell, NotifySend = "", fake
	if err := Notify(`a\nb <c>`); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "body")); string(got) != `a\\nb &lt;c&gt;` {
		t.Errorf("body %q", got)
	}
}
