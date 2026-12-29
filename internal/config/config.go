// Package config reads and writes the owner's settings of Palco,
// ~/.palco/config.toml. It writes that file only when the owner changes a
// setting on the screen, and keeps what it does not know.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

const maxFile = 64 << 10

var decode = toml.Decode // replaced by a test

// Open opens the file to read. The program sets it to the one that refuses a
// link, a pipe and another user's file, which the screen cannot import.
var Open = openRegular

func openRegular(path string) (*os.File, error) {
	// Asked before opening, which would wait forever on a pipe.
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return os.Open(path)
}

// Action is something done by a shortcut.
type Action struct{ ID, Key, Label string }

// Actions are the shortcuts that can be changed, with their default keys. All
// but "busca" come after the prefix.
var Actions = []Action{
	{"geral", "g", "aba Geral"},
	{"nova", "n", "nova sessão"},
	{"resgatar", "r", "segundo plano"},
	{"historico", "h", "histórico"},
	{"config", "c", "configurações"},
	{"anterior", "k", "sessão anterior"},
	{"proxima", "j", "próxima sessão"},
	{"fechar", "x", "fechar a sessão"},
	{"ajuda", "?", "mostrar os atalhos"},
	{"sair", "q", "sair sem encerrar nada"},
	{"busca", "/", "buscar no histórico"},
	// Last: in a key used twice, the one the owner had wins.
	{"dividir", "d", "dividir a tela"},
	{"desfazer", "u", "desfazer a divisão"},
	{"painel", "o", "ir ao outro painel"},
	{"aumentar", "+", "aumentar o painel"},
	{"diminuir", "-", "diminuir o painel"},
}

const defaultPrefix = "ctrl+]"

// taken are prefixes other programs already use, from the prototype and the
// line editing of the shells.
var taken = map[string]string{
	"ctrl+a": "screen e início de linha no shell", "ctrl+b": "tmux, herdr e Claude Code", "ctrl+c": "interromper",
	"ctrl+d": "sair", "ctrl+e": "fim de linha no shell", "ctrl+f": "avançar no shell", "ctrl+g": "editor no Claude Code e Codex",
	"ctrl+k": "apagar até o fim no shell", "ctrl+l": "limpar a tela",
	"ctrl+n": "próximo comando no shell", "ctrl+o": "Claude Code e Codex", "ctrl+p": "comando anterior no shell",
	"ctrl+r": "busca no histórico", "ctrl+s": "congelar a tela no shell", "ctrl+t": "Claude Code e Codex", "ctrl+u": "apagar a linha",
	"ctrl+w": "apagar palavra", "ctrl+y": "colar no shell", "ctrl+z": "suspender",
}

// How the owner is warned that a session needs him.
const (
	NoticeSystem = "sistema"
	NoticeSound  = "som"
	NoticeNone   = "nada"
)

// Notices are the values of "notificacao", the default first, with how the
// screen names them.
var Notices = []struct{ ID, Label string }{
	{NoticeSystem, "notificação do sistema"},
	{NoticeSound, "só um som"},
	{NoticeNone, "nada"},
}

// Config is the settings in effect.
type Config struct {
	// Extras lets Palco pass options to the CLIs it opens, to receive data.
	Extras bool
	// Tasks turns the task tool of those CLIs on; it needs Extras.
	Tasks bool
	// Notice is one of Notices.
	Notice string
	// NoticeDone warns also when a session not looked at finishes.
	NoticeDone bool
	// Prefix is "ctrl+<key>"; Keys has the key of every Action.
	Prefix string
	Keys   map[string]string
}

// Defaults are the settings without a file.
func Defaults() Config {
	c := Config{Extras: true, Tasks: true, Notice: NoticeSystem, NoticeDone: true, Prefix: defaultPrefix, Keys: map[string]string{}}
	for _, a := range Actions {
		c.Keys[a.ID] = a.Key
	}
	return c
}

// PrefixKey is the key held with ctrl in a prefix. It refuses the ones a
// terminal also sends for a common key: backspace (h), tab (i), enter (j and m)
// and escape ([).
func PrefixKey(prefix string) (rune, bool) {
	name, ok := strings.CutPrefix(prefix, "ctrl+")
	switch {
	case !ok:
		return 0, false
	case name == "space":
		return ' ', true
	case len(name) != 1:
		return 0, false
	}
	r := rune(name[0])
	return r, r >= 'a' && r <= 'z' && !strings.ContainsRune("hijm", r) || strings.ContainsRune(`\]^_`, r)
}

// ValidKey reports that s can be a shortcut: one visible character, and not
// one of 1 to 9, which choose a session.
func ValidKey(s string) bool {
	r, n := utf8.DecodeRuneInString(s)
	return n == len(s) && n > 0 && r != utf8.RuneError && unicode.IsGraphic(r) && !unicode.IsSpace(r) && (r < '1' || r > '9')
}

// Conflicts are what the owner is warned about in c.
func Conflicts(c Config) []string {
	var out []string
	if who := taken[c.Prefix]; who != "" {
		out = append(out, c.Prefix+" já é usado por: "+who)
	}
	for i, a := range Actions {
		for _, b := range Actions[i+1:] {
			if c.Keys[a.ID] == c.Keys[b.ID] {
				out = append(out, fmt.Sprintf("%q repetida: %s e %s", c.Keys[a.ID], a.Label, b.Label))
			}
		}
	}
	return out
}

// Load reads path. A missing file is the defaults; a value that cannot be used
// is the default in its place and a warning to show.
func Load(path string) (Config, []string) {
	doc, _, err := read(path)
	var syntax toml.ParseError
	switch info, linked := os.Lstat(path); {
	case linked == nil && info.Mode()&fs.ModeSymlink != 0:
		return Defaults(), []string{"config.toml é um link e não foi lido: valem os padrões"}
	case err == nil:
		return parse(doc)
	case errors.Is(err, fs.ErrNotExist):
		return Defaults(), nil
	case errors.As(err, &syntax):
		// The line only: the decoder's text quotes the file.
		return Defaults(), []string{fmt.Sprintf("config.toml inválido na linha %d: valem os padrões", syntax.Position.Line)}
	}
	return Defaults(), []string{"config.toml não pôde ser lido: valem os padrões"}
}

// parse takes each value of doc that can be used.
func parse(doc map[string]any) (Config, []string) {
	c := Defaults()
	var warnings []string
	ignore := func(name string) {
		warnings = append(warnings, "config.toml: "+name+" ignorado, valem os padrões dessa chave")
	}
	// In a fixed order, so that the warnings keep theirs.
	for i, dst := range []*bool{&c.Extras, &c.Tasks, &c.NoticeDone} {
		name := []string{"dados_extras", "tarefas", "avisar_ao_terminar"}[i]
		if v, ok := doc[name]; ok {
			if b, ok := v.(bool); ok {
				*dst = b
			} else {
				ignore(name)
			}
		}
	}
	if v, ok := doc["prefixo"]; ok {
		s, _ := v.(string)
		if _, ok := PrefixKey(s); ok {
			c.Prefix = s
		} else {
			ignore("prefixo")
		}
	}
	if v, ok := doc["notificacao"]; ok {
		s, _ := v.(string)
		if slices.ContainsFunc(Notices, func(n struct{ ID, Label string }) bool { return n.ID == s }) {
			c.Notice = s
		} else {
			ignore("notificacao")
		}
	}
	if v, ok := doc["atalhos"]; ok {
		table, ok := v.(map[string]any)
		if !ok {
			ignore("atalhos")
		}
		// The actions in their order, then what is not one.
		for _, a := range Actions {
			if v, ok := table[a.ID]; ok {
				if s, _ := v.(string); ValidKey(s) {
					c.Keys[a.ID] = s
				} else {
					ignore("atalhos." + a.ID)
				}
			}
		}
		for _, name := range slices.Sorted(maps.Keys(table)) {
			if c.Keys[name] == "" {
				ignore("atalho desconhecido " + strconv.Quote(name))
			}
		}
	}
	// The owner is never left without a key to leave or to get back here.
	if c.Keys["sair"] == c.Keys["config"] {
		c.Keys["sair"], c.Keys["config"] = "q", "c"
		warnings = append(warnings, "config.toml: sair e config com a mesma tecla, valem q e c")
	}
	return c, warnings
}

// read is the document of path and its bytes.
func read(path string) (doc map[string]any, data []byte, err error) {
	// This runs in the process that holds every session.
	defer func() {
		if recover() != nil {
			err = errors.New("the decoder failed")
		}
	}()
	f, err := Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	// Of the file that was opened, not of the path.
	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, nil, errors.New("not a settings file")
	}
	if data, err = io.ReadAll(io.LimitReader(f, maxFile)); err != nil {
		return nil, nil, err
	}
	doc = map[string]any{}
	_, err = decode(string(data), &doc)
	return doc, data, err
}

// change is one value to write.
type change struct {
	table, key string
	value      any
}

func (c change) line() string {
	v := fmt.Sprint(c.value)
	if s, ok := c.value.(string); ok {
		v = strconv.Quote(s)
	}
	return c.key + " = " + v
}

// Save writes what of c differs from what path says now, creating the file
// with 0600. Only the lines of those keys change; if that is not certain to keep
// the rest, nothing is written and the error says which line to edit. The errors
// are shown to the owner.
func Save(path string, c Config) error {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("config.toml não é um arquivo comum (link?): não gravei")
	}
	doc, data, err := read(path)
	var syntax toml.ParseError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc = map[string]any{}
	case errors.As(err, &syntax):
		return fmt.Errorf("config.toml inválido na linha %d: corrija antes de gravar", syntax.Position.Line)
	case err != nil:
		return errors.New("config.toml não pôde ser lido: não gravei")
	}
	now, _ := parse(doc)
	var changes []change
	diff := func(table, key string, old, want any) {
		if old != want {
			changes = append(changes, change{table, key, want})
		}
	}
	diff("", "dados_extras", now.Extras, c.Extras)
	diff("", "tarefas", now.Tasks, c.Tasks)
	diff("", "prefixo", now.Prefix, c.Prefix)
	diff("", "notificacao", now.Notice, c.Notice)
	diff("", "avisar_ao_terminar", now.NoticeDone, c.NoticeDone)
	for _, a := range Actions {
		diff("atalhos", a.ID, now.Keys[a.ID], c.Keys[a.ID])
	}
	if len(changes) == 0 {
		return nil
	}
	out := data
	for _, ch := range changes {
		var at int
		out, at = edit(out, ch)
		// What the file should then say, to check that nothing else changed.
		table := doc
		if ch.table != "" {
			if doc[ch.table] == nil {
				doc[ch.table] = map[string]any{}
			}
			table, _ = doc[ch.table].(map[string]any) // nil when not a table
		}
		if table != nil {
			table[ch.key] = ch.value
		}
		got := map[string]any{}
		if _, err := toml.Decode(string(out), &got); err != nil || !reflect.DeepEqual(got, doc) {
			where := "o arquivo"
			if at > 0 {
				where = fmt.Sprintf("a linha %d", at)
			}
			if ch.table != "" {
				where += ", em [" + ch.table + "],"
			}
			return fmt.Errorf("não gravei para não estragar o config.toml: edite %s à mão: %s", where, ch.line())
		}
	}
	return write(path, out)
}

var header = regexp.MustCompile(`^\s*\[\s*([^\]]*?)\s*\]`)

// edit sets the value of ch in data, keeping the comment of its line, and
// returns the number of the line it replaced, 0 when it added one.
func edit(data []byte, ch change) ([]byte, int) {
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	name := `["']?` + regexp.QuoteMeta(ch.key) + `["']?`
	assign := regexp.MustCompile(`^(\x{feff}?\s*` + name + `\s*=\s*)("(?:[^"\\]|\\.)*"|'[^']*'|[^\s#]+)([ \t]*(?:#[^\r\n]*)?\r?\n?)$`)
	_, value, _ := strings.Cut(ch.line(), " = ")
	table, after, found := "", -1, ch.table == ""
	for i, line := range lines {
		if m := header.FindStringSubmatch(line); m != nil {
			table = m[1]
			if table == ch.table {
				found, after = true, i
			}
			continue
		}
		if table != ch.table {
			continue
		}
		if m := assign.FindStringSubmatch(line); m != nil {
			lines[i] = m[1] + value + m[3]
			return []byte(strings.Join(lines, "")), i + 1
		}
		if s := strings.TrimSpace(line); s != "" && !strings.HasPrefix(s, "#") {
			after = i
		}
	}
	added := []string{ch.line() + eol}
	at := after + 1
	switch {
	case !found:
		added = append([]string{eol, "[" + ch.table + "]" + eol}, added...)
		at = len(lines)
	case after < 0: // no key at the top yet: before the first table
		at = slices.IndexFunc(lines, header.MatchString)
		if at < 0 {
			at = len(lines)
		}
	}
	if at > 0 && !strings.HasSuffix(lines[at-1], "\n") {
		lines[at-1] += eol
	}
	return []byte(strings.Join(slices.Insert(lines, at, added...), "")), 0
}

// write replaces path at once, so that a failure leaves the old file whole.
func write(path string, data []byte) (err error) {
	failed := func(e error) error { return fmt.Errorf("não gravei o config.toml: %w", e) }
	f, err := os.CreateTemp(filepath.Dir(path), "config-*.tmp") // 0600
	if err != nil {
		return failed(err)
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(0o600)
	}
	if err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Close()
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return failed(err)
	}
	return nil
}
