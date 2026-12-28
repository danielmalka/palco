package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/creack/pty"
)

// Process is a program running on its own pseudoterminal, as the leader of its
// own session and process group. Read and Write are its terminal.
type Process struct {
	tty *os.File
	cmd *exec.Cmd

	mu     sync.Mutex
	reaped bool
}

// Start runs argv in dir with env, PWD set to dir. A program name without a slash is
// searched in the PATH of env, not in the caller's.
func Start(argv []string, dir string, env []string, cols, rows int) (*Process, error) {
	path, err := lookPath(argv[0], env)
	if err != nil {
		return nil, err
	}
	// A nil Env would hand the caller's environment to the program. Of a
	// repeated name exec keeps the last, so this PWD replaces the asker's.
	cmd := &exec.Cmd{Path: path, Args: argv, Dir: dir, Env: append(append([]string{}, env...), "PWD="+dir)}
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", argv[0], err)
	}
	defer func() { _ = master.Close() }()
	p := &Process{cmd: cmd}
	if p.tty, err = pollable(master); err != nil {
		p.Kill()
		p.Wait()
		return nil, err
	}
	return p, nil
}

// pollable duplicates f in non-blocking mode, so that Close interrupts a
// pending Read or Write.
func pollable(f *os.File) (*os.File, error) {
	syscall.ForkLock.RLock()
	fd, err := syscall.Dup(int(f.Fd()))
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), f.Name()), nil
}

func lookPath(name string, env []string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	var list string
	for _, v := range env {
		if p, ok := strings.CutPrefix(v, "PATH="); ok {
			list = p
		}
	}
	for _, dir := range filepath.SplitList(list) {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && filepath.IsAbs(path) && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	return "", fmt.Errorf("program %q not found in PATH", name)
}

// Read reads what the program writes.
func (p *Process) Read(b []byte) (int, error) { return p.tty.Read(b) }

// Write sends input to the program.
func (p *Process) Write(b []byte) (int, error) { return p.tty.Write(b) }

// Close closes the terminal.
func (p *Process) Close() error { return p.tty.Close() }

// Resize changes the terminal size. It does not use pty.Setsize, which would
// put the descriptor back in blocking mode.
func (p *Process) Resize(cols, rows int) error {
	conn, err := p.tty.SyscallConn()
	if err != nil {
		return err
	}
	size := pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}
	var errno syscall.Errno
	err = conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&size)))
	})
	if err == nil && errno != 0 {
		err = errno
	}
	return err
}

// Hangup sends SIGHUP to the process group.
func (p *Process) Hangup() { p.signal(syscall.SIGHUP) }

// Kill sends SIGKILL to the process group.
func (p *Process) Kill() { p.signal(syscall.SIGKILL) }

func (p *Process) signal(s syscall.Signal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.reaped { // afterwards the number may belong to someone else
		_ = syscall.Kill(-p.cmd.Process.Pid, s)
	}
}

// Wait waits for the program to end, kills what is left of its group and
// returns the exit code, 128+n for signal n.
func (p *Process) Wait() int {
	err := p.cmd.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	// Just reaped: pid_max makes reuse of the number by now impracticable.
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	p.reaped = true

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return -1
	}
	if st, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return 128 + int(st.Signal())
	}
	return p.cmd.ProcessState.ExitCode()
}
