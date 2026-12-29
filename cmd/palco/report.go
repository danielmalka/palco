package main

import (
	"io"
	"os"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
	"github.com/danielmalka/palco/internal/session"
)

const (
	// maxHook is above what a tool is given and gives back, such as a file
	// written whole.
	maxHook = 8 << 20
	// maxTranscript is how much of the end of a transcript is read.
	maxTranscript = 256 << 10
)

// hook is the hook Palco gives to Claude Code, for what it asks to be approved,
// the tools that ran, its task tools and the start of a conversation: it tells
// the background process. It says nothing and never fails, so that Claude Code
// goes on the same without it: whatever a PermissionRequest hook prints could
// answer the question.
func hook(in io.Reader) (code int) {
	defer func() { _ = recover() }() // a panic would exit 2, which Claude is told of
	input, err := io.ReadAll(io.LimitReader(in, maxHook))
	// The rest is taken, so that the writer is not left with a broken pipe.
	_, _ = io.Copy(io.Discard, in)
	id := os.Getenv(provider.SessionEnv)
	if err != nil || id == "" {
		return 0
	}
	if r, ok := provider.ParseRequestHook(input); ok {
		if r.Summary == "" && r.Transcript != "" {
			r.Summary = lastSaid(r.Transcript)
			r.Said = r.Summary != ""
		}
		request := session.Asked(r)
		_ = session.Report(protocol.Msg{Type: protocol.TypeAsked, ID: id, Request: &request})
		return 0
	}
	if key, ok := provider.ParseAnsweredHook(input); ok {
		_ = session.Report(protocol.Msg{Type: protocol.TypeAsked, ID: id, Answered: key})
	}
	c, ok := provider.ParseTaskHook(input)
	if !ok {
		return 0
	}
	_ = session.Report(protocol.Msg{ID: id, Thread: c.Session, Change: &protocol.TaskChange{
		ID: c.ID, Title: c.Title, Status: c.Status, Created: c.Created, Source: c.Source,
	}})
	return 0
}

// lastSaid reads the last phrase of the agent in the end of a transcript, empty
// when it cannot.
func lastSaid(path string) string {
	f, err := platform.OpenOwned(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return ""
	}
	if _, err := f.Seek(max(0, size-maxTranscript), io.SeekStart); err != nil {
		return ""
	}
	tail, err := io.ReadAll(io.LimitReader(f, maxTranscript))
	if err != nil {
		return ""
	}
	return provider.LastSaid(tail)
}
