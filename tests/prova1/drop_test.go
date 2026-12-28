package prova1

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// proxy stands on the socket path between the window and the background
// process: it records what the window says and can cut the connection.
type proxy struct {
	mu    sync.Mutex
	down  bool
	conns []net.Conn
	said  []protocol.Msg
}

func (x *proxy) cut(down bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.down = down
	if down {
		for _, c := range x.conns {
			_ = c.Close()
		}
		x.conns = nil
	}
}

// startProxy starts the background process, which a window cannot do behind a
// proxy, and takes its socket's place.
func (p *proof) startProxy() *proxy {
	p.Helper()
	daemon := exec.Command(palcoBin, "daemon")
	daemon.Env = []string{"HOME=" + p.home}
	if err := daemon.Start(); err != nil {
		p.Fatal(err)
	}
	go func() { _ = daemon.Wait() }()
	// This connection keeps the process until the window takes over.
	var holder *protocol.Conn
	if !p.until("the background process", "Palco", func() bool {
		var err error
		holder, _, err = p.dial()
		return err == nil
	}) {
		p.FailNow()
	}
	socket := p.path(".palco/palco.sock")
	if err := os.Rename(socket, socket+".real"); err != nil {
		p.Fatal(err)
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		p.Fatal(err)
	}
	x := &proxy{}
	p.Cleanup(func() {
		_ = l.Close()
		x.cut(true)
		_ = holder.Close()
		if err := os.Rename(socket+".real", socket); err != nil {
			p.Error(err)
		}
	})
	go func() {
		for {
			front, err := l.Accept()
			if err != nil {
				return
			}
			x.forward(front, socket+".real")
		}
	}()
	return x
}

func (x *proxy) forward(front net.Conn, socket string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	back, err := net.Dial("unix", socket)
	if x.down || err != nil {
		_ = front.Close()
		if err == nil {
			_ = back.Close()
		}
		return
	}
	x.conns = append(x.conns, front, back)
	go func() {
		_, _ = io.Copy(front, back)
		_ = front.Close()
	}()
	go func() {
		lines := bufio.NewScanner(front)
		lines.Buffer(nil, protocol.MaxMessage)
		for lines.Scan() {
			var m protocol.Msg
			_ = json.Unmarshal(lines.Bytes(), &m)
			x.mu.Lock()
			x.said = append(x.said, m)
			x.mu.Unlock()
			_, _ = back.Write(append(lines.Bytes(), '\n'))
		}
		_ = back.Close()
	}()
}

// Only the connection drops, with the window alive: it says so and comes back
// by itself to the same session, with all that was written meanwhile.
func TestReconectarConexaoCai(t *testing.T) {
	eachLib(t, "Reconectar (queda da conexão)", func(p *proof) {
		const n = 300
		gate, done := p.path("gate"), p.path("done")
		x := p.startProxy()
		w := p.start("-modes", "WAITING\r\n", "-gate", gate, "-work", strconv.Itoa(n), "-done", done)
		w.see("WAITING")
		warned := func() bool {
			return strings.Contains(area(w.frame().Lines, 0, w.rows-1, w.cols, 1).text(), "sem conexão")
		}
		x.cut(true)
		if !p.until("the warning of the dropped connection", "Palco", warned) {
			p.FailNow()
		}
		p.write("gate", "")
		if !p.until("the work with no connection", "biblioteca ou Palco", exists(done)) || !warned() {
			p.FailNow()
		}
		x.cut(false)
		p.until("the warning to go", "Palco", func() bool { return !warned() })
		w.expect("the end of the work", func(g grid) bool { return slices.Equal(numbers(g), run(n-23, n)) })
		w.everyLine(n)

		x.mu.Lock()
		defer x.mu.Unlock()
		var opens int
		var shown []string
		for _, m := range x.said {
			switch m.Type {
			case protocol.TypeOpen:
				opens++
			case protocol.TypeShow:
				shown = append(shown, m.ID)
			}
		}
		if opens != 1 || len(shown) < 2 || shown[0] == "" || len(slices.Compact(slices.Clone(shown))) != 1 {
			p.bad("Palco", "%d opens, shown %v", opens, shown)
		}
	})
}
