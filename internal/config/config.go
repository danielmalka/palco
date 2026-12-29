// Package config reads the owner's settings of Palco, ~/.palco/config.toml.
// Palco never writes that file here.
package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/BurntSushi/toml"
)

const maxFile = 64 << 10

var decode = toml.Decode // replaced by a test

// Config is the settings in effect.
type Config struct {
	// Extras lets Palco pass options to the CLIs it opens, to receive data.
	Extras bool
	// Tasks turns the task tool of those CLIs on; it needs Extras.
	Tasks bool
}

// Load reads path. A missing file is the defaults; one that cannot be used is
// the defaults and a warning to show.
func Load(path string) (Config, []string) {
	c := Config{Extras: true, Tasks: true}
	err := read(path, &c)
	var syntax toml.ParseError
	switch {
	case err == nil, errors.Is(err, fs.ErrNotExist):
		return c, nil
	case errors.As(err, &syntax):
		// The line only: the decoder's text quotes the file.
		return Config{Extras: true, Tasks: true}, []string{fmt.Sprintf("config.toml inválido na linha %d: valem os padrões", syntax.Position.Line)}
	}
	return Config{Extras: true, Tasks: true}, []string{"config.toml não pôde ser lido: valem os padrões"}
}

func read(path string, c *Config) (err error) {
	// This runs in the process that holds every session.
	defer func() {
		if recover() != nil {
			err = errors.New("the decoder failed")
		}
	}()
	// Asked before opening, which would wait forever on a pipe.
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return errors.New("not a settings file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return err
	}
	var file struct {
		Extras *bool `toml:"dados_extras"`
		Tasks  *bool `toml:"tarefas"`
	}
	if _, err := decode(string(data), &file); err != nil {
		return err
	}
	if file.Extras != nil {
		c.Extras = *file.Extras
	}
	if file.Tasks != nil {
		c.Tasks = *file.Tasks
	}
	return nil
}
