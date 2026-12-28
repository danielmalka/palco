package cvtterm

import (
	"bytes"
	"cmp"
	"io"
	"strings"

	"charm.land/cvt"
	"tuios.dev/progstatus"

	"github.com/danielmalka/palco/internal/terminal"
)

// status keeps the reports of the program, OSC 7501. They are output of a
// program, so not trusted: the store bounds how many records there are, and of
// the free texts only the start of a blocked record's message is kept.
const maxNote = 512 // bytes of a blocked record's message

type status struct {
	records progstatus.Store
	last    terminal.Status
	stale   bool // records changed since last was computed
}

func (s *status) watch(vt *cvt.Emulator) {
	vt.RegisterOscHandler(progstatus.Command, func(data []byte) bool {
		_, body, _ := bytes.Cut(data, []byte{';'})
		if progstatus.IsQuery(body) {
			// A program may only report after this reply.
			_, _ = io.WriteString(vt.InputPipe(), progstatus.QueryReply+"\x1b\\")
		} else if r, ok := progstatus.Parse(body, progstatus.SequenceLen(len(data), false)); ok {
			r.Title = ""
			if r.State != progstatus.Blocked {
				r.Msg = ""
			} else if len(r.Msg) > maxNote {
				r.Msg = strings.Clone(strings.ToValidUTF8(r.Msg[:maxNote], ""))
			}
			s.stale = s.records.Apply(r, 0) || s.stale
		}
		return true
	})
	// A shell that marks its prompt has the foreground again: the programs that
	// said they were working, blocked or idle are gone. done and error stay.
	vt.RegisterOscHandler(133, func(data []byte) bool {
		_, body, _ := bytes.Cut(data, []byte{';'})
		if kind, _, _ := bytes.Cut(body, []byte{';'}); string(kind) == "A" {
			s.stale = s.records.DropTransient() || s.stale
		}
		return false
	})
	// A full reset removes every record.
	vt.RegisterEscHandler('c', func() bool {
		s.stale = s.records.Reset() || s.stale
		return false // cvt's own reset still runs
	})
}

// current is blocked when any record is, and otherwise the state of the root
// record: a record with an id, such as a background task, says nothing of the
// program itself.
func (s *status) current() terminal.Status {
	if !s.stale {
		return s.last
	}
	var next terminal.Status
	blocked := false
	for _, r := range s.records.Records() {
		if r.IsRoot() {
			next.State = string(r.State)
		}
		blocked = blocked || r.State == progstatus.Blocked
		// The root comes first, so its message wins.
		next.Note = cmp.Or(next.Note, r.Msg)
		next.Busy = next.Busy || r.State == progstatus.Blocked || r.State == progstatus.Working
	}
	if blocked {
		next.State = string(progstatus.Blocked)
	}
	s.last, s.stale = next, false
	return next
}

func (e *emulator) Status() terminal.Status { return e.status.current() }
