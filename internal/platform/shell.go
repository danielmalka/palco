package platform

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// RunShell runs a command line with "sh -c", for at most limit, with input on
// its standard input, and returns its exit code. The command and what it started
// are killed at the limit, or when this process is told to end.
func RunShell(command string, input []byte, out, errOut io.Writer, limit time.Duration) (int, error) {
	stop := Shutdown()
	cmd := exec.Command("sh", "-c", command)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), out, errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 100 * time.Millisecond
	if err := cmd.Start(); err != nil {
		return 1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil // it ended well and left something holding a pipe
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return max(1, exit.ExitCode()), nil
		}
		return 0, err
	case <-time.After(limit):
	case <-stop:
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	<-done
	return 1, errors.New("the command was stopped")
}
