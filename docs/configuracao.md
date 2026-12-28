# Configuração

## O que o Palco passa às CLIs

As opções abaixo valem só para a sessão que o Palco abre. Nenhum arquivo do Claude Code é escrito nem alterado, e por isso não há tela pedindo o seu ok.

### Claude Code

Ao abrir `claude`, pelo formulário ou por `palco -- claude`, o Palco acrescenta:

- `--settings '{"statusLine":{"type":"command","command":"'<caminho do palco>' statusline"}}'`, logo depois de `claude`. Os seus argumentos seguem iguais e na mesma ordem. `padding`, `refreshInterval` e `hideVimModeIndicator` da sua statusline são repetidos ali.
- A variável de ambiente `PALCO_SESSION`, com o identificador da sessão.

A cada chamada, `palco statusline`:

1. envia ao processo do Palco o nome do modelo, o uso do contexto e o nome da sessão. Nada disso é gravado em disco;
2. executa a sua statusline com a mesma entrada, por `sh -c`, e devolve a saída e o código de saída dela. Depois de 5 segundos ela é encerrada.

A sua statusline é a primeira encontrada em `.claude/settings.local.json` (do repositório git e da pasta), `.claude/settings.json` da pasta e `settings.json` de `~/.claude` (ou de `CLAUDE_CONFIG_DIR`). Num submódulo, ou com `git init --separate-git-dir`, o `settings.local.json` da raiz do repositório não é procurado, só o da pasta: um `.git` que aponta para outro lugar poderia ser forjado. Desses arquivos o Palco só usa a chave `statusLine`. Sem statusline sua, a linha fica vazia; o Claude Code esconde algumas dicas do rodapé quando existe uma statusline.

O Palco não acrescenta nada quando o comando já traz `--settings`, `--bare`, `--safe-mode` ou `--restricted`, ou quando `CLAUDE_CODE_SAFE_MODE` ou `CLAUDE_CODE_SIMPLE` está definida. Com `--setting-sources`, só as fontes pedidas são procuradas.

### No card

- O modelo, como o Claude Code o chama.
- `ctx`: barra, percentual e tokens usados; a barra fica âmbar a partir de 70%. O percentual é o `used_percentage` que o Claude Code informa: com a compactação automática ligada ele é sobre a janela de compactação, e por isso o âmbar avisa antes de compactar. O total da janela do modelo aparece (`34% 68k/200k`) só quando bate com o percentual; caso contrário, só os tokens usados (`8% 56k`). Se o Claude Code não mandar o percentual, o Palco o calcula pelos tokens sobre a janela do modelo.
- O nome da sessão, quando houver, aparece como tema.

Antes da primeira resposta, depois de `/compact` até a resposta seguinte, ou sem o relato, aparece "sem dado". O Claude Code só chama a statusline depois que você aceita a confiança na pasta, e não a chama com `disableAllHooks`. Uma statusline definida pela organização (managed settings) vale no lugar da do Palco, e o card mostra "sem dado".

## Como desligar

Crie `~/.palco/config.toml` com:

```toml
dados_extras = false
```

Vale para as sessões abertas depois disso: a CLI abre sem opção nenhuma e o card mostra "sem dado" em modelo e contexto. O Palco não cria esse arquivo. Sem ele, `dados_extras` é `true`; se o arquivo for inválido, vale o padrão e aparece um aviso. O arquivo não pode ser um link simbólico: o Palco recusa links dentro de `~/.palco`.
