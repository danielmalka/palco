package session

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/danielmalka/palco/internal/protocol"
)

// events reads lists until one has the wanted texts, in order.
func (c *screen) events(wanted ...string) []protocol.Event {
	c.t.Helper()
	for {
		m := c.recv()
		if m.Type != protocol.TypeSessions {
			continue // such as the frames and the exit
		}
		got := m.Activity
		var whats []string
		for _, e := range got {
			whats = append(whats, e.What)
		}
		if strings.Join(whats, ",") == strings.Join(wanted, ",") {
			return got
		}
	}
}

// What happens with no window is told to the next one, with the note of a
// blocked program in the list only, cleaned and short.
func TestActivityAndNote(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	msg := base64.StdEncoding.EncodeToString([]byte("secret-note  \u202e " + strings.Repeat("n", 1000)))
	id := c.claude(home, `wait_for go; printf '\033]7501;state=working\033\\'; sleep 0.1
printf '\033]7501;state=blocked:msg=`+msg+`\033\\'; sleep 0.1
printf '\033]7501;state=working:msg=`+msg+`\033\\'; sleep 0.1
printf '\033]7501;state=done\033\\'; sleep 0.1
: > finished; wait_for two; printf '\033]7501;state=blocked:msg=`+msg+`\033\\'; : > blocked
wait_for quit; exit 0`)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	step(t, home, "go")
	waitFor(t, "the program", exists(home+"/finished"))

	c = connect(t)
	events := c.events("começou", "precisa de você", "terminou")
	for _, e := range events {
		if e.ID != id || e.Kind != "claude" || e.Project == "" || e.At == 0 {
			t.Errorf("event %+v", e)
		}
	}
	step(t, home, "two")
	var note string
	c.state(id, func(s protocol.SessionInfo) bool { note = s.Note; return s.State == "blocked" })
	if !strings.HasPrefix(note, "secret-note  ? nnn") || len(note) > maxNote {
		t.Errorf("note %q", note)
	}
	step(t, home, "quit")
	for _, e := range c.events("começou", "precisa de você", "terminou", "precisa de você", "saiu") {
		if strings.Contains(e.Project+e.What, "secret") {
			t.Errorf("the note went to the activity: %+v", e)
		}
	}
}

func TestActivityIsBounded(t *testing.T) {
	srv := &server{}
	s := &session{id: "s", program: "codex", dir: "/w/" + strings.Repeat("d", 5000)}
	for range 120 {
		srv.record(s, "começou")
	}
	if len(srv.activity) != maxActivity || len(srv.activity[0].Project) > maxProgram {
		t.Errorf("%d events", len(srv.activity))
	}
}

// What the statusline reports updates the list and is not something that happened.
func TestReportIsNoActivity(t *testing.T) {
	home := newHome(t)
	spawn(t)
	waitSocket(t, home)
	c := connect(t)
	id := c.claude(home, `printf '\033]7501;state=working\033\\'`)
	c.events("começou")
	tell(t, protocol.Msg{ID: id, Model: "Sonnet", Topic: "told"})
	for {
		m := c.until(protocol.TypeSessions)
		if len(m.Sessions) == 1 && m.Sessions[0].Topic == "told" {
			if len(m.Activity) != 1 {
				t.Errorf("activity %+v", m.Activity)
			}
			return
		}
	}
}
