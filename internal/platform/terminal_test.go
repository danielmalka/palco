//go:build linux

package platform

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A program must get the terminal of its own master, never another one, however
// the stacks move while it is started. Once creack/pty opened /dev/pts/0, the
// terminal of somebody else (see open.go). This goes through Start only, so it
// holds whatever opens the terminal underneath.
func TestStartGivesEachProgramItsOwnTerminal(t *testing.T) {
	// Holds a number, so that a wrong one is never right by chance.
	master, tty, err := OpenPTY()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = master.Close(), tty.Close() }()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC() // a collection may move a stack by shrinking it
			}
		}
	}()

	var failed atomic.Bool
	var total atomic.Int64
	var wg sync.WaitGroup
	end := time.Now().Add(startPressure)
	for range startWorkers {
		wg.Go(func() {
			for !failed.Load() && time.Now().Before(end) {
				deep(startDepth, func() {}) // grow the stack, then leave it mostly unused
				if err := startOne(); err != nil {
					failed.Store(true)
					t.Error(err)
				}
				total.Add(1)
			}
		})
	}
	wg.Wait()
	t.Logf("%d programs started", total.Load())
}

const (
	startPressure = 3 * time.Second
	startWorkers  = 8
	startDepth    = 400
)

// startOne starts a program and compares its terminal with its master.
func startOne() error {
	p, err := Start([]string{"/bin/sleep", "100"}, "/", nil, 80, 24)
	if err != nil {
		return err
	}
	defer func() {
		p.Kill()
		p.Wait()
		_ = p.Close()
	}()
	conn, err := p.tty.SyscallConn()
	if err != nil {
		return err
	}
	var n int
	var failed error
	if err := conn.Control(func(fd uintptr) { n, failed = unix.IoctlGetInt(int(fd), unix.TIOCGPTN) }); err != nil {
		return err
	}
	if failed != nil {
		return failed
	}
	// Read from outside, so that nothing is written on a wrong terminal.
	got, err := os.Readlink("/proc/" + strconv.Itoa(p.cmd.Process.Pid) + "/fd/0")
	if err != nil {
		return err
	}
	if want := "/dev/pts/" + strconv.Itoa(n); got != want {
		return fmt.Errorf("the program of master %s got the terminal %s: see open.go", want, got)
	}
	return nil
}
