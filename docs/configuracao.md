# Configuração

## O que o Palco passa às CLIs

As opções abaixo valem só para a sessão que o Palco abre. Nenhum arquivo do Claude Code nem do Codex é escrito nem alterado, e por isso não há tela pedindo o seu ok.

### Claude Code

Ao abrir `claude`, pelo formulário ou por `palco -- claude`, o Palco acrescenta:

- `--settings '{"statusLine":{"type":"command","command":"'<caminho do palco>' statusline"},"hooks":{…}}'`, logo depois de `claude`. Os seus argumentos seguem iguais e na mesma ordem. `padding`, `refreshInterval` e `hideVimModeIndicator` da sua statusline são repetidos ali.
- A variável de ambiente `PALCO_SESSION`, com o identificador da sessão.
- No mesmo `--settings`, os ganchos `PermissionRequest`, `PostToolUse`, `PostToolUseFailure` e `PermissionDenied` (todas as ferramentas), que rodam `'<caminho do palco>' hook`, com limite de 5 segundos. São eles que alimentam a tela de aprovação: o primeiro conta o pedido; os outros, que a ferramenta rodou, falhou ou foi negada no modo automático. Recusar a pergunta não chama gancho: o pedido sai quando a sessão deixa de esperar. Não vão quando o comando pula as permissões (`--dangerously-skip-permissions` ou `--permission-mode bypassPermissions`).
- Com `tarefas` ligada: a variável `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` (se você já definiu essa variável, vale o seu valor) e, no mesmo `--settings`, o gancho `SessionStart` e, nas sessões que pulam permissões, o `PostToolUse` só para `TaskCreate` e `TaskUpdate`.

O Claude Code soma esses ganchos aos seus, que continuam rodando. Eles não imprimem nada e sempre saem com 0: o Palco nunca responde a um pedido de aprovação. No `PermissionRequest` sem resumo, o gancho lê o fim da transcrição da conversa (até 256 KiB) para achar a última frase do agente. O pedido (comando, diff, resumo; até 256 KiB, 8 por sessão) fica só em memória no processo do Palco e sai quando a sessão deixa de esperar você.

A cada chamada, `palco statusline`:

1. envia ao processo do Palco o nome do modelo, o uso do contexto, o nome da sessão e o identificador da conversa. Em disco ficam, no [histórico](#histórico), o nome da sessão, como título, e o identificador da conversa, quando aparecem ou mudam;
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

Ao [retomar](#retomar-depois-de-reiniciar) uma conversa, o Palco acrescenta no fim `resume <id>` (no Claude Code, `--resume <id>`).

Os seus argumentos seguem iguais e na mesma ordem. O que o seu comando já define com `-c` ou `--config` vale no lugar da opção do Palco, e só ela deixa de ir. O `-c` do Palco substitui, só nessa sessão, o título e `tools.update_plan` dos seus arquivos. O seu `notify` não é tocado: o Palco não passa nenhum, não lê o seu `config.toml` e não recebe o texto da conversa.

O título traz o identificador da conversa, que o Codex corta nos primeiros 29 caracteres. Quando o Codex termina, fica ocioso ou espera por você, o Palco procura em `sessions/`, de `~/.codex` (ou de `CODEX_HOME`), nas pastas do dia da conversa e dos vizinhos, o único arquivo com esse começo, e lê o fim dele (até 1 MiB): modelo, uso do contexto e lista de tarefas. Sem arquivo, ou com mais de um, o card mostra "sem dado". O formato é interno do Codex: se mudar, também "sem dado". O nome das tarefas fica só em memória.

Quando a sessão espera por você, o Palco também procura nesse trecho as chamadas sem resposta, para a tela de aprovação: um `exec_command` ou um `apply_patch` com o valor escrito por inteiro. Com variável, laço, mais de uma ferramenta, outra chamada pendente, campo desconhecido, linha ilegível ou um começo de turno fora do trecho lido, não há pedido. O que muda como o comando roda (shell, permissões, terminal, liberação de prefixo) aparece na tela.

## Seletor de pastas

O ícone 📁 da nova sessão não tem chave de configuração nem atalho próprio. Ele aparece quando há tela gráfica (`DISPLAY` ou `WAYLAND_DISPLAY`) e um destes programas no `PATH`, ambos opcionais: `zenity`, usado primeiro, ou `kdialog`. O Palco roda o programa direto, sem shell, com a pasta inicial como argumento, e só aceita de volta uma linha com o caminho completo de uma pasta que existe, sem caracteres de controle e com até 4096 bytes.

## Copiar com o mouse

Arrastar com o botão esquerdo num painel copia o texto pela sequência OSC 52, escrita pela própria janela do Palco, sem programa externo. Não há opção para configurar. O terminal de fora precisa aceitar OSC 52 (o Windows Terminal aceita; dentro de um tmux, depende da opção `set-clipboard` dele). O Palco não recebe confirmação: "texto copiado" diz que o pedido foi enviado. O OSC 52 emitido pelas CLIs continua sem repasse.

## Histórico

O processo em segundo plano escreve em `~/.palco/history.jsonl`, com permissão 0600 numa pasta 0700, uma linha de JSON (com a pasta inteira e o nome digitado para abrir) quando a sessão abre, outra quando termina e outra quando muda o identificador da conversa ou, no Claude Code, o tema. Vale a última linha de cada sessão.

| Campo | O que é |
|---|---|
| `id` | identificador da sessão no Palco |
| `cli` | `Claude Code`, `Codex`, `OpenCode`, `Pi`, `Antigravity`, `shell` ou o nome do programa, sem argumentos |
| `project` | nome da pasta, sem o caminho |
| `title` | o tema da sessão no Claude Code, gravado quando aparece ou muda (mudanças seguidas viram uma linha só) e na linha do fim; nas outras, no shell e na linha do começo, "sem título" |
| `started`, `ended` | datas, em milissegundos desde 1970 |
| `result` | `ok` (código 0), `falhou` (outro código) ou `encerrada` (você pediu); `interrompida` só aparece na tela, calculada ao ler quando não há linha de fim, e nunca é gravada |
| `dir` | a pasta inteira em que a sessão abriu |
| `real` | para onde a pasta levava, só quando era um link |
| `run` | o nome digitado para abrir (programa ou apelido), sem argumentos. Um programa digitado como caminho vai com o caminho; um nome com espaço não é gravado |
| `thread` | o identificador da conversa do Claude Code ou do Codex, depois que ela tem resposta |
| `gen` | quando o processo em segundo plano que abriu a sessão começou |
| `resumed` | a sessão foi retomada e sai da lista |

Uma sessão sem linha de fim, deixada por um processo que já não existe (o computador desligou, por exemplo), aparece como `interrompida`. Para isso, o fim de uma CLI que saiu sem você pedir só é gravado 5 segundos depois: se o processo do Palco recebe o sinal de desligar ou morre nesse intervalo, a sessão conta como interrompida. Nada de conversa, comando, argumento, variável de ambiente, texto colado, nome de tarefa, frase de aprovação ou saída de tela é gravado. Um título ou um nome de pasta pode, por si, conter algo que você não queria guardar.

O Palco nunca apaga nem reescreve o arquivo. Para limpar o histórico, apague-o; ele volta a ser criado na próxima sessão. Uma linha quebrada é ignorada. Se o arquivo não puder ser gravado, as sessões seguem e a tela avisa. Um `history.jsonl` que seja link simbólico é recusado. A aba mostra no máximo 500 sessões, as mais novas primeiro, e avisa quando corta; a busca olha o arquivo inteiro e não diferencia maiúsculas nem acentos.

Na aba, Enter (ou o clique) numa sessão encerrada reabre o programa na mesma pasta, retomando a conversa ou começando uma nova. A sessão reaberta ganha a sua própria linha no arquivo; a antiga só muda (`resumed`) quando é uma das abertas antes de reiniciar e você retoma a conversa, e então sai daquela lista.

## Retomar depois de reiniciar

Abaixo das sessões vivas, "Segundo plano" mostra **ABERTAS ANTES DE REINICIAR**: as sessões que estavam abertas quando um processo do Palco parou (desligamento, queda ou `kill`) e que você ainda não retomou nem encerrou, as 20 mais recentes. "Encerrar" (ou `ctrl+] x`) tira o item da lista sem abrir nada. A aba Geral mostra quantas são. Nada abre sozinho.

Enter abre o mesmo nome, na mesma pasta: um apelido é lido de novo, e os argumentos digitados à mão (como `--model`) não são repetidos. Com identificador, a conversa volta (`claude --resume <id>`, `codex resume <id>`). Sem identificador, a lista avisa que "a conversa não volta" e um segundo Enter abre uma sessão nova. Isso vale para shell e outros programas, para conversa sem resposta e para sessões sem `dados_extras`. Se a pasta ou o programa não existem mais, a tela diz e o item fica na lista. A lista mostra o fim do caminho da pasta. Se a pasta não é sua, ou passou a levar a outro lugar (um link) desde a sessão, a tela mostra o caminho inteiro (e para onde o link aponta) e pede mais um Enter.

Um item fica na lista nos reinícios seguintes. Se a CLI retomada sai com erro em menos de 10 segundos (conversa recusada), ele volta. Uma sessão encerrada pela tela ou por `palco --encerrar-tudo` não entra na lista. Sem título da CLI, a linha mostra a data e a pasta.

## Avisos fora da janela

O processo em segundo plano avisa, com a janela aberta ou fechada:

- quando uma sessão passa a precisar de você: `projeto: precisa de você`, uma vez por entrada nesse estado, com pelo menos 10 segundos entre dois avisos da mesma sessão (o que cair nesse intervalo sai no fim dele, se ela ainda precisar de você);
- quando uma sessão que você não está olhando termina uma resposta, ou a CLI sai sem você pedir: `projeto: terminou`. Num shell, só a saída conta. Olhar é ter a janela em foco com a sessão na frente (com a tela dividida, qualquer uma das duas à vista); um terminal que não informa o foco conta como em foco. O término é avisado em uns 2 segundos, junto com os que acontecerem nesse tempo; depois de um aviso de término, o próximo espera completar 10 segundos, e os que acabarem até lá saem juntos (`3 sessões terminaram`), e cada sessão avisa no máximo a cada 10 segundos.

O aviso nunca leva comando nem frase da CLI.

| `notificacao` | No WSL | No Linux |
|---|---|---|
| `sistema` (padrão) | notificação do Windows, pelo `powershell.exe`, com o título "Palco"; nada é instalado nem registrado | `notify-send` |
| `som` | som "asterisco" do Windows | `canberra-gtk-play` ou `paplay` |
| `nada` | nenhum aviso | nenhum aviso |

`avisar_ao_terminar = false` desliga só o aviso de término. As duas chaves mudam também na aba Configurações e valem a partir do próximo aviso. Um aviso que falha (ou passa de 20 segundos) é tentado de novo por até 2 minutos, enquanto ainda valer; depois o Palco desiste e diz isso na tela uma vez. Sem programa para avisar, ele diz na hora. `palco --encerrar-tudo` e o desligamento não esperam nenhum aviso; sem sessão nem janela, o processo espera no máximo 5 segundos pelo que já está saindo. O modo Não Perturbe do Windows silencia a notificação sem o Palco saber.

## O arquivo de configuração

`~/.palco/config.toml`. Sem ele valem os padrões, e o Palco só o cria quando você muda algo na aba Configurações.

```toml
dados_extras = true
tarefas = true
prefixo = "ctrl+]"
notificacao = "sistema"
avisar_ao_terminar = true

[atalhos]
geral = "g"
nova = "n"
resgatar = "r"
historico = "h"
config = "c"
anterior = "k"
proxima = "j"
fechar = "x"
ajuda = "?"
sair = "q"
busca = "/"
dividir = "d"
desfazer = "u"
painel = "o"
aumentar = "+"
diminuir = "-"
```

| Chave | O que é | Padrão |
|---|---|---|
| `dados_extras` | o Palco passa opções às CLIs para mostrar modelo, contexto e tarefas | `true` |
| `tarefas` | liga a ferramenta de tarefas das CLIs; precisa de `dados_extras` | `true` |
| `prefixo` | tecla antes de todo atalho: `ctrl+` e uma letra (menos `h`, `i`, `j` e `m`, que o terminal pode entregar como Backspace, Tab e Enter), `space`, `\`, `]`, `^` ou `_` | `ctrl+]` |
| `notificacao` | como avisar fora da janela: `sistema`, `som` ou `nada` ([avisos](#avisos-fora-da-janela)) | `sistema` |
| `avisar_ao_terminar` | avisar também quando termina uma sessão que você não está olhando | `true` |
| `geral` | ir para a aba Geral | `g` |
| `nova` | nova sessão | `n` |
| `resgatar` | segundo plano | `r` |
| `historico` | histórico | `h` |
| `config` | configurações | `c` |
| `anterior` | sessão anterior | `k` |
| `proxima` | próxima sessão | `j` |
| `fechar` | fechar a sessão | `x` |
| `ajuda` | mostrar os atalhos | `?` |
| `sair` | sair sem encerrar nada | `q` |
| `busca` | buscar no histórico, sem o prefixo | `/` |
| `dividir` | dividir a tela em dois painéis | `d` |
| `desfazer` | desfazer a divisão, sem encerrar nenhuma sessão | `u` |
| `painel` | ir ao outro painel | `o` |
| `aumentar` | aumentar o painel em foco | `+` |
| `diminuir` | diminuir o painel em foco | `-` |

Cada atalho é uma tecla que escreve um caractere; maiúscula é diferente de minúscula. De `1` a `9` é fixo: escolhem a sessão.

A tela avisa quando duas ações têm a mesma tecla (então só uma delas responde) e quando o prefixo é usado por tmux, shell, Claude Code ou Codex. Um valor inválido é ignorado, com aviso, e vale o padrão daquela chave; um arquivo que não é TOML vale inteiro como padrão. `sair` e `config` com a mesma tecla voltam a `q` e `c`, para você não ficar preso.

Ao gravar pela tela, o Palco troca só a linha da chave que mudou (ou acrescenta uma), mantém comentários e chaves que não conhece, troca o arquivo de uma vez e o deixa 0600. Quando não dá para fazer isso com segurança (tabela escrita numa linha só, arquivo inválido ou link simbólico), ele não grava e diz o que editar.

Se o seu terminal não entregar o prefixo escolhido, clique na aba Configurações, ou feche a janela e edite o arquivo: as sessões continuam vivas.

## Como desligar

Na aba Configurações, ou em `~/.palco/config.toml`:

```toml
dados_extras = false
```

Vale para as sessões abertas depois disso: a CLI abre sem opção nenhuma, o card mostra "sem dado" em modelo e contexto (e no tema, no Codex) e não há tarefas.

Para desligar só as tarefas e manter o resto:

```toml
tarefas = false
```

As CLIs abrem sem a ferramenta de tarefas ligada pelo Palco, sem os ganchos de tarefas e sem a contagem no título. A tela de aprovação continua. As duas chaves também mudam na aba Configurações. Se o arquivo for um link simbólico, ele não é lido: valem os padrões e a tela avisa. Os outros arquivos de `~/.palco` não podem ser links.
