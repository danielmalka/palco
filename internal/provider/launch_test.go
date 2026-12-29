package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mine(...string) bool { return true }

// noHooks is the settings without the hooks, which have their own tests.
func noHooks(settings string) string {
	var all map[string]any
	if json.Unmarshal([]byte(settings), &all) != nil {
		return settings
	}
	delete(all, "hooks")
	out, _ := json.Marshal(all)
	return string(out)
}

func TestLaunch(t *testing.T) {
	env := []string{"HOME=" + t.TempDir(), "PALCO_SESSION=old"}
	on := LaunchOptions{Self: "/opt/it's/palco", SessionID: "new", Dir: t.TempDir(), Extras: true, Owned: mine}
	argv, got := Launch(Claude, []string{"claude", "--model", "a b", "--", "--settings"}, env, on)
	want := []string{"claude", "--settings",
		`{"statusLine":{"command":"'/opt/it'\\''s/palco' statusline","type":"command"}}`,
		"--model", "a b", "--", "--settings"}
	if len(argv) > 2 {
		argv[2] = noHooks(argv[2])
	}
	if !slices.Equal(argv, want) {
		t.Errorf("argv %q", argv)
	}
	if !slices.Equal(got, []string{env[0], "PALCO_SESSION=new"}) || env[1] != "PALCO_SESSION=old" {
		t.Errorf("env %q, the caller's %q", got, env)
	}

	for sources, suffix := range map[string]string{
		"--setting-sources=user,local":  "statusline --sources=user,local",
		"--setting-sources=":            "statusline --sources=",
		"--setting-sources=x';rm -rf /": "statusline --sources=",
	} {
		argv, _ := Launch(Claude, []string{"claude", sources}, env, on)
		var settings struct{ StatusLine struct{ Command string } }
		if err := json.Unmarshal([]byte(argv[2]), &settings); err != nil || !strings.HasSuffix(settings.StatusLine.Command, suffix) {
			t.Errorf("%s: %q", sources, argv[2])
		}
	}
	argv, _ = Launch(Claude, []string{"claude", "--setting-sources", "project"}, env, on)
	if !strings.Contains(argv[2], "--sources=project") {
		t.Errorf("separate value: %q", argv[2])
	}

	off := on
	off.Extras = false
	for _, c := range []struct {
		k    Kind
		argv []string
		env  []string
		o    LaunchOptions
	}{
		{Claude, []string{"claude"}, env, off},
		{Claude, []string{"claude", "--settings", "x.json"}, env, on},
		{Claude, []string{"claude", "-p", `--settings={}`}, env, on},
		{Claude, []string{"claude", "--bare"}, env, on},
		{Claude, []string{"claude", "--safe-mode"}, env, on},
		{Claude, []string{"claude", "--restricted"}, env, on},
		{Claude, []string{"claude"}, []string{"CLAUDE_CODE_SAFE_MODE=1"}, on},
		{OpenCode, []string{"opencode"}, env, on},
		{Shell, []string{"bash"}, env, on},
		{Other, []string{"vim"}, env, on},
	} {
		argv, got := Launch(c.k, c.argv, c.env, c.o)
		if !slices.Equal(argv, c.argv) || !slices.Equal(got, c.env) {
			t.Errorf("%s %q changed to %q %q", c.k, c.argv, argv, got)
		}
	}
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func line(command string) string {
	return `{"env":{"KEY":"secret"},"statusLine":{"type":"command","command":"` + command + `"}}`
}

func TestOwnerStatusline(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	dir := filepath.Join(repo, "sub")
	env := map[string]string{"HOME": home}
	get := func(name string) string { return env[name] }
	check := func(sources []string, want string) {
		t.Helper()
		got, _ := OwnerStatusline(dir, sources, get, mine)["command"].(string)
		if got != want {
			t.Errorf("%v: %q, want %q", sources, got, want)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	check(nil, "")
	put(t, filepath.Join(home, ".claude", "settings.json"), line("user"))
	check(nil, "user")
	put(t, filepath.Join(dir, ".claude", "settings.json"), line("project"))
	check(nil, "project")
	put(t, filepath.Join(dir, ".claude", "settings.local.json"), line("local"))
	check(nil, "local")
	// The root of the repository holds the local settings of what is under it.
	put(t, filepath.Join(repo, ".git", "HEAD"), "")
	put(t, filepath.Join(repo, ".claude", "settings.local.json"), line("root"))
	check(nil, "root")
	check([]string{"user", "project"}, "project")
	check([]string{}, "")

	// A file that cannot be read is passed over, as Claude Code does.
	put(t, filepath.Join(repo, ".claude", "settings.local.json"), "{")
	check(nil, "local")
	// One that says there is none of its own kind is not.
	put(t, filepath.Join(repo, ".claude", "settings.local.json"), `{"statusLine":{}}`)
	check(nil, "")

	env["CLAUDE_CONFIG_DIR"] = t.TempDir()
	put(t, filepath.Join(env["CLAUDE_CONFIG_DIR"], "settings.json"), line("moved"))
	check([]string{"user"}, "moved")

	// A worktree takes the local settings of the main checkout.
	tree := t.TempDir()
	put(t, filepath.Join(tree, ".git"), "gitdir: "+repo+"/.git/worktrees/tree\n")
	put(t, filepath.Join(repo, ".git", "worktrees", "tree", "gitdir"), filepath.Join(tree, ".git")+"\n")
	put(t, filepath.Join(repo, ".claude", "settings.local.json"), line("root"))
	dir = tree
	check(nil, "root")

	// A home that is a repository does not give its local settings below it.
	put(t, filepath.Join(home, ".git", "HEAD"), "")
	put(t, filepath.Join(home, ".claude", "settings.local.json"), line("home local"))
	dir = filepath.Join(home, "work")
	check([]string{"local"}, "")

	// Nor does a repository with files of another user.
	dir = filepath.Join(repo, "sub")
	got, _ := OwnerStatusline(dir, []string{"local"}, get, func(...string) bool { return false })["command"].(string)
	if got != "local" {
		t.Errorf("another user's root: %q", got)
	}
}

// A ".git" that is not of a repository leads nowhere else.
func TestForgedRepository(t *testing.T) {
	home, victim := t.TempDir(), t.TempDir()
	get := func(name string) string { return map[string]string{"HOME": home}[name] }
	put(t, filepath.Join(victim, ".git", "HEAD"), "")
	put(t, filepath.Join(victim, ".git", "worktrees", "real", "gitdir"), "/elsewhere/.git\n")
	put(t, filepath.Join(victim, ".claude", "settings.local.json"), line("victim"))
	for name, git := range map[string]string{
		"no entry":        "gitdir: " + victim + "/.git/worktrees/none",
		"not linked back": "gitdir: " + victim + "/.git/worktrees/real",
		"dots":            "gitdir: " + victim + "/.git/worktrees/../../x",
		"not a worktree":  "anything",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".git"), git+"\n")
		if got := OwnerStatusline(filepath.Join(dir, "sub"), nil, get, mine); got != nil {
			t.Errorf("%s: %v", name, got)
		}
		put(t, filepath.Join(dir, "sub", ".claude", "settings.local.json"), line("own"))
		if got := OwnerStatusline(filepath.Join(dir, "sub"), nil, get, mine); got["command"] != "own" {
			t.Errorf("%s: %v", name, got)
		}
	}
	// A ".git" folder with no HEAD is not a repository.
	dir := t.TempDir()
	put(t, filepath.Join(dir, ".git", "config"), "")
	put(t, filepath.Join(dir, ".claude", "settings.local.json"), line("above"))
	if got := OwnerStatusline(filepath.Join(dir, "sub"), nil, get, mine); got != nil {
		t.Errorf("no HEAD: %v", got)
	}
}

func TestLaunchCopiesOnlyValidValues(t *testing.T) {
	for value, want := range map[string]string{
		`{"padding":0,"refreshInterval":1,"hideVimModeIndicator":true}`:   `"hideVimModeIndicator":true,"padding":0,"refreshInterval":1,`,
		`{"padding":2,"refreshInterval":1.5}`:                             `"padding":2,"refreshInterval":1.5,`,
		`{"padding":-1,"refreshInterval":0.001,"hideVimModeIndicator":1}`: ``,
		`{"padding":1.5,"refreshInterval":-5}`:                            ``,
		`{"padding":1000000,"refreshInterval":true}`:                      ``,
		`{"padding":true,"refreshInterval":"2"}`:                          ``,
	} {
		home := t.TempDir()
		put(t, filepath.Join(home, ".claude", "settings.json"), `{"statusLine":`+value+`}`)
		argv, _ := Launch(Claude, []string{"claude"}, []string{"HOME=" + home},
			LaunchOptions{Self: "p", Dir: home, Extras: true, Owned: mine})
		if got := noHooks(argv[2]); got != `{"statusLine":{"command":"'p' statusline",`+want+`"type":"command"}}` {
			t.Errorf("%s: %s", value, got)
		}
	}
}

func TestParseStatus(t *testing.T) {
	sample := `{"session_name":"Example topic","cwd":"/c","workspace":{"project_dir":"/p"},` +
		`"model":{"id":"example-model","display_name":"Example"},` +
		`"context_window":{"context_window_size":200000,"used_percentage":5}}`
	want := Status{Model: "Example", Topic: "Example topic", ProjectDir: "/p", Used: 10000, Window: 200000, Percent: 5}
	if got, ok := ParseStatus([]byte(sample)); !ok || got != want {
		t.Errorf("%+v", got)
	}
	for input, want := range map[string]Status{
		`{"model":{"id":"m"},"cwd":"/c"}`: {Model: "m", ProjectDir: "/c"},
		`{"context_window":{"context_window_size":200000,"used_percentage":null,"total_input_tokens":0}}`:   {},
		`{"context_window":{"context_window_size":200000,"used_percentage":34,"total_input_tokens":68123}}`: {Used: 68123, Window: 200000, Percent: 34},
		// Claude Code counts it over the window of compaction: kept as given.
		`{"context_window":{"context_window_size":1000000,"used_percentage":8,"total_input_tokens":55536}}`: {Used: 55536, Window: 1000000, Percent: 8},
		// Without one, the tokens tell.
		`{"context_window":{"context_window_size":200000,"total_input_tokens":68000}}`:                   {Used: 68000, Window: 200000, Percent: 34},
		`{"context_window":{"context_window_size":200000,"used_percentage":101,"total_input_tokens":5}}`: {},
		`{"context_window":{"context_window_size":200000,"used_percentage":-1}}`:                         {},
		`{"context_window":{"context_window_size":200000,"used_percentage":1e99}}`:                       {},
		`{"context_window":{"context_window_size":1e30,"used_percentage":5}}`:                            {},
		`{"context_window":{"context_window_size":-5,"used_percentage":5}}`:                              {},
		`{"model":7,"session_name":"still read"}`:                                                        {Topic: "still read"},
	} {
		if got, ok := ParseStatus([]byte(input)); !ok || got != want {
			t.Errorf("%s: %+v", input, got)
		}
	}
	for _, input := range []string{"", "{", "not json"} {
		if _, ok := ParseStatus([]byte(input)); ok {
			t.Errorf("%q was read", input)
		}
	}
}
