package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestPrepareDirAndSocketModes(t *testing.T) {
	home, err := os.MkdirTemp("", "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	dir := filepath.Join(home, ".palco")
	if err := PrepareDir(dir); err != nil || mode(t, dir) != 0o700 {
		t.Fatalf("create: %v, mode %o", err, mode(t, dir))
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := PrepareDir(dir); err != nil || mode(t, dir) != 0o700 {
		t.Fatalf("fix: %v, mode %o", err, mode(t, dir))
	}
	sock := filepath.Join(dir, "s")
	for range 2 { // the second time over a socket left behind
		l, err := Listen(sock)
		if err != nil {
			t.Fatal(err)
		}
		if mode(t, sock) != 0o600 {
			t.Fatalf("socket mode %o", mode(t, sock))
		}
		l.SetUnlinkOnClose(false)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := PrepareDir(link); err == nil {
		t.Fatal("symlink accepted")
	}
}

func TestPrepareDirRefusesAnotherUser(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root owns /")
	}
	if err := PrepareDir("/"); err == nil {
		t.Fatal("directory of another user accepted")
	}
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); err != ErrLocked {
		t.Fatalf("second lock: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = again.Close()
}
