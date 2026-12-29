package ui

import (
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/terminal"
)

// frame is one line of text from the process.
func (m *model) frameOf(id, text string) {
	m.from(protocol.Msg{Type: protocol.TypeFrame, ID: id, Frame: &terminal.Frame{Lines: []string{text}}})
}

// The process does not send again the frame of a pane that stayed as it was, so
// one that comes for a session not in front is kept for it.
func TestFrameOfAnotherCardIsKept(t *testing.T) {
	m, _ := shown(t)
	m.list([]protocol.SessionInfo{{ID: "S", Program: "sh"}, {ID: "T", Program: "sh", Started: 1}})
	m.frameOf("T", "LATER")
	if strings.Contains(m.View().Content, "LATER") {
		t.Fatal("drawn over the one in front")
	}
	m.visit("T")
	if !strings.Contains(m.View().Content, "LATER") {
		t.Errorf("no frame: %q", m.View().Content)
	}
}
