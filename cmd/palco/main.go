// Command palco is the Palco terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
	"github.com/danielmalka/palco/internal/terminal/tuiosvt"
	"github.com/danielmalka/palco/internal/ui"
)

const usage = `uso:
  palco [--emulator cvt|tuiosvt] -- <comando> [args]   abre uma sessão
  palco [--session <id>]                               volta a uma sessão viva
dentro: ctrl+] q sai, ctrl+] x encerra a sessão, ctrl+] ctrl+] envia ctrl+]`

func main() {
	session.Emulators = map[string]func(terminal.Size) terminal.Emulator{"cvt": cvtterm.New, "tuiosvt": tuiosvt.New}
	// daemon is internal: the screen starts it.
	var err error
	if len(os.Args) == 2 && os.Args[1] == "daemon" {
		// Keeps the collector's headroom within the 100 MB per session of ADR-001.
		if os.Getenv("GOGC") == "" {
			debug.SetGCPercent(40)
		}
		err = session.Run()
	} else {
		err = screen(os.Args[1:], os.Stdout)
	}
	if err != nil {
		// The text may echo arguments.
		fmt.Fprintf(os.Stderr, "palco: %s\n", ui.Clean(err.Error()))
		os.Exit(1)
	}
}

// screen reads the command line and shows a session. Whatever can fail without
// the background process fails before connecting to it.
func screen(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("palco", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	emulator := flags.String("emulator", "cvt", "")
	id := flags.String("session", "", "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		_, err = fmt.Fprintln(out, usage)
		return err
	} else if err != nil {
		return fmt.Errorf("opção inválida: %w", err)
	}
	argv := flags.Args()
	dash := len(args) > len(argv) && args[len(args)-len(argv)-1] == "--"
	switch {
	case !dash && len(argv) > 0:
		return fmt.Errorf("use -- antes do comando: %s", argv[0])
	case dash && (len(argv) == 0 || argv[0] == ""):
		return errors.New("falta o comando depois de --")
	case dash && *id != "":
		return errors.New("--session não abre comando")
	}
	if _, ok := session.Emulators[*emulator]; !ok {
		return fmt.Errorf("emulador não registrado: %s", *emulator)
	}

	cfg := ui.Config{Connect: connect}
	if dash {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		cfg.Program = argv[0]
		cfg.Open = &protocol.Msg{
			Type: protocol.TypeOpen, Argv: argv, Dir: dir, Env: os.Environ(), Emulator: *emulator,
		}
	}
	conn, sessions, err := connect()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	cfg.Conn = conn

	if !dash {
		s, err := pick(sessions, *id, out)
		if err != nil || s.ID == "" {
			return err
		}
		cfg.ID, cfg.Program = s.ID, s.Program
	}
	cfg.Hangup = platform.Hangup()
	farewell, err := ui.Run(cfg)
	if farewell != "" {
		_, _ = fmt.Fprintln(out, "palco: "+farewell)
	}
	return err
}

// pick chooses the session asked for, or the only one. With none or several it
// says so and returns none.
func pick(sessions []protocol.SessionInfo, id string, out io.Writer) (protocol.SessionInfo, error) {
	var none protocol.SessionInfo
	if id != "" {
		i := slices.IndexFunc(sessions, func(s protocol.SessionInfo) bool { return s.ID == id })
		if i < 0 {
			return none, fmt.Errorf("sessão desconhecida: %s", id)
		}
		return sessions[i], nil
	}
	switch len(sessions) {
	case 0:
		_, err := fmt.Fprintln(out, "palco: nenhuma sessão viva")
		return none, err
	case 1:
		return sessions[0], nil
	}
	list := "palco: várias sessões; escolha com palco --session <id>\n"
	for _, s := range sessions {
		list += ui.Clean(s.ID) + "  " + ui.Clean(s.Program) + "\n"
	}
	_, err := io.WriteString(out, list)
	return none, err
}

func connect() (ui.Link, []protocol.SessionInfo, error) {
	conn, sessions, err := session.Connect()
	if err != nil {
		return nil, nil, err
	}
	return conn, sessions, nil
}
