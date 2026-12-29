package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if c, warnings := Load(path); !c.Extras || warnings != nil {
		t.Errorf("no file: %+v %q", c, warnings)
	}
	for _, c := range []struct {
		file    string
		extras  bool
		warning string
	}{
		{"", true, ""},
		{"dados_extras = false\n", false, ""},
		{"# keys of later versions\ntarefas = true\ndados_extras = true\n", true, ""},
		{"dados_extras = false\nsecret =\n", true, "linha 2"},
		{"dados_extras = \"nao\"\n", true, "valem os padrões"},
		{strings.Repeat("#", 64<<10+1), true, "valem os padrões"},
	} {
		if err := os.WriteFile(path, []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		got, warnings := Load(path)
		said := strings.Join(warnings, "")
		if got.Extras != c.extras || (c.warning == "") != (said == "") ||
			!strings.Contains(said, c.warning) || strings.Contains(said, "secret") {
			t.Errorf("%.40q: %+v %q", c.file, got, said)
		}
	}
	if c, warnings := Load(t.TempDir()); !c.Extras || len(warnings) != 1 {
		t.Errorf("a folder: %+v %q", c, warnings)
	}
}

func TestLoadTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if c, _ := Load(path); !c.Tasks {
		t.Error("tasks are on by default")
	}
	if err := os.WriteFile(path, []byte("tarefas = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, warnings := Load(path); c.Tasks || !c.Extras || warnings != nil {
		t.Errorf("%+v %q", c, warnings)
	}
}

// A fault of the decoder ends neither the process nor its sessions.
func TestLoadSurvivesAPanic(t *testing.T) {
	old := decode
	t.Cleanup(func() { decode = old })
	decode = func(string, any) (toml.MetaData, error) { panic("decoder") }
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("dados_extras = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, warnings := Load(path); !c.Extras || len(warnings) != 1 {
		t.Errorf("%+v %q", c, warnings)
	}
}

func TestNoticeKeys(t *testing.T) {
	c, warnings := parse(map[string]any{"notificacao": "nada", "avisar_ao_terminar": false})
	if c.Notice != NoticeNone || c.NoticeDone || len(warnings) != 0 {
		t.Errorf("%+v %q", c, warnings)
	}
	c, warnings = parse(map[string]any{"notificacao": "sirene", "avisar_ao_terminar": "sim"})
	if c.Notice != NoticeSystem || !c.NoticeDone || len(warnings) != 2 {
		t.Errorf("%+v %q", c, warnings)
	}
}
