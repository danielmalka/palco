package platform

import (
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func short(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestCheckPeer(t *testing.T) {
	sock := filepath.Join(short(t), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	nc, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = nc.Close() }()
	if err := CheckPeer(nc, os.Getuid()); err != nil {
		t.Error(err)
	}
	if err := CheckPeer(nc, os.Getuid()+1); err == nil {
		t.Error("another user accepted")
	}
}

func TestPrepareDirRefusesPlantedContent(t *testing.T) {
	for _, name := range []string{"palco.lock", "palco.sock", "other"} {
		home := short(t)
		dir, victim := filepath.Join(home, ".palco"), filepath.Join(home, "victim")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		if err := PrepareDir(dir); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: link accepted: %v", name, err)
		}
		if name == "palco.lock" {
			if f, err := Lock(filepath.Join(dir, name)); err == nil {
				_ = f.Close()
				t.Error("lock followed a link")
			}
			if _, err := os.Lstat(victim); err == nil {
				t.Error("the target of the link was created")
			}
		}
	}
	info, err := os.Lstat("/")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 && owned("/", info) == nil {
		t.Error("content of another user accepted")
	}
}

// The detached process keeps none of the caller's environment but what it needs.
func TestStartDetachedKeepsNoSecrets(t *testing.T) {
	t.Setenv("PALCO_TOKEN", "secret")
	t.Setenv("GOGC", "55")
	t.Setenv("LANG", "pt_BR.UTF-8")
	out := filepath.Join(short(t), "env")
	report, err := StartDetached("/bin/sh", "-c", `env > "$0.tmp"; mv "$0.tmp" "$0"; echo done >&2`, out)
	if err != nil || report != "done" {
		t.Fatalf("report %q, %v", report, err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	env := string(data)
	if strings.Contains(env, "secret") {
		t.Error("the caller's environment was inherited")
	}
	for _, want := range []string{"HOME=" + os.Getenv("HOME"), "GOGC=55", "LANG=pt_BR.UTF-8"} {
		if !strings.Contains(env, want) {
			t.Errorf("%s missing", want)
		}
	}
}

// Creating a file of another user takes root, so the expected owner of one
// entry is changed instead.
func TestPrepareDirRefusesContentOfAnotherUser(t *testing.T) {
	dir := filepath.Join(short(t), ".palco")
	if err := PrepareDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "planted"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	real := ownerUID
	t.Cleanup(func() { ownerUID = real })
	ownerUID = func(info fs.FileInfo) int {
		if info.Name() == "planted" {
			return os.Getuid() + 1
		}
		return real(info)
	}
	if err := PrepareDir(dir); err == nil || !strings.Contains(err.Error(), "planted belongs to another user") {
		t.Errorf("got %v", err)
	}
}
