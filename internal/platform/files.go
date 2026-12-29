// Package platform holds every system call Palco makes: pseudoterminals,
// detached processes, the lock and the permissions. Linux and WSL only.
package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// ErrLocked reports that another process holds the lock.
var ErrLocked = errors.New("already locked")

// PrepareDir creates a directory only its owner can reach, and tightens an
// existing one. A link or a directory of another user is refused.
func PrepareDir(path string) error {
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	if err := owned(path, info); err != nil {
		return err
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(path, 0o700); err != nil {
			return err
		}
	}
	// What someone else planted while the directory was open to them is neither
	// used nor followed.
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // such as a socket just removed
		}
		if err != nil {
			return err
		}
		name := filepath.Join(path, e.Name())
		if info.Mode()&fs.ModeSymlink != 0 {
			// The settings are never read through a link, which is no reason to
			// keep Palco from opening, or from ending its sessions.
			if e.Name() == "config.toml" {
				continue
			}
			return fmt.Errorf("%s is a link: remove it", name)
		}
		if err := owned(name, info); err != nil {
			return err
		}
	}
	return nil
}

// ownerUID is the only user whose files are used.
var ownerUID = func(fs.FileInfo) int { return os.Getuid() }

func owned(path string, info fs.FileInfo) error {
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != ownerUID(info) {
		return fmt.Errorf("%s belongs to another user", path)
	}
	return nil
}

// OpenOwned opens a regular file of the user for reading. A link in its place
// is refused, and a pipe does not hold the call.
func OpenOwned(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", path)
	}
	if err == nil {
		err = owned(path, info)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// Owned reports whether every path that exists is of the user.
func Owned(paths ...string) bool {
	for _, path := range paths {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || owned(path, info) != nil {
			return false
		}
	}
	return true
}

// CheckPeer reports an error unless the other end of a Unix socket connection
// runs as uid.
func CheckPeer(nc net.Conn, uid int) error {
	peer, err := credentials(nc)
	if err != nil {
		return err
	}
	if int(peer.Uid) != uid {
		return fmt.Errorf("the other end of the socket belongs to another user (%d)", peer.Uid)
	}
	return nil
}

// PeerPID is the process at the other end of a Unix socket connection: the one
// that listens on it.
func PeerPID(nc net.Conn) (int, error) {
	peer, err := credentials(nc)
	if err != nil {
		return 0, err
	}
	return int(peer.Pid), nil
}

// shortcut: SO_PEERCRED is Linux only; Windows and macOS need their own.
func credentials(nc net.Conn) (*syscall.Ucred, error) {
	sc, ok := nc.(syscall.Conn)
	if !ok {
		return nil, errors.New("the peer of this connection cannot be checked")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return nil, err
	}
	var peer *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		peer, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return nil, err
	}
	if credErr != nil {
		return nil, fmt.Errorf("check the peer: %w", credErr)
	}
	return peer, nil
}

// Lock takes an exclusive lock on a file, held until it is closed or the
// process ends.
func Lock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return f, nil
}

// Listen opens a Unix socket for its owner only, replacing one left behind.
// The caller holds the lock, and path is inside a prepared directory.
func Listen(path string) (*net.UnixListener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

// OpenAppend opens a file of the user to add to its end, creating it with 0600
// and tightening an existing one. A link in its place is refused. It can also
// read, to see how the file ends.
func OpenAppend(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", path)
	}
	if err == nil {
		err = owned(path, info)
	}
	if err == nil && info.Mode().Perm() != 0o600 {
		err = f.Chmod(0o600)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
