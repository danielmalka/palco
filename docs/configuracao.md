# Configuração

## O que o Palco passa às CLIs

As opções abaixo valem só para a sessão que o Palco abre. Nenhum arquivo do Claude Code nem do Codex é escrito nem alterado, e por isso não há tela pedindo o seu ok.

### Claude Code

Ao abrir `claude`, pelo formulário ou por `palco -- claude`, o Palco acrescenta:

- `--settings '{"statusLine":{"type":"command","command":"'<caminho do palco>' statusline"},"hooks":{…}}'`, logo depois de `claude`. Os seus argumentos seguem iguais e na mesma ordem. `padding`, `refreshInterval` e `hideVimModeIndicator` da sua statusline são repetidos ali.
- A variável de ambiente `PALCO_SESSION`, com o identificador da sessão.
- Com `tarefas` ligada: a variável `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` (se você já definiu essa variável, vale o seu valor) e, no mesmo `--settings`, os ganchos `PostToolUse` (para `TaskCreate` e `TaskUpdate`) e `SessionStart`, que rodam `'<caminho do palco>' hook`, com limite de 5 segundos. O Claude Code soma esses ganchos aos seus, que continuam rodando. Eles não imprimem nada e sempre saem com 0.

A cada chamada, `palco statusline`:

1. envia ao processo do Palco o nome do modelo, o uso do contexto e o nome da sessão. Nada disso é gravado em disco;
2. executa a sua statusline com a mesma entrada, por `sh -c`, e devolve a saída e o código de saída dela. Depois de 5 segundos ela é encerrada.

A sua statusline é a primeira encontrada em `.claude/settings.local.json` (do repositório git e da pasta), `.claude/settings.json` da pasta e `settings.json` de `~/.claude` (ou de `CLAUDE_CONFIG_DIR`). Num submódulo, ou com `git init --separate-git-dir`, o `settings.local.json` da raiz do repositório não é procurado, só o da pasta: um `.git` que aponta para outro lugar poderia ser forjado. Desses arquivos o Palco só usa a chave `statusLine`. Sem statusline sua, a linha fica vazia; o Claude Code esconde algumas dicas do rodapé quando existe uma statusline.

O Palco não acrescenta nada quando o comando já traz `--settings`, `--bare`, `--safe-mode` ou `--restricted`, ou quando `CLAUDE_CODE_SAFE_MODE` ou `CLAUDE_CODE_SIMPLE` está definida. Com `--setting-sources`, só as fontes pedidas são procuradas.

### Tarefas

O card mostra `3/7` na linha do estado, e a aba Geral mostra o que foi feito (✓) e o que falta (○). Sem tarefas, nada aparece. A contagem é da lista inteira; os nomes param em 100. No Claude Code as tarefas continuam depois de `/clear` e da compactação, e recomeçam em qualquer outra troca de conversa. No Claude Code, se um aviso vier sem identificador, ou falar de uma tarefa que o Palco não viu ser criada (como numa conversa retomada), a contagem e a lista somem: ele não adivinha. No Codex a contagem vem do título e a lista, do arquivo da conversa; quando as duas não batem, só a contagem aparece.

### No card

- O modelo, como o Claude Code o chama.
- `ctx`: barra, percentual e tokens usados; a barra fica âmbar a partir de 70%. O percentual é o `used_percentage` que o Claude Code informa: com a compactação automática ligada ele é sobre a janela de compactação, e por isso o âmbar avisa antes de compactar. O total da janela do modelo aparece (`34% 68k/200k`) só quando bate com o percentual; caso contrário, só os tokens usados (`8% 56k`). Se o Claude Code não mandar o percentual, o Palco o calcula pelos tokens sobre a janela do modelo.
- O nome da sessão, quando houver, aparece como tema.

No Codex o tema é o título da conversa, cortado pelo Codex em 48 caracteres; modelo e contexto aparecem a partir da primeira resposta, e o percentual é conta do Palco: tokens do último uso sobre a janela do modelo. O `/status` do Codex desconta uma parte fixa, por isso difere alguns pontos.

Antes da primeira resposta, depois de `/compact` até a resposta seguinte, ou sem o relato, aparece "sem dado". O Claude Code só chama a statusline depois que você aceita a confiança na pasta, e não a chama com `disableAllHooks`. Uma statusline definida pela organização (managed settings) vale no lugar da do Palco, e o card mostra "sem dado".

### Codex

Ao abrir `codex`, pelo formulário ou por `palco -- codex`, o Palco acrescenta, logo depois de `codex`:

- `-c 'tui.terminal_title=["app-name","thread-id","thread-title","task-progress"]'` (sem `task-progress` com `tarefas = false`);
- `-c 'tools.update_plan.enabled=true'`, com `tarefas` ligada.

Os seus argumentos seguem iguais e na mesma ordem. O que o seu comando já define com `-c` ou `--config` vale no lugar da opção do Palco, e só ela deixa de ir. O `-c` do Palco substitui, só nessa sessão, o título e `tools.update_plan` dos seus arquivos. O seu `notify` não é tocado: o Palco não passa nenhum, não lê o seu `config.toml` e não recebe o texto da conversa.

O título traz o identificador da conversa, que o Codex corta nos primeiros 29 caracteres. Quando o Codex termina, fica ocioso ou espera por você, o Palco procura em `sessions/`, de `~/.codex` (ou de `CODEX_HOME`), nas pastas do dia da conversa e dos vizinhos, o único arquivo com esse começo, e lê o fim dele (até 1 MiB): modelo, uso do contexto e lista de tarefas. Sem arquivo, ou com mais de um, o card mostra "sem dado". O formato é interno do Codex: se mudar, também "sem dado". O nome das tarefas fica só em memória.

## Como desligar

Crie `~/.palco/config.toml` com:

```toml
dados_extras = false
```

Vale para as sessões abertas depois disso: a CLI abre sem opção nenhuma, o card mostra "sem dado" em modelo e contexto (e no tema, no Codex) e não há tarefas.

Para desligar só as tarefas e manter o resto:

```toml
tarefas = false
```

As CLIs abrem sem a ferramenta de tarefas ligada pelo Palco, sem o gancho e sem a contagem no título. O Palco não cria esse arquivo. Sem ele, `dados_extras` e `tarefas` são `true`; se o arquivo for inválido, vale o padrão e aparece um aviso. O arquivo não pode ser um link simbólico: o Palco recusa links dentro de `~/.palco`.
