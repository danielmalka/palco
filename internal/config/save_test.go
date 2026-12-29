package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func text(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDefaults(t *testing.T) {
	c, warnings := Load(filepath.Join(t.TempDir(), "config.toml"))
	var keys []string
	for _, a := range Actions {
		keys = append(keys, c.Keys[a.ID])
	}
	if c.Prefix != "ctrl+]" || strings.Join(keys, " ") != "g n r h c k j x ? q / d u o + -" || warnings != nil || Conflicts(c) != nil {
		t.Errorf("%q %q %q %q", c.Prefix, keys, warnings, Conflicts(c))
	}
}

func TestBadValuesAreIgnoredOneByOne(t *testing.T) {
	path := put(t, "prefixo = \"ctrl+i\"\ntarefas = 1\ndados_extras = false\n[atalhos]\ngeral = \"gg\"\nnova = \"3\"\nbusca = \"f\"\nvoar = \"v\"\n")
	c, warnings := Load(path)
	said := strings.Join(warnings, "\n")
	for _, want := range []string{"prefixo", "tarefas", "atalhos.geral", "atalhos.nova", `"voar"`} {
		if !strings.Contains(said, want) {
			t.Errorf("no warning of %s: %s", want, said)
		}
	}
	if c.Prefix != "ctrl+]" || c.Extras || !c.Tasks || c.Keys["geral"] != "g" || c.Keys["nova"] != "n" || c.Keys["busca"] != "f" {
		t.Errorf("%+v", c)
	}
	// Leaving and the settings never share a key.
	for _, file := range []string{"[atalhos]\nsair = \"c\"\n", "[atalhos]\nconfig = \"q\"\n", "atalhos = 3\nprefixo = []\n"} {
		c, warnings := Load(put(t, file))
		if c.Keys["sair"] != "q" || c.Keys["config"] != "c" || len(warnings) == 0 {
			t.Errorf("%q: %+v %q", file, c.Keys, warnings)
		}
	}
}

func TestConflicts(t *testing.T) {
	c := Defaults()
	c.Prefix, c.Keys["busca"] = "ctrl+b", "g"
	said := strings.Join(Conflicts(c), "\n")
	if !strings.Contains(said, "tmux") || !strings.Contains(said, `"g" repetida`) || len(Conflicts(c)) != 2 {
		t.Errorf("%q", said)
	}
}

func TestSaveKeepsTheFile(t *testing.T) {
	const own = "# mine\nprefixo = 'ctrl+]'   # the one\nfuturo = [1,\n 2]\n\n# shortcuts\n[atalhos]\n\tgeral = \"g\" # home\n\n[outra]\ngeral = \"z\"\nprefixo = \"x\"\n"
	path := put(t, own)
	c, _ := Load(path)
	// Nothing changed: the file is not touched.
	if err := Save(path, c); err != nil || text(t, path) != own {
		t.Fatalf("%v", err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("rewritten: %v", info.Mode())
	}
	c.Prefix, c.Keys["geral"], c.Keys["busca"], c.Tasks = "ctrl+a", `"`, `\`, false
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	want := "# mine\nprefixo = \"ctrl+a\"   # the one\nfuturo = [1,\n 2]\ntarefas = false\n\n# shortcuts\n[atalhos]\n\tgeral = \"\\\"\" # home\nbusca = \"\\\\\"\n\n[outra]\ngeral = \"z\"\nprefixo = \"x\"\n"
	if got := text(t, path); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if got, warnings := Load(path); warnings != nil || got.Keys["geral"] != `"` || got.Keys["busca"] != `\` || got.Tasks {
		t.Errorf("%+v %q", got, warnings)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.tmp")); left != nil {
		t.Errorf("left %q", left)
	}
}

func TestSaveCreatesAndAdds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	c := Defaults()
	c.Keys["nova"], c.Extras = "o", false
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != "dados_extras = false\n\n[atalhos]\nnova = \"o\"\n" {
		t.Errorf("%q", got)
	}
	// A new top key goes before the first table; CRLF and no last newline stay.
	path = put(t, "[atalhos]\r\nnova = \"o\"")
	c, _ = Load(path)
	c.Prefix, c.Keys["geral"] = "ctrl+a", "p"
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); got != "prefixo = \"ctrl+a\"\r\n[atalhos]\r\nnova = \"o\"\r\ngeral = \"p\"\r\n" {
		t.Errorf("%q", got)
	}
}

func TestSaveRefuses(t *testing.T) {
	for _, c := range []struct{ file, say string }{
		{"atalhos = { geral = \"g\" }\n", "à mão"},
		{"x = \"\"\"\nprefixo = \"ctrl+]\"\n\"\"\"\n", "à mão"},
		{"prefixo = \"\"\"\nctrl+]\"\"\"\n", "linha 1"},
		{"a =\n", "linha 1"},
		{strings.Repeat("#", maxFile+1), "não gravei"},
	} {
		path := put(t, c.file)
		set, _ := Load(path)
		set.Prefix, set.Keys["geral"] = "ctrl+a", "p"
		err := Save(path, set)
		if err == nil || !strings.Contains(err.Error(), c.say) || text(t, path) != c.file {
			t.Errorf("%.30q: %v", c.file, err)
		}
	}
	target := put(t, "# target\n")
	link := filepath.Join(t.TempDir(), "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	set := Defaults()
	set.Tasks = false
	if err := Save(link, set); err == nil || text(t, target) != "# target\n" {
		t.Errorf("link: %v", err)
	}
}

// Criterion 17: the guide tells every key.
func TestDocsTellEveryKey(t *testing.T) {
	doc := text(t, "../../docs/configuracao.md")
	keys := []string{"dados_extras", "tarefas", "prefixo", "history.jsonl", "interrompida", "apague-o"}
	for _, a := range Actions {
		keys = append(keys, "| `"+a.ID+"` |")
	}
	for _, key := range keys {
		if !strings.Contains(doc, key) {
			t.Errorf("no %q", key)
		}
	}
}

// A link is refused on the file that is opened.
func TestLoadRefusesALink(t *testing.T) {
	link := filepath.Join(t.TempDir(), "config.toml")
	if err := os.Symlink(put(t, "tarefas = false\n"), link); err != nil {
		t.Fatal(err)
	}
	if c, warnings := Load(link); !c.Tasks || len(warnings) != 1 {
		t.Errorf("%+v %q", c, warnings)
	}
}

// Keys a terminal also sends for tab, enter, backspace or escape.
func TestCommonKeysAreNoPrefix(t *testing.T) {
	for _, p := range []string{"ctrl+h", "ctrl+i", "ctrl+j", "ctrl+m", "ctrl+["} {
		if _, ok := PrefixKey(p); ok {
			t.Errorf("%s accepted", p)
		}
	}
}

func TestWarningsOrder(t *testing.T) {
	path := put(t, "tarefas = 1\ndados_extras = 1\nprefixo = 1\n[atalhos]\nsair = 1\ngeral = 1\nbusca = 1\nzz = \"z\"\naa = \"a\"\n")
	for range 50 {
		_, warnings := Load(path)
		var got []string
		for _, w := range warnings {
			w, _, _ = strings.Cut(strings.TrimPrefix(w, "config.toml: "), " ignorado")
			got = append(got, w)
		}
		if said := strings.Join(got, ","); said != `dados_extras,tarefas,prefixo,atalhos.geral,atalhos.sair,atalhos.busca,atalho desconhecido "aa",atalho desconhecido "zz"` {
			t.Fatal(said)
		}
	}
}

// The file is swapped, never written over: who has the old one open, or a
// failure half way, finds it whole.
func TestSaveSwapsTheFile(t *testing.T) {
	const own = "# mine\ntarefas = true\n"
	path := put(t, own)
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	c := Defaults()
	c.Tasks = false
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(old); err != nil || string(data) != own {
		t.Errorf("the old file was written over: %q %v", data, err)
	}
	// Nothing can be created beside it: nothing is written.
	path = put(t, own)
	if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o700) })
	if os.Getuid() != 0 && (Save(path, c) == nil || text(t, path) != own) {
		t.Errorf("written in place: %q", text(t, path))
	}
}

func TestShellPrefixes(t *testing.T) {
	for _, p := range []string{"ctrl+s", "ctrl+f", "ctrl+y"} {
		c := Defaults()
		c.Prefix = p
		if len(Conflicts(c)) != 1 {
			t.Errorf("no warning of %s", p)
		}
	}
}
