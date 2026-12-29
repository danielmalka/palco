# ADR-003 · A janela pede o conjunto de sessões à vista; o processo manda um quadro por sessão e guarda a divisão sem interpretá-la

| Campo | Valor |
|---|---|
| Status | aceito |
| Data | 2026-12-29 |
| Decisor | dono, 2026-12-29 |
| Origem | T-034, issue #16 e o comentário do dono nela (2026-12-29); a issue #19 (até 4 painéis) vem depois |
| Reversibilidade | cara no protocolo (o processo antigo continua vivo depois de atualizar); barata na tela |

Marcas: **[F]** lido no código em `0bdd798`; **[H]** hipótese. Nada tinha sido executado quando o ADR foi escrito. O número segue o `docs/adr/` do repositório, onde o ADR-002 é o da biblioteca de emulação.

## 1. Contexto

- Pergunta: quem sabe o que está dividido, e o que muda no protocolo para mostrar mais de uma sessão?
- [F] `client.shown` é uma sessão só; `show` a troca e a redimensiona (`internal/session/client.go:24`, `handle.go:316-339`).
- [F] Tecla, colagem, mouse e `frame` já levam o ID da sessão. O que falta é o conjunto à vista, não o endereço.
- [F] Na tela, tudo o que chega ao programa passa por `m.sel` (`internal/ui/model.go:354`).
- [F] Campo desconhecido é ignorado; número de protocolo diferente impede a janela de abrir (`internal/session/connect.go:59`). Subir o número deixaria o dono sem acesso às sessões vivas até encerrá-las.
- [F] O primeiro `show` sai assim que tamanho e cores são conhecidos, mesmo na aba Geral (`model.go:315-337`). A divisão guardada precisa chegar antes dele, ou ele a apaga.

## 2. Opções consideradas

| Dimensão | A · `show` leva o conjunto inteiro | B · mensagens de abrir, mover e fechar painel | C · uma conexão por painel | D · como está |
|---|---|---|---|---|
| Protocolo | 3 campos, nenhum tipo novo | 3 tipos novos ou mais | muda "uma janela por vez" | nada |
| Estado | a janela decide, o processo obedece | dos dois lados, podem divergir | vários clientes por janela | - |
| Reconectar | repetir o último `show` | refazer a sequência | refazer cada conexão, sem ordem entre elas (F-015) | - |
| Janela antiga | já funciona: conjunto de uma | precisa de regra à parte | o `hello` derruba as outras (F-006) | - |
| Até 4 painéis | mesma mensagem | mesma mensagem | mais conexões | - |

## 3. Decisão

Escolhida: **A**. Motivo decisivo: o pedido é o estado inteiro, então repetir é seguro e a janela antiga é o caso de uma sessão. B perde pela divergência de estado; C, por contrariar F-006 e a regra de uma janela; D não atende a issue. Preferência declarada: nenhuma.

### 3.1 Protocolo (`Version` continua 2)

| Mensagem | Campo novo | Regra |
|---|---|---|
| `show` | `beside`: lista de `{id, cols, rows}` | as sessões à vista são `id` mais `beside`, e só elas. Ausente: só `id`, como hoje. Cores valem para todas |
| `show` | `layout`: texto de até 1 KB | o processo guarda e devolve, sem ler. Ausente: apaga o guardado |
| `sessions` | `panes`: número | quantas sessões o processo mostra de uma vez. Ausente: uma (processo antigo) |
| `sessions` | `layout` | o último guardado |

- O processo anuncia e aceita **4** desde já; a janela usa 2. Custa uma constante e um caso de teste, e evita encerrar as sessões de novo quando a #19 chegar.
- O processo não sabe de foco, direção nem proporção. `id` é qualquer sessão viva à vista, a do foco quando estiver viva.
- Validação antes de aplicar qualquer parte: tamanhos (1 a 1000), total até 4, IDs sem repetição, tamanho do `layout`. Falhou: `error` com o `id` da mensagem e nada muda.
- Sessão de `beside` que acabou de terminar: `error` com o ID dela, e as outras valem.
- Exemplo de sucesso: `{"type":"show","id":"A","cols":60,"rows":35,"beside":[{"id":"B","cols":60,"rows":35}],"layout":"…"}` → um `frame` de A e um de B; depois, só da que mudar.
- Exemplo de falha: o mesmo com `beside` repetindo A → `{"type":"error","id":"A","text":"…"}`; continua à vista o que estava.

### 3.2 Processo
- `client.shown` vira conjunto, com a marca de mudança **por sessão**: painel parado não é reenviado. O limite de 16 ms continua por rodada, com um `frame` por mensagem.
- `show` só redimensiona a sessão cujo tamanho mudou, como hoje. A do foco vem primeiro.
- O `layout` fica na memória do servidor, não no `client`: sobrevive ao fechar a janela, some com o processo e nunca vai ao disco. Só a janela atual grava, conferido sob `server.mu`, para a que está sendo substituída não sobrescrever.
- **"Não está olhando":** `watch` não muda. `looking(s)` passa a ser: `watching` é a própria `s`, **ou** `watching` não está vazio e `s` está à vista. Continua valendo quando a sessão do foco já terminou. `needsYou` continua avisando sempre, como hoje.

### 3.3 Janela
- **Estado:** uma lista ordenada de painéis (ID e proporção), a direção e o foco. `m.sel` continua sendo a sessão em foco; assim, teclas, colagem e eventos de foco seguem sem mudança. Nunca há painel vazio nem a mesma sessão em dois (um pseudoterminal só tem um tamanho).
- **Uma função** dá a área de cada painel; desenho, cursor, mouse, `show`, `open` e `resume` usam só ela.
- **Dividir, atalho e botão:** o botão `Dividir` fica na ponta direita do cabeçalho da sessão (linha 2, onde o protótipo mostra modelo, projeto e contexto), também em 80 colunas: ele reserva o lugar antes, e o contexto some se não couber. Botão e atalho `d` chamam a mesma função, que abre a escolha da direção: setas ou clique em direita, esquerda, em cima e embaixo; em janela estreita, só as duas últimas. O protótipo não tem essa tela: o dono vê a imagem antes da entrega. Com dois painéis, `Desfazer` ocupa o lugar de `Dividir` (resposta 2), e o atalho `d` só avisa que o limite é dois.
- **O que entra no painel:** escolher a direção abre "nova sessão" com a pasta da sessão atual já marcada. Escolher ali um card ou 1-9 traz uma sessão aberta. A divisão só acontece quando a sessão chega; Esc ou falha não mudam nada. O `open` já leva o tamanho do painel.
- **Escolher outra sessão com a tela dividida:** se está à vista, o foco vai a ela; se não, troca a do painel em foco (resposta 1). Anterior e próxima pulam a que está no outro painel.
- **Fechar:** as regras de hoje valem para a sessão. O painel some e o outro ocupa o lugar, sem puxar um card vizinho. Sessão que terminou sozinha fica no painel, com o último quadro, até o dono fechá-la; a janela refaz o `show` com as vivas.
- **Mouse:** só o painel em foco recebe. O primeiro clique no outro painel apenas muda o foco e não chega ao programa; roda e movimento fora do foco são ignorados. Botão preso ao arrastar para fora continua do painel em foco (como hoje).
- **Redimensionar:** por tecla, a cada passo; arrastando a divisória, o `show` sai só ao soltar, para não redesenhar a CLI a cada coluna. Proporção entre 20% e 80%.
- **Marca do foco:** cor mais o sinal `❯`, nunca só cor. Só o painel em foco tem cursor.
- **Pouco espaço:** lado a lado que não cabe (resposta 3) é desenhado em cima e embaixo; a direção escolhida fica guardada e volta quando couber. Com menos de 5 linhas por painel, aparece só o do foco e o outro sai de `beside`: não conta como visto.
- **Reabrir:** o `layout` vem na **primeira** resposta ao `hello` e chega ao modelo antes do primeiro `show` (hoje `Connect` só repassa as sessões). A janela não confia no texto: formato desconhecido, mais de 2 painéis ou proporção inválida valem como "sem divisão"; sessão que não existe mais, ou foi para o segundo plano, sai. Ao reconectar, vale o que está na memória da janela. `palco -- <comando>` segue a regra de escolher outra sessão.
- **Atalhos:** `dividir` (`d`), `painel` (`o`, vai ao outro), `desfazer` (`u`), `aumentar` (`+`) e `diminuir` (`-`), todos configuráveis e postos depois dos atuais em `config.Actions`: numa tecla repetida, ganha a que o dono já usa.

### 3.4 Travas de `quiet.go`
| Caso | Regra |
|---|---|
| Foco mudado pelo dono por atalho | como `visit`: a repetição da tecla é ignorada, e a letra presa vai para a sessão em que foi digitada, ou se perde |
| Foco mudado por clique | como `clicked`: 600 ms sem repassar clique ao programa |
| Foco mudado por evento (sessão fechou ou foi ao segundo plano) | `m.sel` muda, então `unasked` já faz a pausa de 300 ms |
| **Novo:** a área do foco mudou por evento ou por redimensionamento da janela, mesmo sob uma tela do Palco | cliques param por 300 ms (`clickUntil`): o ponteiro pode ter ficado sobre outra coisa. Se o foco não mudou, as teclas seguem: o destino é o mesmo |
| Sessão esperada do segundo plano (`want`) | mudar o foco desiste dela e do que foi digitado para ela |
| Foco chega a um painel que espera o dono | vale o `needsOwner(m.sel)` de hoje. Nada do Palco responde |

### 3.5 Compatibilidade
| | Processo antigo | Processo novo |
|---|---|---|
| **Janela antiga** | hoje | manda `show` sem campos novos: uma sessão, e a divisão guardada é apagada |
| **Janela nova** | sem `panes`: funciona como hoje, e dividir mostra um aviso de que o processo é antigo. Nada é encerrado | divide |

Consequência para o dono: depois de instalar, a divisão só funciona quando o processo antigo sair, ou seja, com as sessões encerradas por ele uma vez.

### 3.6 Onde fica
Arquivos novos `internal/session/panes.go` (`show`, conjunto, `layout`) e `internal/ui/panes.go` (estado, áreas, `area`, `show`, `tellWatched`), com testes próprios. `model.go` (467) e `model_test.go` (494) não recebem código novo além das chamadas.

## 4. Consequências e riscos
- Mais fácil: a #19 fica só na janela. Mais difícil: toda conta de posição passa a depender do painel.
- [F, pela leitura] Um emulador travado já prende quem lê a conexão (`act` e `show` esperam `s.mu`) e segura o envio por até 2 s. Com dois painéis, isso atinge também o vizinho. Aceito; rever se acontecer em uso.
- [F] Cada linha do quadro fecha os próprios estilos e links (`renderLine` da `ultraviolet`), mas pode ser mais curta que o painel: completar com espaços. [H] Emoji composto na borda não desloca o vizinho.
- Não é necessário agora: diferença entre quadros, `layout` em disco, eventos de foco (modo 1004) ao trocar de painel, rolar o painel sem foco.

## 5. Validação
1. Processo: duas sessões recebem quadros do próprio tamanho; a parada não é reenviada; `show` sem `beside` volta a uma. Repetir com 4; recusar 5 e ID repetido sem mudar nada.
2. Aviso: com a janela em foco, o fim de qualquer painel não avisa; fora de foco ou na aba Geral, avisa.
3. Entrada: tecla, colagem, clique e roda chegam só ao painel em foco; um teste por linha da tabela 3.4.
4. Fechar e abrir a janela traz a divisão, com um só redimensionamento por sessão; um processo novo não traz.
5. Compatibilidade: a janela nova com o binário de `0bdd798` como processo, e o inverso, em `HOME` temporário. Nunca no `~/.palco` do dono.
6. Tela: 80x24, 111, 128 e 160 colunas, nos dois sentidos, com emoji, link e fundo colorido na borda.
7. Botão e atalho levam à mesma escolha e ao mesmo resultado, com o botão visível em 80 colunas.

Sinal de falha em uso: tecla no painel errado, CLI redesenhando sem parar, aviso de uma sessão que está à vista.

## 6. Documentação (na mesma PR)
| Arquivo | O que muda |
|---|---|
| `README.md` | seção nova "Dividir a tela" (botão, direções, o que entra no painel, fechar, 80 colunas, o que volta ao reabrir). Em "Atalhos": as 5 teclas, a trava de cliques e o mouse nos painéis. Em "Avisos": painel à vista conta como olhando. Em "Atualizar": dividir exige encerrar as sessões do processo antigo |
| `docs/configuracao.md` | as 5 chaves em `[atalhos]`, no exemplo e na tabela; em "Avisos fora da janela", o mesmo sentido de "olhando" |
| `AGENTS.md` | as decisões do dono de 2026-12-29 sobre a divisão, os caminhos críticos e as respostas da seção 7 |
| `docs/adr/` | este ADR, como `ADR-003-dividir-tela.md`. O ADR-001 continua valendo: em 3.2, "só da sessão mostrada" passa a ser "das sessões à vista", com uma linha apontando para cá |
| `docs/prototipo/` | nada: continua sendo o protótipo aprovado da primeira entrega |

Na tela: a aba Configurações lista `config.Actions` e pega os atalhos novos sozinha; a ajuda (`?`) tem lista fixa em `help.go` e precisa recebê-los. As duas têm de caber em 80x24.

## 7. Respostas do dono (2026-12-29)
1. **Escolher uma sessão fora da tela, com ela dividida:** troca a do painel em foco.
2. **Desfazer a divisão sem encerrar nem mandar ao segundo plano:** sim, há o atalho `u`.
3. **Largura mínima para lado a lado:** 60 colunas por painel, com a barra virando ícones quando isso fizer caber (a partir de 128 colunas; com a barra inteira, 156). Abaixo disso, em cima e embaixo.

## 8. Revisar quando
- A #19 começar: arranjos com 3 e 4 painéis e se o formato do `layout` basta.
- Duas janelas ao mesmo tempo, ou trabalho em time, entrarem em escopo.
- O quadro inteiro por painel causar atraso visível ao digitar.
