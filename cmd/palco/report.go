package main

import (
	"io"
	"os"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
	"github.com/danielmalka/palco/internal/session"
)

// maxHook is far above what a task tool is given.
const maxHook = 1 << 20

// hook is the hook Palco gives to Claude Code, for its task tools and the start
// of a conversation: it tells the background process what changed. It says nothing and never fails,
// so that Claude Code goes on the same without it.
func hook(in io.Reader) (code int) {
	defer func() { _ = recover() }() // a panic would exit 2, which Claude is told of
	input, err := io.ReadAll(io.LimitReader(in, maxHook))
	// The rest is taken, so that the writer is not left with a broken pipe.
	_, _ = io.Copy(io.Discard, in)
	id := os.Getenv(provider.SessionEnv)
	c, ok := provider.ParseTaskHook(input)
	if err != nil || !ok || id == "" {
		return 0
	}
	_ = session.Report(protocol.Msg{ID: id, Thread: c.Session, Change: &protocol.TaskChange{
		ID: c.ID, Title: c.Title, Status: c.Status, Created: c.Created, Source: c.Source,
	}})
	return 0
}
