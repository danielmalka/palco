package provider

import "encoding/json"

// TaskChange is what the hooks of Palco in Claude Code tell about its tasks.
type TaskChange struct {
	Session string // of Claude Code
	// ID is empty when the change cannot be matched to a task.
	ID, Title string
	Status    string // pending, in_progress, completed or deleted; may be empty
	Created   bool
	// Source is how the conversation started; then nothing else is told.
	Source string
}

// ParseTaskHook reads the input of a PostToolUse or SessionStart hook. ok is
// false when it tells no change. The identifier of a new task is the one of the documented
// output, task.id; nothing is matched by order or by text.
func ParseTaskHook(input []byte) (c TaskChange, ok bool) {
	var in struct {
		Session string `json:"session_id"`
		Event   string `json:"hook_event_name"`
		Source  string `json:"source"`
		Tool    string `json:"tool_name"`
		Input   struct {
			ID      string `json:"taskId"`
			Subject string `json:"subject"`
			Status  string `json:"status"`
		} `json:"tool_input"`
		Response json.RawMessage `json:"tool_response"`
	}
	if !json.Valid(input) {
		return c, false
	}
	// A field of another type is left out, and the others are still read.
	_ = json.Unmarshal(input, &in)
	var out struct {
		Task struct {
			ID      string `json:"id"`
			Subject string `json:"subject"`
		} `json:"task"`
		Success *bool `json:"success"`
	}
	_ = json.Unmarshal(in.Response, &out)
	c.Session = in.Session
	// A tool that failed or was denied changed no task.
	if in.Event == "PostToolUseFailure" || in.Event == "PermissionDenied" {
		return c, false
	}
	if in.Event == "SessionStart" {
		c.Source = in.Source
		return c, c.Source != "" && c.Session != ""
	}
	switch in.Tool {
	case "TaskCreate":
		c.Created, c.ID, c.Title = true, out.Task.ID, out.Task.Subject
		if c.Title == "" {
			c.Title = in.Input.Subject
		}
		return c, true
	case "TaskUpdate":
		c.ID, c.Title, c.Status = in.Input.ID, in.Input.Subject, in.Input.Status
		refused := out.Success != nil && !*out.Success
		return c, !refused && (c.Status != "" || c.Title != "")
	}
	return c, false
}
