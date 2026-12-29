package provider

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxSettings is the largest settings file Claude Code itself reads.
const maxSettings = 2 << 20

// Status is what Palco takes from what Claude Code gives a statusline.
type Status struct {
	Model, Topic string
	Session      string // the identifier of the conversation
	ProjectDir   string // where Claude Code was started
	// Used and Window are tokens of the context; Window is 0 when not told.
	Used, Window int
	Percent      int // of the context, as Claude Code counts it
}

// ParseStatus reads the input of a statusline. ok is false when it is not one.
func ParseStatus(input []byte) (s Status, ok bool) {
	var in struct {
		Name      string `json:"session_name"`
		Session   string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Workspace struct {
			ProjectDir string `json:"project_dir"`
		} `json:"workspace"`
		Model struct {
			Display string `json:"display_name"`
			ID      string `json:"id"`
		} `json:"model"`
		Context struct {
			Size    float64  `json:"context_window_size"`
			Percent *float64 `json:"used_percentage"`
			Tokens  float64  `json:"total_input_tokens"`
		} `json:"context_window"`
	}
	if !json.Valid(input) {
		return s, false
	}
	// A field of another type is left out, and the others are still read.
	_ = json.Unmarshal(input, &in)
	s = Status{Model: in.Model.Display, Topic: in.Name, Session: in.Session, ProjectDir: in.Workspace.ProjectDir}
	if s.Model == "" {
		s.Model = in.Model.ID
	}
	if s.ProjectDir == "" {
		s.ProjectDir = in.Cwd
	}
	c := in.Context
	if c.Size < 1 || c.Size > math.MaxInt32 {
		return s, true
	}
	counted := c.Tokens >= 1 && c.Tokens <= c.Size
	// The percentage is kept as Claude Code gives it: it counts it over the
	// window of auto compaction, when that one is on. The tokens tell it only
	// when it does not come; one out of range is no context at all.
	var percent float64
	switch {
	case c.Percent != nil && *c.Percent >= 0 && *c.Percent <= 100:
		percent = *c.Percent
	case c.Percent == nil && counted:
		percent = c.Tokens * 100 / c.Size
	default:
		return s, true
	}
	used := c.Tokens
	if !counted {
		used = percent * c.Size / 100
	}
	s.Used, s.Window, s.Percent = int(math.Round(used)), int(c.Size), int(math.Round(percent))
	return s, true
}

// OwnerStatusline is the statusLine setting that would be in effect without
// Palco's, nil when there is none: the first that has one of the local, the
// project and the user settings, among sources, or all of them when nil.
// getenv is the environment of the session, and owned reports whether paths are
// of the user. Nothing else of the files is kept.
// Managed settings are left out, as they win over Palco's too.
func OwnerStatusline(projectDir string, sources []string, getenv func(string) string, owned func(...string) bool) map[string]any {
	allowed := func(source string) bool { return sources == nil || slices.Contains(sources, source) }
	home := getenv("HOME")
	config := getenv("CLAUDE_CONFIG_DIR")
	if config == "" && home != "" {
		config = filepath.Join(home, ".claude")
	}
	var files []string
	if filepath.IsAbs(projectDir) {
		if allowed("local") {
			if root := repository(projectDir, home, owned); root != "" && root != projectDir {
				files = append(files, filepath.Join(root, ".claude", "settings.local.json"))
			}
			files = append(files, filepath.Join(projectDir, ".claude", "settings.local.json"))
		}
		if allowed("project") {
			files = append(files, filepath.Join(projectDir, ".claude", "settings.json"))
		}
	}
	if allowed("user") && filepath.IsAbs(config) {
		files = append(files, filepath.Join(config, "settings.json"))
	}
	for _, file := range files {
		var settings map[string]json.RawMessage
		if json.Unmarshal(readSmall(file), &settings) != nil {
			continue
		}
		if raw, ok := settings["statusLine"]; ok && string(raw) != "null" {
			var line map[string]any
			_ = json.Unmarshal(raw, &line)
			return line
		}
	}
	return nil
}

// repository is the root of the git repository dir is in, where Claude Code
// keeps the local settings: the main checkout for a worktree. It is empty when
// there is no valid one, or Claude Code would not use it, as for the home folder
// or files of another user.
func repository(dir, home string, owned func(...string) bool) string {
	for dir = filepath.Clean(dir); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		dot := filepath.Join(dir, ".git")
		info, err := os.Lstat(dot)
		if err != nil {
			continue
		}
		root := dir
		if info.Mode().IsRegular() {
			root = mainCheckout(dot, info)
		}
		if root == "" || root == filepath.Clean(home) {
			return ""
		}
		if _, err := os.Stat(filepath.Join(root, ".git", "HEAD")); err != nil {
			return ""
		}
		if !owned(dir, dot, root, filepath.Join(root, ".claude")) {
			return ""
		}
		return root
	}
	return ""
}

// mainCheckout is the main checkout of the worktree whose ".git" file is dot,
// empty unless that checkout links back to it: the file alone may name any
// folder.
func mainCheckout(dot string, info os.FileInfo) string {
	entry, found := strings.CutPrefix(strings.TrimSpace(string(readSmall(dot))), "gitdir: ")
	if !found {
		return ""
	}
	// Either path may be relative to where it is written.
	from := func(dir, path string) string {
		if filepath.IsAbs(path) {
			return filepath.Clean(path)
		}
		return filepath.Join(dir, path)
	}
	entry = from(filepath.Dir(dot), entry)
	worktrees := filepath.Dir(entry)
	git := filepath.Dir(worktrees)
	if filepath.Base(worktrees) != "worktrees" || filepath.Base(git) != ".git" {
		return ""
	}
	back := strings.TrimSpace(string(readSmall(filepath.Join(entry, "gitdir"))))
	if back == "" {
		return ""
	}
	linked, err := os.Stat(from(entry, back))
	if err != nil || !os.SameFile(linked, info) {
		return ""
	}
	return filepath.Dir(git)
}

// readSmall is the content of a regular file of a reasonable size, nil
// otherwise.
func readSmall(path string) []byte {
	// Asked before opening, which would wait forever on a pipe.
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSettings {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxSettings))
	if err != nil {
		return nil
	}
	return data
}
