# ADR-001 · Um processo em segundo plano guarda as sessões e o emulador; a tela só recebe quadros prontos

| Campo | Valor |
|---|---|
| Status | aceito |
| Data | 2026-12-27 |
| Decisor | dono, 2026-12-27 |
| Origem | PRD-001 (2.2, 2.3, R22 a R29, R40 a R46, R48, R55) |
| Reversibilidade | cara: tela, protocolo, histórico e avisos dependem dela. A biblioteca de pseudoterminal (3.4) é barata e local |

Marcas: **[F]** fato lido na fonte; **[H]** hipótese; **[P1]** só a prova 1 confirma. Nada foi executado.

## 1. Contexto

- Pergunta: quem é o dono do pseudoterminal (PTY) e do estado da tela da CLI quando a janela não existe?
- Forças que separam as opções:
  - Com a janela fechada, a CLI continua escrevendo e perguntando coisas ao terminal. Alguém precisa ler e responder.
  - R48 exige aviso com a janela fechada. Logo, algum processo do Palco fica vivo de qualquer forma.
  - R55 pode trocar a biblioteca de emulação. A troca deve atingir um lugar só.
  - [F] A `cvt` não tem snapshot. O `Write` dela trava se ninguém lê as respostas do emulador (README).

## 2. Opções consideradas

| Dimensão | A · um processo, emulador nele, quadros | B · um processo por sessão | C · um processo, bytes crus, emulador na tela | D · tmux por baixo |
|---|---|---|---|---|
| Complexidade | um servidor, um protocolo | igual a A, mais descoberta e um agregador | menor no processo; reconexão difícil | sem servidor próprio, mas com duas emulações em série |
| Reconectar | redesenhar o estado que está na memória | igual a A | repetir todos os bytes ou ter snapshot | redesenho do tmux |
| Consulta sem tela | respondida | respondida | sem resposta; a CLI pode travar | respondida pelo tmux |
| Operar | um processo; se cair, caem todas as sessões | a queda atinge uma sessão | igual a A | dependência externa |
| Dados | um só escritor em `~/.palco` | vários escritores no mesmo histórico | um escritor | um escritor |
| Segurança | um socket | um socket por sessão | um socket; bytes crus chegam à tela | socket do tmux |

"Manter como está" não existe: não há código.

## 3. Decisão

Escolhida: **A**. Motivo decisivo: R48 e a aba Geral já pedem um processo vivo que conheça todas as sessões; com o emulador nele, reconectar vira redesenhar.

### 3.1 Processo
- **Quantos:** um por usuário, no mesmo binário `palco`, por um subcomando interno.
- **Quem inicia:** a tela, quando não consegue conectar. Ele nasce em sessão própria do sistema (`setsid`), sem terminal, e um arquivo de trava impede dois ao mesmo tempo. [F] O herdr do dono roda assim nesta máquina (um `herdr server`, sem terminal, no ar há 10 dias).
- **Quando termina:** quando não há sessão viva nem tela conectada, ou ao receber SIGTERM.
- **Ambiente:** as variáveis da CLI vão no pedido de abrir, vindas da tela. O processo não usa as dele, que envelhecem, e nunca as grava (R44).
- **Se cair:** os PTYs fecham e as CLIs recebem SIGHUP; em geral, terminam [P1]. Sobram a lista de sessões e o histórico em disco. Perdem-se a tela, a rolagem e o trabalho em curso na CLI. A tela avisa, inicia outro processo e mostra as sessões como interrompidas, **pelo mesmo caminho de R25**. Nada é retomado sozinho (R26).
- **Para isso valer:** a lista é gravada ao abrir e a cada mudança, não no fim. A saída de uma CLI não pedida pelo dono só vai para o disco como "terminou" após 5 s. Se a máquina desligar nesse intervalo, o registro fica "aberta", como A21 pede. Sem isso, o desligamento encerra as CLIs primeiro e a lista sai vazia [H, testar na primeira entrega].
- **Isolamento:** um `panic` ao tratar uma sessão é contido, encerra só aquela sessão e a marca como interrompida.

### 3.2 Emulador e tráfego
- **O emulador vive no processo.** O que trafega é o **quadro**: linhas de texto já com estilo, cursor e posição da rolagem. Só das sessões à vista (antes, só da mostrada; [ADR-003](ADR-003-dividir-tela.md)), sempre inteiro. Quadro atrasado é substituído pelo mais novo; a tela lenta nunca segura a CLI.
- Por que não bytes: ver C. Por que não células: exigiriam serializar tipos da biblioteca, e o Bubble Tea já recebe texto com estilo [F: `View.Content`].
- **Reconectar:** a tela conecta, pede a sessão e recebe um quadro inteiro. A hipótese do despacho se sustenta no desenho; a fidelidade do quadro é [P1].
- **Rolagem:** fica no processo. [F] Na `cvt`, `Render` ignora a rolagem e só `Draw` a respeita: o adaptador usa `Draw` sempre. [F] O padrão é 10.000 linhas. [H] Até cerca de 130 MB por sessão no pior caso (120 colunas, 112 bytes por célula): a prova mede e, se passar de 100 MB, reduz.
- **Redimensionar:** com a janela fechada, vale o último tamanho. Ao mostrar a sessão, a tela manda o tamanho; o processo só redimensiona se mudou.
- **Consultas:** só o emulador do processo responde. A tela informa as cores reais do terminal de fora ao abrir e ao mostrar. [F] Sem isso, a `cvt` responde fundo preto e texto branco.
- **Fila obrigatória** entre as respostas do emulador e a escrita no PTY. [H, pela leitura] Sem ela, uma consulta durante uma colagem grande pode travar os dois lados.
- **Teclas, colagem e mouse** trafegam como evento, não como bytes: a codificação depende de modos que só o emulador conhece. A tela retira o prefixo e converte a posição do mouse para a área da CLI. Na roda, o processo decide: se a CLI pediu mouse, ou está em tela alternativa, vai para ela; senão, rola o histórico.
- **Troca de biblioteca:** um adaptador por biblioteca, só no processo. [F] A `tuios.dev/vt` tem `Render`, `Resize`, `SendMouse` e `TakeResponses`, mas codifica teclas por funções soltas, e não achei rolagem de visão na parte lida da página: o adaptador dela cobre isso. O `snapshot` não é necessário.

### 3.3 Transporte e proteção
- Socket Unix em `~/.palco/palco.sock`, uma mensagem JSON por linha. Pasta 0700, socket 0600. Se a pasta for de outro usuário, o Palco não abre; se a permissão for mais larga, ele a corrige.
- [F] No Linux, conectar exige escrita no socket e respeita a permissão da pasta (`unix(7)`). Isso cumpre R29 sem senha nem checagem extra.
- Fora de `XDG_RUNTIME_DIR` porque o sistema pode apagar essa pasta no logout com o processo ainda vivo [H].
- Porta aberta para depois: chamadas de sistema (PTY, `setsid`, trava, permissão) num só componente; regra de CLI fora do emulador e do protocolo; a tela só conhece a conexão, nunca PTY ou arquivo de sessão; toda sessão tem identificador aleatório próprio, usado também no histórico.

### 3.4 Pseudoterminal
- `creack/pty` v1.1.24, usada só no componente de plataforma, atrás de abrir, ler, escrever, redimensionar, esperar e fechar.
- Desempate com a `xpty` v0.1.4: no Linux ela usa a própria `creack/pty`. O ganho é só o Windows, fora de escopo. Ela ainda é v0 e deixa aberta no pai a ponta da CLI, que precisa ser fechada à mão [F: exemplo `snapshot` da `cvt`]. No Windows, a `xpty` entra nesse mesmo componente.

### Descartadas
- **B**: precisaria de um agregador para R48 e a aba Geral, ou seja, o processo de A mais os outros. A contenção de `panic` cobre boa parte do ganho.
- **C**: a `cvt` não tem snapshot, repetir bytes cresce sem limite e responde consultas antigas de novo, e sem tela ninguém responde.
- **D**: R48 ainda exigiria um processo próprio, e outra emulação no meio arrisca cores, teclas e mouse da prova 1.
- **Serviço do systemd** para iniciar: [F] a Microsoft diz que serviços do systemd não mantêm o WSL vivo.

Preferência declarada: JSON em vez de `gob`, para poder ler o tráfego ao depurar.

Não é necessário agora: TCP, autenticação, várias telas ao mesmo tempo, diferença entre quadros, salvar tela em disco, imagens, troca do processo sem encerrar sessões.

## 4. Consequências

- Fica mais fácil: reconectar, avisar com a janela fechada, trocar de biblioteca e manter bytes crus da CLI longe do terminal do dono.
- Fica mais difícil: depurar dois processos; atualizar o Palco com sessões vivas (resposta D3, seção 5).
- Risco aceito: qualquer programa do mesmo usuário, inclusive um agente numa sessão, alcança o socket e poderia digitar em outra. R29 protege contra outros usuários, não contra isso. É a mesma exposição do tmux.

### Componentes
| Componente | Faz | Não conhece |
|---|---|---|
| Tela | Bubble Tea, barra, prefixo, desenha o quadro | PTY, biblioteca de emulação |
| Protocolo | tipos das mensagens e leitura/escrita na conexão | regras de sessão |
| Processo | sessões, conexões, único escritor da lista e do histórico | desenho das telas |
| Emulador | interface única e um adaptador por biblioteca | socket, CLI específica |
| Plataforma | PTY, iniciar solto, trava, permissões | sessões |

### Contratos entre componentes
| Junção | Dados | Erro e prazo | Dono do estado |
|---|---|---|---|
| Tela → Processo: `ola` | número do protocolo, versão → lista de sessões | 2 s sem resposta: a tela diz que o processo não responde e não inicia outro | processo |
| Tela → Processo: `abrir` | comando e argumentos, pasta, ambiente, tamanho, cores → identificador | erro com texto; nenhuma sessão é criada | processo |
| Tela → Processo: `mostrar` | identificador, tamanho, cores → quadro inteiro e os seguintes | identificador desconhecido: erro | processo |
| Tela → Processo: `tecla`, `colar`, `mouse`, `foco`, `rolar` | identificador e evento | sem resposta; sessão encerrada: ignora | emulador |
| Tela → Processo: `encerrar` | identificador | SIGHUP ao grupo; SIGKILL após 5 s | processo |
| Processo → Tela: `quadro`, `sessao`, `encerrada`, `substituida` | linhas, cursor e rolagem; estado e título já limpos (R12); código de saída | conexão fechada: a tela avisa e tenta conectar | processo |
| Processo → Emulador | saída da CLI, evento, tamanho, cores → quadro, respostas, título | `panic` contido por sessão | emulador, com acesso serializado por sessão |

Compatibilidade: campo novo é ignorado por quem não o conhece; mudança que quebra aumenta o número do protocolo. `ola` e `encerrar` não mudam de forma.

## 5. Validação

A prova 1 constrói, **para ficar**: processo solto, socket com permissão, protocolo (`ola`, `abrir`, `mostrar`, eventos, `quadro`, `encerrar`), PTY e os dois adaptadores. **Descartável:** barra fixa ao lado, escolha da sessão por argumento, roteiro e medições. **Fica fora:** lista em disco, histórico, configuração, avisos, dados das CLIs. Tela e emulador no mesmo processo não valem como evidência de "Reconectar".

"Reconectar" passa quando, por biblioteca, CLI e terminal:
1. Com a CLI parada, o quadro antes de fechar e o de depois de voltar são idênticos, inclusive cursor e rolagem até a primeira linha.
2. A CLI trabalha com a janela fechada e o que chegou aparece, sem falha nem repetição.
3. Um programa de teste pergunta a posição do cursor sem tela conectada e recebe resposta.
4. Voltar com outro tamanho redesenha a CLI sem resto de texto.
5. Vale para fechar a janela, `kill -9` na tela e queda de SSH. No WSL, vale também com todas as janelas fechadas por 5 minutos. [F] O `.wslconfig` do dono já tem `vmIdleTimeout=-1`; em outra máquina o WSL pode desligar, e o README deve dizer isso.
6. Outro usuário não conecta; `kill -9` no processo não deixa CLI órfã.

Sinal de falha em uso: memória do processo crescendo sem parar, atraso ao digitar, dois processos vivos.

### Respostas do dono (2026-12-27)
1. **Abrir o Palco numa segunda janela (D2).** Resposta: aprovada, conforme a recomendação: a nova assume e a antiga mostra "aberto em outra janela". Consequência: uma janela por vez; resolve a conexão caída que ainda parece viva. Mostrar nas duas exige decidir de quem é o tamanho.
2. **Atualizar o Palco com sessões vivas (D3).** Resposta: aprovada, conforme a recomendação: se a versão nova não falar com o processo antigo, a tela avisa e deixa o dono encerrar as sessões e retomá-las depois, ou voltar mais tarde; nunca encerra sozinha. Consequência: algumas atualizações interrompem sessões. Evitar isso custa um mecanismo de troca a quente, fora desta entrega.

## 6. Revisar quando
- A prova 1 reprovar "Reconectar" nas duas bibliotecas, ou o quadro inteiro causar atraso visível.
- O processo cair mais de uma vez nas duas semanas de uso (reabre a opção B).
- O trabalho em time ou o Windows entrar em escopo (transporte, autenticação, `xpty`).

## 7. Referências
- `../prd/PRD-001-terminal.md`, `../tecnologia.md`, `../../AGENTS.md` (repositório do Palco; caminhos relativos a `docs/adr/`).
- `cvt` v1.1.0: `README.md`, `emulator.go` (`Render`, `Draw`, `Resize`, `Write`), `safe_emulator.go`, `osc.go`, `examples/snapshot/main.go`. Bubble Tea v2.4.1: `tea.go` (`View`).
- <https://github.com/creack/pty/tree/v1.1.24>, <https://github.com/charmbracelet/x/blob/xpty/v0.1.4/xpty/xpty.go>, <https://pkg.go.dev/tuios.dev/vt@v0.3.3> (lida em parte).
- <https://man7.org/linux/man-pages/man7/unix.7.html>, <https://learn.microsoft.com/en-us/windows/wsl/systemd>.

## Resultado da prova 1 (2026-12-28)

- **Histórico:** 4.000 linhas por sessão, não as 10.000 do padrão.
- **Memória:** pior caso medido de 89 MB por sessão, dentro do teto de 100 MB, com o coletor de lixo do Go em 40%.
- **Queda do processo:** com `kill -9` no processo, Claude Code e Codex terminam sozinhos.
- **Limite aceito:** um programa que ignora SIGHUP sobrevive ao fim do processo.
- **Limite aceito:** links diferentes na saída ocupam memória na proporção do texto recebido.
- **Ambiente:** o processo guarda só `HOME`, `LANG` e poucas variáveis. Não guarda o ambiente da janela.
- **Não testado:** outro usuário real, SSH e 5 minutos sem janela no WSL.
