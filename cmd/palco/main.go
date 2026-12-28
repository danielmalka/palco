// Command palco is the Palco terminal.
package main

import (
	"fmt"
	"os"

	"github.com/danielmalka/palco/internal/session"
	"github.com/danielmalka/palco/internal/terminal"
	"github.com/danielmalka/palco/internal/terminal/cvtterm"
)

func main() {
	// daemon is internal: the screen starts it.
	if len(os.Args) != 2 || os.Args[1] != "daemon" {
		fmt.Fprintln(os.Stderr, "palco: there is no screen yet")
		os.Exit(2)
	}
	session.Emulators = map[string]func(terminal.Size) terminal.Emulator{"cvt": cvtterm.New}
	if err := session.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "palco: %v\n", err)
		os.Exit(1)
	}
}
