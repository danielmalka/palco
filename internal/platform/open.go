package platform

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// OpenPTY returns both ends of a new pseudoterminal. The other end is opened
// through the master itself (TIOCGPTPEER, Linux 4.13), never by name: a name
// once failed to open right after it was made, and a wrong one is somebody
// else's terminal. pty.Open of creack v1.1.24 did open /dev/pts/0 that way, by
// handing ioctl a uintptr to a stack variable that had moved.
func OpenPTY() (master, tty *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	fd := int(master.Fd())
	// The other end stays locked until this.
	err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0)
	if err == nil {
		// The flags go by value, not by address.
		peer, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCGPTPEER,
			uintptr(unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC))
		if errno != 0 {
			err = fmt.Errorf("open the other end of the terminal: %w", errno)
		} else {
			tty = os.NewFile(peer, "peer of "+master.Name())
		}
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
