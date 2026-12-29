package session

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/danielmalka/palco/internal/platform"
	"github.com/danielmalka/palco/internal/protocol"
	"github.com/danielmalka/palco/internal/provider"
)

// aliasWithin bounds how long the shell has to say what an alias is. A test
// changes it.
var aliasWithin = 10 * time.Second

// needsAlias reports whether the program asked for may be an alias.
func needsAlias(m protocol.Msg) bool {
	return len(m.Argv) > 0 && m.Argv[0] != "" && !platform.Found(m.Argv[0], m.Env)
}

var errCancelled = errors.New(protocol.Cancelled)

// openAlias opens apart from the reader, so that the screen does not wait for
// the shell.
func (srv *server) openAlias(c *client, m protocol.Msg) {
	// Taken before the goroutine, so that a later cancel reaches it.
	cancel := srv.pending()
	go func() {
		if err := srv.open(c, m, cancel, nil); err != nil {
			c.fail(m.ID, err.Error())
		}
		// The window may have left meanwhile.
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.leaveIfIdle()
	}()
}

// pending is closed when the opens waiting now are to be dropped.
func (srv *server) pending() <-chan struct{} {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.cancelled == nil {
		srv.cancelled = make(chan struct{})
	}
	return srv.cancelled
}

// cancelOpens drops the opens that wait and confirms it to c. The list goes
// under the same mu, so that whatever was listed before is in it.
func (srv *server) cancelOpens(c *client) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if srv.cancelled != nil {
		close(srv.cancelled)
		srv.cancelled = nil
	}
	m := srv.list()
	m.Type, m.Activity = protocol.TypeCancel, nil
	c.push(m)
}

// dropped reports whether cancel is closed; a nil one never is.
func dropped(cancel <-chan struct{}) bool {
	select {
	case <-cancel:
		return true
	default:
		return false
	}
}

// resolve is the command line of m, with an alias of the owner's shell in place
// of a program that is not in PATH. The errors are shown as they are. The text
// of an alias is neither kept nor recorded.
func resolve(m protocol.Msg, cancel <-chan struct{}) ([]string, error) {
	if !needsAlias(m) {
		return m.Argv, nil
	}
	name := m.Argv[0]
	var shell string
	home := "/" // never the folder of the session
	for _, v := range m.Env {
		if s, ok := strings.CutPrefix(v, "SHELL="); ok {
			shell = s
		}
		if s, ok := strings.CutPrefix(v, "HOME="); ok && filepath.IsAbs(s) {
			home = s
		}
	}
	texts, err := platform.Aliases(shell, home, m.Env, name, aliasWithin, cancel)
	switch {
	case dropped(cancel):
		return nil, errCancelled
	case errors.Is(err, platform.ErrExited):
		return nil, fmt.Errorf("comando %q não encontrado no PATH, e o shell falhou ao iniciar ao procurar o apelido (alias): confira o arquivo de início do shell ou abra uma sessão de shell", name)
	case errors.Is(err, platform.ErrShell):
		return nil, fmt.Errorf("comando %q não encontrado no PATH; apelidos (alias) só são lidos do zsh e do bash", name)
	case err != nil:
		return nil, fmt.Errorf("comando %q não encontrado no PATH, e o shell não respondeu em %v ao procurar o apelido (alias): confira o arquivo de início do shell ou abra uma sessão de shell", name, aliasWithin)
	case len(texts) == 0:
		return nil, fmt.Errorf("comando %q não encontrado: não há programa no PATH nem apelido (alias) do shell com esse nome; funções do shell só rodam numa sessão de shell", name)
	}
	// Each text replaces the first word of the one before it.
	program, args := name, slices.Clone(m.Argv[1:])
	for _, text := range texts {
		words, err := provider.SplitAlias(text, home)
		if errors.Is(err, provider.ErrShellFeature) {
			return nil, fmt.Errorf("o apelido %q usa recursos do shell (como ;, |, &&, $, redirecionamento, curinga ou variável antes do programa) e o Palco não o roda pela metade: abra uma sessão de shell", name)
		}
		if err != nil {
			return nil, fmt.Errorf("apelido %q: %w", name, err)
		}
		if len(words) == 0 || words[0] == "" {
			return nil, fmt.Errorf("o apelido %q não diz que programa abrir", name)
		}
		program, args = words[0], append(words[1:], args...)
	}
	if !platform.Found(program, m.Env) {
		return nil, fmt.Errorf("o apelido %q leva a %q, que não está no PATH; funções do shell só rodam numa sessão de shell", name, program)
	}
	return append([]string{program}, args...), nil
}
