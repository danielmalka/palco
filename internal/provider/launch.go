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
	// Owned reports whether paths are of the user, a system call.
	Owned func(paths ...string) bool
}

// Launch is the command line and the environment a session of a kind starts
// with. Only Claude Code gets something added, for this session alone: a
// statusline that is palco's, which calls the owner's one. A command line that
// already says what settings to use is left as it is.
func Launch(k Kind, argv, env []string, o LaunchOptions) ([]string, []string) {
	if k != Claude || !o.Extras || o.Self == "" || o.Owned == nil || len(argv) == 0 {
		return argv, env
	}
	getenv := func(name string) string {
		for _, e := range slices.Backward(env) {
			if value, ok := strings.CutPrefix(e, name+"="); ok {
				return value
			}
		}
		return ""
	}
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
	command := "'" + strings.ReplaceAll(o.Self, "'", `'\''`) + "' statusline"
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
	settings, err := json.Marshal(map[string]any{"statusLine": line})
	if err != nil {
		return argv, env
	}
	// Right after the program, where no "--" or list of values takes it.
	argv = append([]string{argv[0], "--settings", string(settings)}, argv[1:]...)
	env = slices.DeleteFunc(slices.Clone(env), func(e string) bool { return strings.HasPrefix(e, SessionEnv+"=") })
	return argv, append(env, SessionEnv+"="+o.SessionID)
}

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
