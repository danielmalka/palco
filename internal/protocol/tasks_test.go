package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

// What a version before this one sends or reads keeps its shape: the fields of
// the tasks are left out when empty.
func TestTaskFieldsAreOptional(t *testing.T) {
	data, err := json.Marshal(Msg{Type: TypeSessions, Sessions: []SessionInfo{{ID: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"done", "total", "tasks", "thread", "change"} {
		if strings.Contains(string(data), `"`+field+`"`) {
			t.Errorf("%s in %s", field, data)
		}
	}
}
