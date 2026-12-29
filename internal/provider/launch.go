package provider

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
)

// SessionEnv names the session to what runs inside it.
const SessionEnv = "PALCO_SESSION"

// maxPadding is the widest indent of a statusline that is repeated.
const maxPadding = 32

// LaunchOptions is what Palco adds to a session it opens.
type LaunchOptions struct {
	Self      string // the palco binary the CLI calls back
	SessionID string
	Dir       string // where the session starts
	Extras    bool   // whether the owner lets Palco add options
	Tasks     bool   // whether to turn the task tool on, with Extras
	// Owned reports whether paths are of the user, a system call.
	Owned func(paths ...string) bool
}

// Getenv reads an environment as a program sees it: the last value wins.
func Getenv(env []string) func(string) string {
	return func(name string) string {
		for _, e := range slices.Backward(env) {
			if value, ok := strings.CutPrefix(e, name+"="); ok {
				return value
			}
		}
		return ""
	}
}

// Launch is the command line and the environment a session of a kind starts
// with. Claude Code and Codex get something added, for this session alone. A
// command line of Claude Code that already says what settings to use is left as
// it is; in Codex, each option of the owner wins over Palco's.
func Launch(k Kind, argv, env []string, o LaunchOptions) ([]string, []string) {
	if !o.Extras || len(argv) == 0 {
		return argv, env
	}
	switch {
	case k == Codex:
		return launchCodex(argv, o), env
	case k != Claude || o.Self == "" || o.Owned == nil:
		return argv, env
	}
	getenv := Getenv(env)
	// The customizations of the owner are off: nothing of his is to be run.
	if getenv("CLAUDE_CODE_SAFE_MODE") != "" || getenv("CLAUDE_CODE_SIMPLE") != "" {
		return argv, env
	}
	var sources []string // nil is every source
	for i := 1; i < len(argv) && argv[i] != "--"; i++ {
		name, value, joined := strings.Cut(argv[i], "=")
		switch name {
		case "--settings", "--bare", "--safe-mode", "--restricted":
			return argv, env
		case "--setting-sources":
			if !joined && i+1 < len(argv) {
				value = argv[i+1]
			}
			sources = Sources(value)
		}
	}
	self := "'" + strings.ReplaceAll(o.Self, "'", `'\''`) + "'"
	command := self + " statusline"
	if sources != nil {
		command += " --sources=" + strings.Join(sources, ",")
	}
	line := map[string]any{"type": "command", "command": command}
	// How the owner's line looks and how often it runs stay as he set them.
	owner := OwnerStatusline(o.Dir, sources, getenv, o.Owned)
	// A project's file may say anything: only values in range are repeated.
	if n, ok := owner["padding"].(float64); ok && n >= 0 && n <= maxPadding && n == math.Trunc(n) {
		line["padding"] = n
	}
	if n, ok := owner["refreshInterval"].(float64); ok && n >= 1 && !math.IsInf(n, 0) {
		line["refreshInterval"] = n
	}
	if hide, ok := owner["hideVimModeIndicator"].(bool); ok {
		line["hideVimModeIndicator"] = hide
	}
	added := map[string]any{"statusLine": line}
	// Claude Code adds these to the hooks of the owner, which keep running. The
	// hook prints nothing: it adds no context and answers no question.
	run := []any{map[string]any{"type": "command", "command": self + " hook", "timeout": 5}}
	hooks := map[string]any{}
	if o.Tasks {
		// SessionStart tells a conversation after /clear, which keeps the tasks,
		// from one that does not.
		hooks["PostToolUse"] = []any{map[string]any{"matcher": "TaskCreate|TaskUpdate", "hooks": run}}
		hooks["SessionStart"] = []any{map[string]any{"hooks": run}}
	}
	if !skipsPermissions(argv) {
		hooks[approvalEvent] = []any{map[string]any{"hooks": run}}
		// Every tool that ran, failed or was denied: its request is answered.
		for _, event := range answeredEvents {
			hooks[event] = []any{map[string]any{"hooks": run}}
		}
	}
	if len(hooks) > 0 {
		added["hooks"] = hooks
	}
	settings, err := json.Marshal(added)
	if err != nil {
		return argv, env
	}
	// Right after the program, where no "--" or list of values takes it.
	argv = append([]string{argv[0], "--settings", string(settings)}, argv[1:]...)
	env = slices.DeleteFunc(slices.Clone(env), func(e string) bool { return strings.HasPrefix(e, SessionEnv+"=") })
	env = append(env, SessionEnv+"="+o.SessionID)
	// What the owner set for it stays.
	if o.Tasks && getenv(todoEnv) == "" {
		env = append(env, todoEnv+"=1")
	}
	return argv, env
}

const todoEnv = "CLAUDE_CODE_ENABLE_TODO_TOOLS"

// Sources reads a list of setting sources of Claude Code. The result is never
// nil: a list with none known allows none.
func Sources(list string) []string {
	sources := []string{}
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s == "user" || s == "project" || s == "local" {
			sources = append(sources, s)
		}
	}
	return sources
}
