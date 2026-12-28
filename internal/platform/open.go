package platform

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// OpenPTY returns both ends of a new pseudoterminal. pty.Open of creack v1.1.24
// hands ioctl a uintptr to a stack variable: when the stack moves, the number
// stays 0 and it opens /dev/pts/0, somebody else's terminal.
func OpenPTY() (master, tty *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	fd := int(master.Fd())
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err == nil {
		err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0)
	}
	if err == nil {
		tty, err = os.OpenFile("/dev/pts/"+strconv.Itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	}
	if err != nil {
		_ = master.Close()
		return nil, nil, err
	}
	return master, tty, nil
}

// StartPTY starts cmd as the session leader of a new terminal of that size.
func StartPTY(cmd *exec.Cmd, cols, rows int) (*os.File, error) {
	master, tty, err := OpenPTY()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tty.Close() }()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err = SetSize(master, cols, rows); err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_ = master.Close()
		return nil, err
	}
	return master, nil
}

// SetSize changes the size of a terminal. Unlike pty.Setsize of creack, it does
// not put the descriptor back in blocking mode.
func SetSize(f *os.File, cols, rows int) error {
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = conn.Control(func(fd uintptr) {
		failed = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: uint16(cols), Row: uint16(rows)})
	})
	if err != nil {
		return err
	}
	return failed
}
