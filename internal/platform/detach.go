package platform

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// reportWait bounds the wait for a detached process to say whether it started.
const reportWait = 2 * time.Second

// detachedEnv is all a detached process takes from the caller's environment,
// which may hold credentials it would keep for as long as it runs: where to
// keep its files, the locale that sets character widths, and the Go runtime.
var detachedEnv = []string{"HOME", "LANG", "LC_ALL", "LC_CTYPE", "RUNEWIDTH_EASTASIAN", "GOGC", "GOMEMLIMIT", "GORACE"}

// StartDetached runs a program in its own session, with no terminal, none of
// the caller's descriptors and only detachedEnv of its environment. The program reports a failed start on its standard
// error and calls ReleaseStderr once it has started; the report is returned.
func StartDetached(path string, args ...string) (string, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	closeOnExecAll()

	cmd := exec.Command(path, args...)
	cmd.Dir = "/"
	cmd.Env = []string{} // nil would hand over the caller's
	for _, name := range detachedEnv {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	cmd.Stderr = w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()

	if err := r.SetReadDeadline(time.Now().Add(reportWait)); err != nil {
		return "", err
	}
	report, _ := io.ReadAll(io.LimitReader(r, 4096)) // a timeout leaves it empty
	return strings.TrimSpace(string(report)), nil
}

// closeOnExecAll keeps descriptors the caller inherited out of the next program.
func closeOnExecAll() {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return
	}
	for _, e := range entries {
		if fd, err := strconv.Atoi(e.Name()); err == nil && fd > 2 {
			syscall.CloseOnExec(fd)
		}
	}
}

// ReleaseStderr points the standard error at nothing, ending the start report.
func ReleaseStderr() error {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() { _ = null.Close() }()
	return syscall.Dup3(int(null.Fd()), 2, 0)
}

// Shutdown returns a channel that receives on SIGTERM and SIGINT.
func Shutdown() <-chan os.Signal {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	// Caught and dropped rather than ignored: an ignored signal would be
	// inherited by the programs, which are closed with SIGHUP.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	return stop
}

// Hangup returns a channel that receives on SIGHUP and SIGQUIT, for the screen
// to leave on its own terms. The signals are caught, not ignored, so programs
// started by the caller still get the default.
func Hangup() <-chan os.Signal {
	hangup := make(chan os.Signal, 1)
	// SIGABRT is left out on purpose: it asks for the goroutine dump.
	signal.Notify(hangup, syscall.SIGHUP, syscall.SIGQUIT)
	return hangup
}
