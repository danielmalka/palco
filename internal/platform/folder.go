package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// maxPath bounds the folder a dialog may answer, as a typed one.
const maxPath = 4096

// The dialogs of the desktop, the first found wins. The start folder is one
// argument: no shell reads it.
var folderPickers = []struct {
	name string
	args func(start string) []string
}{
	// The final slash opens inside the folder rather than selecting it.
	{"zenity", func(start string) []string {
		return []string{"--file-selection", "--directory", "--filename=" + strings.TrimSuffix(start, "/") + "/"}
	}},
	{"kdialog", func(start string) []string { return []string{"--getexistingdirectory", start} }},
}

// FolderPicker returns what asks the owner for a folder with the dialog of the
// desktop, or nil when env has no screen or no program for it. The dialog stays
// open until answered or until ctx ends.
func FolderPicker(env []string) func(ctx context.Context, start string) (string, error) {
	screen := func(v string) bool {
		name, value, _ := strings.Cut(v, "=")
		return value != "" && (name == "DISPLAY" || name == "WAYLAND_DISPLAY")
	}
	if !slices.ContainsFunc(env, screen) {
		return nil
	}
	env = slices.Clone(env)
	for _, p := range folderPickers {
		path, err := lookPath(p.name, env)
		if err != nil {
			continue
		}
		return func(ctx context.Context, start string) (string, error) {
			return askFolder(ctx, env, path, p.args(start))
		}
	}
	return nil
}

var errAnswer = errors.New("the dialog did not answer a folder")

// capped keeps a path and its line end, and fails on more.
type capped struct{ b []byte }

func (c *capped) Write(p []byte) (int, error) {
	if len(c.b)+len(p) > maxPath+1 {
		return 0, errAnswer
	}
	c.b = append(c.b, p...)
	return len(p), nil
}

// askFolder runs a dialog and takes its output as data: one line, the whole path
// of a folder that exists.
func askFolder(ctx context.Context, env []string, path string, args []string) (string, error) {
	out := &capped{}
	cmd := exec.CommandContext(ctx, path, args...)
	// No input or error output set: nothing reaches the terminal of the window.
	cmd.Dir, cmd.Env, cmd.Stdout = "/", env, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", err
	}
	dir := strings.TrimSuffix(string(out.b), "\n")
	if len(dir) > maxPath || !filepath.IsAbs(dir) || !utf8.ValidString(dir) || strings.ContainsFunc(dir, unicode.IsControl) {
		return "", errAnswer
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", errAnswer
	}
	return dir, nil
}
