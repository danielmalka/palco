// Command palco is the Palco terminal.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/danielmalka/palco/internal/config"
	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
	"github.com/danielmalka/palco/internal/ui"
)

const usage = `uso:
  palco -- <comando> [args]   abre uma sessão
  palco                       volta às sessões vivas
  palco --encerrar-tudo       encerra todas as sessões
dentro: %[1]s %[2]s mostra os atalhos, %[1]s %[3]s sai sem encerrar nada`

func main() {
	session.NewEmulator = cvtterm.New
	// statusline is internal: Claude Code runs it, at every answer.
	if len(os.Args) > 1 && os.Args[1] == "statusline" {
		os.Exit(statusline(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	// hook is internal too: Claude Code runs it.
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		os.Exit(hook(os.Stdin))
	}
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
		fmt.Fprintf(os.Stderr, "palco: %s\n", protocol.Clean(err.Error()))
		os.Exit(1)
	}
}

// screen reads the command line and shows the window. Whatever can fail without
// the background process fails before connecting to it.
func screen(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("palco", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	endEvery := flags.Bool("encerrar-tudo", false, "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		set, _ := config.Load(settingsPath())
		_, err = fmt.Fprintf(out, usage+"\n", set.Prefix, set.Keys["ajuda"], set.Keys["sair"])
		return err
	} else if err != nil {
		return fmt.Errorf("opção inválida: %w", err)
	}
	argv := flags.Args()
	dash := len(args) > len(argv) && args[len(args)-len(argv)-1] == "--"
	switch {
	case *endEvery && (dash || len(argv) > 0):
		return errors.New("--encerrar-tudo não combina com outra opção nem com comando")
	case *endEvery:
		return endAll(out)
	case !dash && len(argv) > 0:
		return fmt.Errorf("use -- antes do comando: %s", argv[0])
	case dash && (len(argv) == 0 || argv[0] == ""):
		return errors.New("falta o comando depois de --")
	}

	cfg := ui.Config{Connect: connect, Env: os.Environ(), Settings: settingsPath()}
	// Only a command needs the folder; without one, a removed folder is no reason
	// to keep the window from the live sessions.
	dir, err := os.Getwd()
	if err != nil && dash {
		return err
	}
	cfg.Dir = dir
	if dash {
		cfg.Open = &protocol.Msg{Type: protocol.TypeOpen, Argv: argv, Dir: dir, Env: cfg.Env}
	}
	conn, reply, err := connect()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	cfg.Conn, cfg.Sessions, cfg.Panes, cfg.Layout = conn, reply.Sessions, reply.Panes, reply.Layout
	cfg.Hangup = platform.Hangup()
	cfg.PickFolder = platform.FolderPicker(cfg.Env)
	farewell, err := ui.Run(cfg)
	if farewell != "" {
		_, _ = fmt.Fprintln(out, "palco: "+farewell)
	}
	return err
}

// settingsPath is ~/.palco/config.toml, empty without a home.
func settingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".palco", "config.toml")
}

// endAll ends every session of the background process and says how many.
func endAll(out io.Writer) error {
	n, err := session.EndAll()
	var said string
	switch {
	case errors.Is(err, session.ErrNotRunning):
		said = "nenhum processo em segundo plano"
	case err != nil:
		return fmt.Errorf("encerrar (%d encerradas): %w", n, err)
	case n == 0:
		said = "nenhuma sessão viva"
	case n == 1:
		said = "1 sessão encerrada"
	default:
		said = fmt.Sprintf("%d sessões encerradas", n)
	}
	_, err = fmt.Fprintln(out, "palco: "+said)
	return err
}

func connect() (ui.Link, protocol.Msg, error) {
	conn, reply, err := session.Connect()
	if err != nil {
		return nil, protocol.Msg{}, err
	}
	return conn, reply, nil
}
