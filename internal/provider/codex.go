package provider

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The title Palco asks of Codex. The name of the program comes first and tells
// it from any other title; the identifier comes before the title, which may hold
// anything.
const (
	titleMark  = "codex"
	titleShort = `tui.terminal_title=["app-name","thread-id","thread-title"]`
	titleTasks = `tui.terminal_title=["app-name","thread-id","thread-title","task-progress"]`
)

// maxTasks is the largest count of tasks believed.
const maxTasks = 999

var (
	progress = regexp.MustCompile(`(^| \| )Tasks (\d{1,3})/(\d{1,3})$`)
	// Codex cuts the item of the identifier at 32 characters, and marks it.
	threadRef = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-([0-9a-f]{5}\.\.\.|[0-9a-f]{12})$`)
)

// ThreadRef reports whether s is an identifier of Codex as its title shows it:
// whole, or cut to its first 29 characters with "..." after them.
func ThreadRef(s string) bool { return threadRef.MatchString(s) }

// Title is what the title Palco asks of Codex tells.
type Title struct {
	Topic string
	// Thread is the identifier of the conversation, as ThreadRef takes it.
	Thread      string
	Done, Total int // of the tasks; Total 0 when not told
}

// CodexTitle reads a title; one of another form tells nothing.
func CodexTitle(title string) Title {
	rest, ok := strings.CutPrefix(title, titleMark+" | ")
	if !ok {
		return Title{}
	}
	var t Title
	if m := progress.FindStringSubmatch(rest); m != nil {
		done, _ := strconv.Atoi(m[2])
		total, _ := strconv.Atoi(m[3])
		if total > 0 && total <= maxTasks && done <= total {
			t.Done, t.Total = done, total
		}
		rest = strings.TrimSuffix(rest, m[0])
	}
	id, topic, _ := strings.Cut(rest, " | ")
	if !ThreadRef(id) {
		return Title{}
	}
	t.Thread = id
	// A conversation without a name has its identifier for a title.
	if topic = strings.TrimSpace(topic); !ThreadRef(topic) || !strings.HasPrefix(topic, strings.TrimSuffix(id, "...")) {
		t.Topic = topic
	}
	return t
}

// Titled reports whether Palco added its title to the command line given to it.
func Titled(given, launched []string) bool {
	ours := func(a string) bool { return a == titleShort || a == titleTasks }
	return !slices.ContainsFunc(given, ours) && slices.ContainsFunc(launched, ours)
}

// CodexHome is the folder of Codex for an environment, empty when it cannot be
// told for sure.
func CodexHome(getenv func(string) string) string {
	if dir := getenv("CODEX_HOME"); dir != "" {
		if filepath.IsAbs(dir) {
			return dir
		}
		return ""
	}
	if home := getenv("HOME"); filepath.IsAbs(home) {
		return filepath.Join(home, ".codex")
	}
	return ""
}

// launchCodex adds with "-c" what the command line does not set itself. Codex
// writes none of it to its files, and the notify of the owner stays his.
func launchCodex(argv []string, o LaunchOptions) []string {
	set := map[string]bool{}
	for i := 1; i < len(argv) && argv[i] != "--"; i++ {
		flag, value, joined := strings.Cut(argv[i], "=")
		switch {
		case flag == "-c" || flag == "--config":
			if !joined && i+1 < len(argv) {
				i++
				value = argv[i]
			}
		case strings.HasPrefix(argv[i], "-c"):
			value = argv[i][2:]
		default:
			continue
		}
		key, _, _ := strings.Cut(value, "=")
		set[strings.TrimSpace(key)] = true
	}
	var add []string
	if !set["tui"] && !set["tui.terminal_title"] {
		title := titleShort
		if o.Tasks {
			title = titleTasks
		}
		add = append(add, "-c", title)
	}
	if o.Tasks && !set["tools"] && !set["tools.update_plan"] && !set["tools.update_plan.enabled"] {
		add = append(add, "-c", "tools.update_plan.enabled=true")
	}
	// Right after the program, so that what the owner says comes later and wins.
	return slices.Concat(argv[:1], add, argv[1:])
}
