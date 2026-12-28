//go:build linux

package platform

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

//go:noinline
func deep(n int, f func()) byte {
	var pad [64]byte
	pad[n%64] = 1
	if n == 0 {
		f()
		return pad[0]
	}
	return deep(n-1, f) + pad[n%64]
}

// OpenPTY must open the terminal of the master it returns, however close the
// goroutine is to a stack growth.
func TestOpenOwnTerminal(t *testing.T) {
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
	var bad, total atomic.Int64
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for i := 0; i < 20000 && bad.Load() == 0; i++ {
				deep(200, func() {}) // grow the stack, then leave it mostly unused
				for range i%5 + 1 {
					m, s, err := OpenPTY()
					if err != nil {
						t.Error(err)
						return
					}
					total.Add(1)
					want, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
					var st syscall.Stat_t
					if err != nil || syscall.Fstat(int(s.Fd()), &st) != nil {
						t.Error(err)
					} else if int(unix.Minor(st.Rdev)) != want {
						bad.Add(1)
						t.Logf("master %d opened terminal %s", want, s.Name())
					}
					_, _ = m.Close(), s.Close()
				}
			}
		})
	}
	wg.Wait()
	if bad.Load() > 0 {
		t.Fatalf("%d of %d opened the wrong terminal", bad.Load(), total.Load())
	}
}
