package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakePicker puts a program called name, with that shell body, in a PATH of its
// own. The real dialog is never reached: PATH holds nothing else.
func fakePicker(t *testing.T, name, body string) []string {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + bin, "DISPLAY=:99"}
}

func TestFolderPickerOffered(t *testing.T) {
	env := fakePicker(t, "zenity", "exit 1")
	path := env[0]
	for name, c := range map[string]struct {
		env  []string
		want bool
	}{
		"x":            {[]string{path, "DISPLAY=:0"}, true},
		"wayland":      {[]string{path, "WAYLAND_DISPLAY=wayland-0"}, true},
		"kdialog":      {fakePicker(t, "kdialog", "exit 1"), true},
		"no screen":    {[]string{path}, false},
		"empty screen": {[]string{path, "DISPLAY="}, false},
		"no program":   {[]string{"PATH=" + t.TempDir(), "DISPLAY=:0"}, false},
	} {
		if got := FolderPicker(c.env) != nil; got != c.want {
			t.Errorf("%s: offered %v", name, got)
		}
	}
}

// The start folder is one argument, never read by a shell.
func TestFolderPickerArguments(t *testing.T) {
	root := t.TempDir()
	start := filepath.Join(root, "a b; touch pwned $(id)")
	if err := os.Mkdir(start, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"zenity":  "--file-selection\n--directory\n--filename=" + start + "/\n",
		"kdialog": "--getexistingdirectory\n" + start + "\n",
	} {
		args := filepath.Join(root, name)
		env := fakePicker(t, name, `printf '%s\n' "$@" > '`+args+`'; printf '%s\n' '`+root+`'`)
		got, err := FolderPicker(env)(context.Background(), start)
		said, _ := os.ReadFile(args)
		if err != nil || got != root || string(said) != want {
			t.Errorf("%s: %q, %v, arguments %q", name, got, err, said)
		}
	}
}

func TestFolderPickerAnswer(t *testing.T) {
	dir := t.TempDir()
	odd := filepath.Join(dir, "com\ttab")
	file := filepath.Join(dir, "file")
	if err := os.Mkdir(odd, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"cancelled":  "printf '%s\\n' '" + dir + "'; exit 1",
		"nothing":    "",
		"relative":   "echo .",
		"two lines":  "printf '%s\\n%s\\n' '" + dir + "' '" + dir + "'",
		"control":    "printf '%s\\n' '" + odd + "'",
		"not there":  "echo '" + dir + "/no'",
		"not folder": "echo '" + file + "'",
		"too long":   "printf '/'; printf '%05000d\\n' 0 | tr 0 /",
		"endless":    "while :; do echo /; done",
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		got, err := FolderPicker(append(fakePicker(t, "zenity", body), "X="))(ctx, dir)
		cancel()
		if err == nil || got != "" {
			t.Errorf("%s: %q accepted", name, got[:min(len(got), 80)])
		}
	}
}

func TestFolderPickerStopped(t *testing.T) {
	// The fake names sleep by its path: PATH holds the fake alone.
	env := fakePicker(t, "zenity", "/bin/sleep 60")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	begun := time.Now()
	_, err := FolderPicker(env)(ctx, strings.Repeat("/", 1))
	if err == nil || time.Since(begun) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(begun))
	}
}
