// This test binary, built with "go test -c" and run with FAKECLI=1, imitates an interactive CLI for the tests of Palco: it paints,
// prints numbered lines, redraws on resize, asks for the cursor position and
// records what it receives. It is a test file
// because it takes signals, which production code may only do in the platform
// package. It never touches the network or a configuration.
package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

func TestMain(m *testing.M) {
	if os.Getenv("FAKECLI") != "1" {
		os.Exit(m.Run())
	}
	run()
}

func run() {
	var (
		paint = flag.String("paint", "", "file written to the terminal as it is")
		modes = flag.String("modes", "", "written first, to turn terminal modes on")
		lines = flag.Int("lines", 0, "numbered lines of history")
		width = flag.Int("width", 0, "width of each numbered line")
		tui   = flag.Bool("tui", false, "full screen that is redrawn on every resize")
		echo  = flag.String("echo", "", "show what arrives: text or hex")
		log   = flag.String("log", "", "file that receives every byte read")
		pid   = flag.String("pid", "", "file that receives the process id")
		gate  = flag.String("gate", "", "wait for this file before the work")
		work  = flag.Int("work", 0, "numbered lines written after the gate")
		ask   = flag.String("ask", "", "after the work, file for the cursor position reply")
		done  = flag.String("done", "", "file created after everything")
		steps = flag.String("replay", "", "file whose lines are written, one for each Enter received")
	)
	flag.String("settings", "", "given by palco to a program named claude; ignored")
	flag.Func("c", "given by palco to a program named codex; ignored", func(string) error { return nil })
	flag.Parse()
	if _, err := term.MakeRaw(os.Stdin.Fd()); err != nil {
		fail(err)
	}
	if *pid != "" {
		save(*pid, strconv.Itoa(os.Getpid()))
	}
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)

	input := make(chan []byte, 64)
	var sink *os.File
	if *log != "" {
		f, err := os.OpenFile(*log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			fail(err)
		}
		sink = f
	}
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				if sink != nil {
					_, _ = sink.Write(buf[:n])
				}
				input <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				os.Exit(0)
			}
		}
	}()

	out(*modes)
	if *paint != "" {
		data, err := os.ReadFile(*paint)
		if err != nil {
			fail(err)
		}
		out(string(data))
	}
	numbered(1, *lines, *width)
	if *tui {
		redraw()
	}
	if *gate != "" {
		for {
			if _, err := os.Stat(*gate); err == nil {
				break
			}
			time.Sleep(5 * time.Millisecond) // a poll, the fake has nothing else to do
		}
		numbered(1, *work, *width)
		if *ask != "" {
			out("\x1b[6n")
			var reply []byte
			for !strings.HasSuffix(string(reply), "R") {
				reply = append(reply, <-input...)
			}
			save(*ask, string(reply))
		}
	}
	if *done != "" {
		save(*done, "done")
	}

	var typed []byte
	var replay []string
	if *steps != "" {
		data, err := os.ReadFile(*steps)
		if err != nil {
			fail(err)
		}
		replay = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	for {
		select {
		case <-resized:
			if *tui {
				redraw()
			}
		case data := <-input:
			for range strings.Count(string(data), "\r") {
				if len(replay) > 0 {
					out(replay[0])
					replay = replay[1:]
				}
			}
			switch *echo {
			case "hex":
				out(hex.EncodeToString(data) + " ")
			case "text":
				for _, c := range data {
					switch c {
					case 0x7f:
						_, n := utf8.DecodeLastRune(typed)
						typed = typed[:len(typed)-n]
					default:
						typed = append(typed, c)
					}
				}
				out("\r\x1b[K" + string(typed))
			}
		}
	}
}

func out(s string) { _, _ = os.Stdout.WriteString(s) }

// numbered writes the lines "line NNNNN", padded with dots to width.
func numbered(from, to, width int) {
	var b strings.Builder
	for i := from; i <= to; i++ {
		s := fmt.Sprintf("line %05d", i)
		if width > len(s) {
			s += strings.Repeat(".", width-len(s))
		}
		b.WriteString(s + "\r\n")
	}
	out(b.String())
}

// redraw fills the alternate screen with what depends on the size only.
func redraw() {
	cols, rows, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		fail(err)
	}
	s := "\x1b[?1049h\x1b[2J\x1b[H" + fmt.Sprintf("SIZE %03dx%03d ", cols, rows) + strings.Repeat("=", cols-13)
	for y := 2; y < rows; y++ {
		s += fmt.Sprintf("\x1b[%d;1H|row %03d\x1b[%d;%dH|", y, y, y, cols)
	}
	s += fmt.Sprintf("\x1b[%d;1H", rows) + "END " + strings.Repeat("-", cols-4) + "\x1b[3;12H"
	out(s)
}

func save(path, data string) {
	// Whole or not at all, as the test reads it while it is written.
	if err := os.WriteFile(path+".tmp", []byte(data), 0o600); err != nil {
		fail(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "fakecli:", err)
	os.Exit(2)
}
