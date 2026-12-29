package main

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
	"github.com/danielmalka/palco/internal/session"
)

// ownerLimit is how long the owner's statusline may take.
var ownerLimit = 5 * time.Second

// statusline is the statusline Palco gives to Claude Code: it tells the
// background process what came in, then runs the owner's statusline with the
// same input, whose output and exit code are this one's. It writes no file; the
// background process keeps the name of the session as its title in the history.
// Palco's own failures are silent, so as not to spoil the line.
func statusline(args []string, in io.Reader, out, errOut io.Writer) int {
	input, err := io.ReadAll(in)
	if err != nil {
		return 0
	}
	status, ok := provider.ParseStatus(input)
	if id := os.Getenv(provider.SessionEnv); ok && id != "" {
		// Without the background process the card only lacks the data.
		// The conversation goes also before its first answer: a change of it, as by
		// /clear, is what drops the one kept.
		_ = session.Report(protocol.Msg{ID: id, Model: status.Model, Topic: status.Topic, Thread: status.Session,
			Used: status.Used, Window: status.Window, Percent: status.Percent})
	}
	var sources []string
	if len(args) > 0 {
		if list, found := strings.CutPrefix(args[0], "--sources="); found {
			sources = provider.Sources(list)
		}
	}
	dir := status.ProjectDir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	owner := provider.OwnerStatusline(dir, sources, os.Getenv, platform.Owned)
	command, _ := owner["command"].(string)
	// The second test stops a settings file that names this very command.
	if command == "" || os.Getenv("PALCO_CHAINED") != "" {
		return 0
	}
	if err := os.Setenv("PALCO_CHAINED", "1"); err != nil {
		return 0
	}
	code, _ := platform.RunShell(command, input, out, errOut, ownerLimit)
	return code
}
