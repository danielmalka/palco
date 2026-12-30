# Tecnologia do Palco

Direção aceita pelo dono em 2026-12-27. As decisões valem pelo [AGENTS.md](../AGENTS.md). Fontes consultadas em 2026-12-27.

## Decidido
- **Go.** Versão estável atual: 1.27.5 ([go.dev/dl](https://go.dev/dl/)). O `go.mod` usa `go 1.26.0`; as bibliotecas abaixo exigem 1.26 ou mais.
- **Linux e WSL primeiro.** Windows e macOS no futuro.
- **Dados em `~/.palco`, em texto.**
- **Tela em Bubble Tea v2** (`charm.land/bubbletea/v2`). Versão v2.4.1, de 2026-12-16, licença MIT, exige Go 1.26 ([go.mod](https://github.com/charmbracelet/bubbletea/blob/v2.4.1/go.mod)). O projeto declara uso em produção e suporte a teclado, mouse e área de transferência ([README](https://github.com/charmbracelet/bubbletea/blob/v2.4.1/README.md)). A prova 1 passou sobre ela.

## Terminal embutido: `charm.land/cvt`
O `charmbracelet/x/vt` saiu da lista: o [go.mod da v0.1.2](https://github.com/charmbracelet/x/blob/vt/v0.1.2/vt/go.mod) o marca como obsoleto e indica o `charm.land/cvt`.

| | `charm.land/cvt` | `tuios.dev/vt` |
|---|---|---|
| Versão | [v1.1.0](https://github.com/charmbracelet/cvt/releases/tag/v1.1.0), de 2026-12-23 | [v0.3.3](https://github.com/Gaurav-Gosain/tuios/tree/vt/v0.3.3/vt), de 2026-11-16; a API pode mudar entre versões menores |
| Licença | Apache-2.0 | MIT |
| Uso com Bubble Tea | [exemplo oficial](https://github.com/charmbracelet/cvt/tree/v1.1.0/examples/bubbletea), da mesma equipe | citado no [README](https://github.com/Gaurav-Gosain/tuios/blob/vt/v0.3.3/vt/README.md); é o emulador do tuios |
| Redimensionar, histórico, teclado kitty | sim ([notas da v1.1.0](https://github.com/charmbracelet/cvt/releases/tag/v1.1.0)) | sim |
| Salvar e restaurar a tela (reconectar) | nada dedicado no README nem na API da v1.1.0; a tela sai como texto ANSI (`Render`) | subpacote [`snapshot`](https://pkg.go.dev/tuios.dev/vt/snapshot), feito para isso |

A tabela mostra o que cada projeto declara. Os resultados medidos estão abaixo.

**Decisão:** a `charm.land/cvt` fica no Palco. A `tuios.dev/vt` fica nos testes, para ler a tela de fora com outra biblioteca.

**Por que a `cvt`:**
- Passou em tudo. A regra do PRD (R55) só trocaria a biblioteca se a `cvt` falhasse.
- Reconectar não precisou de `snapshot`. O processo guarda o emulador na memória, e reconectar é redesenhar a tela guardada. Salvar em disco só importaria depois de reiniciar a máquina, quando a sessão já morreu e é retomada pela CLI.
- A `tuios.dev/vt` é mais leve e mais rápida. Mas não codifica teclas no modo comum e pediu mais adaptação.

**Resultados (prova 1, 2026-12-28):**
- Teste à mão, pelo dono, com a `cvt`: Tela, Cores, Teclas, Colar, Rolagem, Redimensionar, Mouse, Acentos, Reconectar e Prefixo passam com Claude Code e com Codex, no Windows Terminal e no `foot` (WSL).
- Teste automático (`tests/prova1`): os 10 itens passam com as duas bibliotecas.
- Memória no pior caso: 89 MB com a `cvt` e 23 MB com a `tuios.dev/vt`.
- Texto comum: 23 MB/s com a `cvt` e 64 MB/s com a `tuios.dev/vt`.
- Texto colorido: 28 MB/s com a `cvt` e 51 MB/s com a `tuios.dev/vt`.

**Ajustes que o Palco faz sobre a `cvt`:**
- junta caracteres cortados entre duas escritas;
- apresenta-se como terminal sem imagens;
- limita links e o tamanho do caractere;
- tira controles C1.

As duas bibliotecas não mostram overline.

## Processo em segundo plano
- Um único processo guarda todas as sessões e o emulador de cada uma. A janela recebe quadros prontos, em JSON por linha, pelo socket Unix `~/.palco/palco.sock`, acessível só ao dono. Código em `internal/session` e `internal/protocol`.
- Pseudoterminal: código próprio em `internal/platform/open.go`, só Linux. A `creack/pty`, escolha inicial, saiu em 2026-12-28 e não volta: ver [ADR-002](adr/ADR-002-biblioteca-de-emulacao.md), seção 8. Para o Windows, no futuro: [`charmbracelet/x/xpty`](https://github.com/charmbracelet/x/blob/xpty/v0.1.4/xpty/xpty.go) v0.1.4 usa o ConPTY, mas no Unix depende da `creack/pty`, então só serviria para o lado do Windows; ainda é v0.
- O histórico de rolagem é de 4.000 linhas por sessão, para limitar a memória.

## Prova 2: de onde vem cada dado (2026-12-28)

Teste feito com Claude Code 2.1.358 e codex-cli 0.180.0, abertos num pseudoterminal, sem gravar configuração. Claude: `--settings`, quase sempre com `--setting-sources project,local`. Codex: só `-c`.

### Achado principal

Claude Code 2.1.358 e codex-cli 0.180.0 publicam o estado na própria saída do terminal, pelo Program Status Protocol (OSC 7501). Especificação: [superlogical.com/rex/docs/build/program-status](https://www.superlogical.com/rex/docs/build/program-status). O Palco lê esse protocolo com `tuios.dev/progstatus` v0.1.0 (licença MIT).

- O Claude só publica depois que o terminal responde à consulta `OSC 7501 ; ?`. A resposta testada foi devolver a própria consulta na entrada da CLI. Sem resposta, só a consulta aparece.
- O Codex publica sem consulta.

Campos vistos: `state` (`idle`, `working`, `done`, `blocked`, `clear`), `app`, `kind=permission`, `id` e `title` (base64; tarefa em segundo plano e subagente, só no Claude), `progress` (percentual de tarefas, só no Claude) e `msg` (base64, só no Claude: frase curta durante `working`; ferramenta e alvo durante `blocked`).

### As 22 células

Confirmado = confirmado em execução.

| Dado | Claude Code 2.1.358 | Codex 0.180.0 |
|---|---|---|
| Modelo | Confirmado. Statusline `model.id` e `model.display_name`; `SessionStart.model`. Na abertura e a cada resposta. | Confirmado. Arquivo de sessão `turn_context.model`, a cada pedido. |
| Contexto | Confirmado. Statusline `context_window.used_percentage` e `context_window_size`. A cada resposta. | Confirmado. Arquivo de sessão `token_count.info.last_token_usage` e `model_context_window`, a cada chamada ao modelo. O percentual é calculado pelo Palco. |
| Trabalhando e ocioso | Confirmado. OSC 7501 `state`; hooks `UserPromptSubmit`, `Stop` e `Interrupt`. | Confirmado. OSC 7501 `state`; arquivo de sessão `task_started`, `task_complete` e `turn_aborted`. |
| Precisa de você | Confirmado. OSC 7501 `blocked:kind=permission` e hook `PermissionRequest` chegam juntos, até ~0,2 s antes ou junto da tela. `Notification` (`notification_type=permission_prompt`) e OSC 9 chegam só ~6 s depois. | Confirmado. OSC 7501 `blocked:kind=permission`, OSC 9 e título `Action Required`, no mesmo milissegundo, junto da tela. |
| Frase do tema | Confirmado. Título OSC 0; statusline `session_name`. Aparece segundos após o primeiro pedido. | Confirmado. Título OSC 0 com `thread-title` (opção `tui.terminal_title`). Primeiro o começo do pedido, segundos depois o tema. |
| Tarefas | Confirmado só com `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` no ambiente. `PostToolUse` de `TaskCreate` (`subject`) e de `TaskUpdate` (`taskId`, `status`); hooks `TaskCreated` e `TaskCompleted`; OSC 7501 `progress`. | Confirmado só com `-c tools.update_plan.enabled=true`. Título `Tasks 1/3`; lista (`step`, `status`) na entrada de `update_plan` no arquivo de sessão. |
| Diff pendente | Confirmado. `PermissionRequest.tool_input`: `file_path`, `old_string`, `new_string`. Chega antes da resposta. Sem números de linha. | Confirmado. Arquivo de sessão: `custom_tool_call.input` com `apply_patch` (texto do patch dentro de código). Antes da resposta. Sem números de linha. |
| Comando pendente | Confirmado. `PermissionRequest.tool_input.command`. | Confirmado. Arquivo de sessão: `exec_command` com `cmd` e `workdir`; OSC 9 traz o comando. |
| Resumo do que vai ser feito | Confirmado só para comando: `tool_input.description`. Em edição não há dado, porque o campo não existe. | Confirmado só para comando: `justification`, e só com pedido de escalada. Em edição não há dado: a tela só traz um texto fixo. |
| Última frase antes do pedido | Confirmado. Transcrição (`assistant`, bloco `text`), já gravada com o pedido pendente; OSC 7501 `msg`. | Confirmado. Arquivo de sessão, mensagem `assistant` com `phase=commentary` antes da chamada. Só quando o modelo escreve uma. |
| Retomar a conversa | Confirmado. `session_id` nos hooks, na statusline e no texto de saída; `--resume <id>`; `SessionStart.source=resume` com o mesmo id e tarefas mantidas. | Confirmado. `notify.thread-id`, `session_meta.id` e texto de saída; `codex resume <id>`. |

### Transições de estado

| Passagem | Claude Code (OSC 7501 / hooks) | Codex (OSC 7501 / arquivo de sessão) |
|---|---|---|
| abertura para ocioso | `idle` / `SessionStart` | `blocked` `id=startup/trust` (tela de pasta), `clear`, `idle` |
| ocioso para trabalhando | `working` / `UserPromptSubmit` | `working` / `task_started` |
| trabalhando para precisa de você | `blocked` / `PermissionRequest` | `blocked` / sem evento próprio (só a chamada pendente) |
| precisa de você para trabalhando (aprovar) | `working` / só `PostToolUse`, depois da ferramenta | `working` / sem evento próprio |
| precisa de você para ocioso (recusar) | `idle` / `Interrupt` (sem `PermissionDenied` nem `Stop`) | `working` e logo `idle` / `turn_aborted` |
| trabalhando para ocioso (terminar) | `done` / `Stop` | `done` / `task_complete`, `notify` |
| trabalhando para ocioso (Esc) | `idle` / `Interrupt` | `idle` / `turn_aborted` |
| saída | `clear` / `SessionEnd` | `clear` |

- Recusa no Claude: opção "No". No Codex: Esc (mesmo item da opção 3).
- `ls` sozinho não pediu aprovação em nenhuma das duas. A aprovação de comando foi testada com `touch`.
- Claude, segundo plano: `working` com `id` e `title`; `clear` com o mesmo `id` ao acabar; `done` só no fim. `Stop.background_tasks` lista o que roda. O aviso de fim abre uma resposta nova (`UserPromptSubmit`). `SubagentStop` dispara após quase toda resposta, sem `SubagentStart`: não serve para contar subagentes.
- Codex, subagente: cria outro arquivo de sessão. O estado do principal foi `working` e `done`, sem `id`. O `done` veio com o `sleep` ainda rodando ou recém-acabado: não usar para saber de segundo plano.

### Como o Palco coleta em cada CLI

Nenhum arquivo de configuração muda. Tudo entra pela linha de comando ou pelo ambiente na abertura.

**Claude Code.** O que o Palco precisa passar, por dado:

| Dado | O que o Palco passa |
|---|---|
| Estado, precisa de você, tema, percentual de tarefas | nada: só responder à consulta OSC 7501 |
| Diff, comando, descrição, identificador, transcrição | hooks `SessionStart` e `PermissionRequest` |
| Modelo e contexto ao vivo | `statusLine` |
| Contagem e lista de tarefas | variável de ambiente; hooks `PostToolUse` para `TaskCreate` e `TaskUpdate` |

- A variável de tarefas entra pelo ambiente, não pelo `env` do `--settings`. Sem ela, a ferramenta de tarefas não aparece, nem com todas as fontes.
- Testado com todas as fontes (sem `--setting-sources`), com hooks e statusline falsos em `.claude/settings.local.json`:
  - Hooks somam: os do `--settings` e os locais rodaram (`SessionStart`, `PermissionRequest`, `Stop`).
  - Statusline substitui: a do `--settings` tomou o lugar da local. Sem `statusLine` no `--settings`, a local apareceu.
  - O OSC 7501 funcionou com todas as fontes.
- Para não perder a statusline do dono, o Palco encadeia: lê a statusline em vigor e a chama com a mesma entrada. O kit fez esse encadeamento com uma statusline falsa. A regra R49 não se aplica ao que foi testado.

**Codex.** O Palco pega estado, tema e contagem pela saída do terminal, e o resto pelo arquivo de sessão. Sem hooks. Opções passadas com `-c` na abertura: `tui.terminal_title`, `tui.notifications`, `tui.notification_method="osc9"`, `tui.notification_condition="always"`, `tools.update_plan.enabled=true` e `notify`. O `notify` substitui o do usuário, só nesta sessão.

Sim para estado, precisa de você, tema, contagem de tarefas, comando (OSC 9), modelo, contexto, diff, justificativa, última frase e identificador. Ressalva: diff, justificativa e lista de tarefas saem de um código dentro de `custom_tool_call.input`, formato interno e frágil. Se a leitura falhar, mostrar "sem dado". O id da sessão vem no `notify` (só ao fim da primeira resposta) ou no título, antes do tema.

**Decisões do dono (2026-12-28):**
- As opções entram na abertura, sem tela de ok.
- A ferramenta de tarefas vem ligada e pode ser desligada.

### Limites

- A resposta à consulta OSC 7501 não veio de documentação lida: foi inferida por tentativa. Uma atualização pode mudar. OSC 7501 vazio por alguns segundos após abrir deve virar "sem dado".
- Um só modelo por CLI nas aprovações (`haiku`; `gpt-6-luna` com esforço `low`). Outros modelos podem nomear as ferramentas de outro jeito.
- Não testados: aprovação dentro de subagente, pergunta ao usuário, plano do Claude, MCP, compactação, edição de vários arquivos, comando longo (corte em `msg` e OSC 9), "sempre permitir" e reabrir com aprovação pendente.
- Codex: a política `untrusted` não existe em 0.180.0 (só `on-request` e `never`). O teste usou `on-request` com `-s read-only`.

## Aviso com a janela fechada (provado em 2026-12-28, WSL2)

Um processo solto (`setsid`, sem terminal, só com `HOME` e `LANG` no ambiente, sem `WSL_INTEROP`), depois de fechado o pseudoterminal que o iniciou, chamou `/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe` por caminho absoluto. A notificação saiu (o Windows respondeu `Enabled` e ela constava na central de notificações). Ela usa o identificador de aplicativo do próprio PowerShell: nada foi instalado nem registrado.

- `detachedEnv` não mudou. O aviso aponta `WSL_INTEROP` para `/run/WSL/1_interop`, o socket do init da distribuição, que não depende do terminal de nenhuma janela.
- A primeira chamada sem `WSL_INTEROP` falhou uma vez (`UtilAcceptVsock: accept4 failed 110`) e as nove seguintes passaram. Por isso o Palco tenta uma segunda vez quando o comando falha.
- Não provado: fechar de fato a janela do Windows Terminal que iniciou o processo, o som, e o caminho do Linux (`notify-send` e tocadores não existiam no ambiente da prova).

## Avisos no WSL (2026-12-28)

**Como o aviso sai** (`internal/platform/notify.go`): o processo chama o PowerShell por caminho absoluto, com um script fixo. O texto vai pela entrada padrão, então nenhum nome de projeto é lido como código. `WSL_INTEROP` aponta para `/run/WSL/1_interop`, quando existe.

**Provado:** a notificação foi entregue com o terminal de origem fechado. A ponte com o Windows pode falhar: por isso o Palco repete a chamada na hora e, se ainda falhar, tenta de novo, com intervalos crescentes, por até 2 minutos (`internal/session/notify.go`), enquanto o aviso ainda fizer sentido.

**Não provado:** o som e o caminho do Linux com `notify-send`.
