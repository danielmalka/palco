package platform

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ErrShell is returned for a shell whose aliases are not read.
var ErrShell = errors.New("only the aliases of zsh and bash are read")

// ErrExited is returned for a shell that ended without answering.
var ErrExited = errors.New("the shell ended without answering")

// maxAliases bounds what the shell may answer.
const maxAliases = 64 << 10

// The scripts write to descriptor 3, apart from whatever the start files print:
// a NUL, "=text" and a NUL for the alias of $1, then for the alias its first
// word names and so on, none twice, and "end" and a NUL. The name is only ever
// an argument and a key: it is never part of the script.
var aliasScripts = map[string]string{
	"zsh": `\builtin emulate zsh
IFS=$' \t\n' w=$1 seen=' '
\builtin printf '\0' >&3
while [[ -n $w && $seen != *" $w "* && -n ${aliases[$w]+x} ]]; do
  seen+="$w "
  v=${aliases[$w]}
  \builtin printf '=%s\0' "$v" >&3
  a=(${=v}) w=${a[1]}
done
\builtin printf 'end\0' >&3`,
	"bash": `\builtin set +eu -f
IFS=$' \t\n' w=$1 seen=' '
\builtin printf '\0' >&3
while [[ -n $w && $seen != *" $w "* && -n ${BASH_ALIASES[$w]+x} ]]; do
  seen+="$w "
  v=${BASH_ALIASES[$w]}
  \builtin printf '=%s\0' "$v" >&3
  a=($v) w=${a[0]}
done
\builtin printf 'end\0' >&3`,
}

// Found reports whether Start would find the program name with env.
func Found(name string, env []string) bool {
	_, err := lookPath(name, env)
	return err == nil
}

// Aliases asks an interactive shell, run in home with env, for the text of the
// alias name and of those it leads to, empty if there is none. The shell has no
// terminal and no input, and it and its process group are killed once it has
// answered, at the limit, when cancel is closed, or when this process is told
// to end.
func Aliases(shell, home string, env []string, name string, limit time.Duration, cancel <-chan struct{}) ([]string, error) {
	script := aliasScripts[filepath.Base(shell)]
	if script == "" || !filepath.IsAbs(shell) {
		return nil, ErrShell
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	// No input or output set: the null device.
	cmd := exec.Command(shell, "-i", "-c", script, "palco", name)
	cmd.Dir = home
	cmd.Env = append(slices.Clone(env), "PWD="+home)
	cmd.ExtraFiles = []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Before the start: a signal in between would not end the wait.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		return nil, err
	}
	defer func() {
		// Not reaped yet, so the number is still this group's.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	if err := r.SetReadDeadline(time.Now().Add(limit)); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-stop:
			_ = r.SetReadDeadline(time.Now())
		case <-cancel:
			_ = r.SetReadDeadline(time.Now())
		case <-done:
		}
	}()
	// The end mark, not the end of the pipe: what a start file left running
	// holds it open.
	var out []byte
	buf := make([]byte, 4096)
	for !bytes.HasSuffix(out, []byte("\x00end\x00")) {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if errors.Is(err, io.EOF) && !bytes.HasSuffix(out, []byte("\x00end\x00")) {
			return nil, ErrExited
		}
		if err != nil && !errors.Is(err, io.EOF) || len(out) > maxAliases {
			return nil, errors.New("the shell did not answer")
		}
	}
	var texts []string
	for _, part := range strings.Split(string(out), "\x00")[1:] {
		if text, ok := strings.CutPrefix(part, "="); ok {
			texts = append(texts, text)
		}
	}
	return texts, nil
}
