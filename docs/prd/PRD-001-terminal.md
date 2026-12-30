# PRD-001 · Palco, o terminal para conduzir sessões de agentes

| Campo | Valor |
|---|---|
| Status | entregue em 2026-12-29 |
| Responsável | dono do produto |
| Criado / atualizado | 2026-12-27 / 2026-12-28 |
| Tickets | nenhum ainda |

## 1. Problema

Quem trabalha com várias sessões de CLIs de agente ao mesmo tempo precisa entender visualmente o que acontece em cada uma. Uma barra lateral de multiplexador não basta para isso.

Falta também uma visão única do que foi feito, do que falta, do que espera aprovação e do histórico.

Antes de aprovar, o dono quer entender o que está aprovando.

## 2. Solução

O Palco é um aplicativo de terminal, escrito em Go, que roda dentro de qualquer terminal.

- À esquerda ficam as sessões, um card por sessão.
- À direita fica a aba Geral ou a CLI da sessão escolhida.
- A sessão continua em segundo plano quando a janela fecha. O dono pode retomá-la.
- A aba Geral mostra o que precisa do dono, o feito, o não feito e a atividade.
- Antes de uma aprovação, o Palco mostra o diff ou o comando explicado e leva à sessão.
- O histórico fica guardado entre dias.

Usuários: nesta entrega, só o dono. Um time em computadores diferentes é futuro.

- Tela: sim, o produto é uma interface de terminal nova.
- Mock: provou, em comportamento, o card B, as telas Geral, Sessão, Aprovar edição, Aprovar comando, Segundo plano, Histórico, Nova sessão, fechar, Configurações, vazio e 80 colunas. O card que precisa do dono pisca, e o dono aprovou esse efeito. Aprovado pelo dono em 2026-12-27. A versão final está em `docs/prototipo/`, preservada a pedido do dono como referência visual, não como base de código.
- Referências: a busca por código foi barrada por um mod do ambiente. Não há sha.
  - herdr, <https://github.com/ogulcancelik/herdr>, AGPL-3.0 ou comercial, versão 0.9.5, lido em 2026-12-27. Aproveitado: barra lateral com estado e sessão que sobrevive. Difere: não tem aba Geral, diff, comando explicado nem histórico. Não copiar código, por causa da AGPL.
  - TUIOS, <https://github.com/Gaurav-Gosain/tuios>, MIT, lido em 2026-12-27 (dados do repositório e resumos de busca). Aproveitado: caixa única de pendências e sessões que sobrevivem. Difere: é um gerenciador de janelas e responde aprovações ali. Não copiar código.

### 2.1 Fora de escopo

1. O motor que conduz as etapas do dh.
2. Trabalho em time.
3. Windows e macOS.
4. Responder a uma aprovação pela aba Geral.
5. Texto das conversas no histórico.
6. Modelo extra que escreva frase ou resumo.
7. Painel de arquivos.

### 2.2 Prova 1: as CLIs funcionam dentro do Palco

Esta é a primeira etapa da construção. Nada mais começa antes dela.

A prova abre o Claude Code e o Codex dentro de uma área do Palco, com barra ao lado. Ela roda no WSL (Windows Terminal) e em um terminal no Linux. Cada item é comparado com a mesma CLI aberta direto no mesmo terminal.

| Item | Passa quando |
|---|---|
| Tela | o desenho é igual ao da CLI fora do Palco: sem linha quebrada, sem resto de texto e sem piscada a mais |
| Cores | as cores e os destaques são os mesmos |
| Teclas | setas, Enter, Esc, Tab, Shift+Tab, Ctrl e Alt fazem o mesmo |
| Colar | um texto de várias linhas chega inteiro e não é enviado sozinho |
| Rolagem | o dono rola até a primeira linha de uma resposta maior que a tela e consegue lê-la |
| Redimensionar | a CLI se redesenha no novo tamanho |
| Mouse | clique e roda fazem o mesmo que fora do Palco |
| Acentos | português é digitado, mostrado e colado sem erro |
| Reconectar | ao fechar a janela e voltar, a tela aparece íntegra, igual à de antes mais o que chegou depois |
| Prefixo | o Palco captura `ctrl+]`; apertado duas vezes, ele chega à CLI |

A tela usa Bubble Tea v2, já decidido. A prova testa as duas bibliotecas candidatas de emulação de terminal em Go. `charm.land/cvt` é a preferência inicial:

- `charm.land/cvt`, v1.1.0, de 2026-12-23, Apache-2.0, com exemplo oficial para Bubble Tea;
- `tuios.dev/vt`, v0.3.3, MIT, com o subpacote `snapshot` para salvar e restaurar a tela.

O dono testa à mão a `charm.land/cvt`; a `tuios.dev/vt`, só se a `cvt` falhar. O teste automático cobre as duas.

Fontes em `docs/tecnologia.md`. As capacidades são declaradas pelos projetos; nada foi executado.

- Passa: pelo menos uma biblioteca passa os 10 itens nas duas CLIs, nos dois terminais.
- Escolha: fica `charm.land/cvt`. `tuios.dev/vt` só é escolhida se a `cvt` falhar em algum item, inclusive reconectar com a tela íntegra, e a `tuios.dev/vt` passar os 10.
- Falha sobre o Bubble Tea v2: a construção para e a escolha da tecnologia de tela volta ao dono.
- Falha: nenhuma das duas passa. A construção para. O dono recebe o que falhou e escolhe entre aceitar a falha, mudar o desenho ou cancelar.

### 2.3 Prova 2: de onde vem cada dado

Esta prova vem depois da prova 1 e antes das telas que usam os dados.

"Fato" significa escrito na documentação, lida por resumo de busca, ou visto em código. Não significa testado no Palco.

| Dado | Claude Code | Codex |
|---|---|---|
| Modelo | fato: statusline | hipótese: arquivo de sessão, formato interno |
| Contexto | fato: statusline (`context_window`) | hipótese: `token_count` no arquivo de sessão |
| Estado trabalhando e ocioso | fato: hooks de início e fim de resposta | hipótese: hooks ou arquivo de sessão |
| Precisa de você | fato: hooks `PermissionRequest` e `Notification` | hipótese provável: hook `PermissionRequest` ou notificação do terminal |
| Frase do tema | hipótese: título que a CLI dá ao terminal | hipótese: título do terminal ou da sessão |
| Tarefas (feito, não feito, 3/7) | hipótese: eventos das tarefas | hipótese: eventos do plano |
| Diff pendente | hipótese: dados da ferramenta no hook | hipótese: dados do pedido de aprovação |
| Comando pendente | hipótese: dados da ferramenta no hook | hipótese: dados do pedido de aprovação |
| Resumo do que vai ser feito | hipótese: descrição do comando; para edição, sem fonte conhecida | hipótese: justificativa do pedido |
| Última frase do agente antes do pedido | hipótese: transcrição da sessão | hipótese: arquivo de sessão |
| Retomar a conversa | hipótese: identificador de sessão | hipótese: identificador de sessão |

- Passa: cada célula termina como "confirmado em execução" ou "sem dado".
- Na tela, um dado "sem dado" nesta tabela é mostrado como diz R8.
- Se faltar "precisa de você" ou o estado, em uma das duas CLIs, o dono decide antes de continuar.

## 3. Regras

A numeração de regras e aceites é estável. Por isso, itens novos aparecem fora de ordem e um número removido não é reaproveitado.

### Tecnologia

- R53 A tela do Palco deve ser feita com Bubble Tea v2.
- R54 Se a prova 1 falhar sobre o Bubble Tea v2, a construção deve parar e a escolha volta ao dono.
- R55 O terminal embutido deve usar `charm.land/cvt`. Só usa `tuios.dev/vt` se a `cvt` falhar em algum item da prova 1 e a `tuios.dev/vt` passar os 10.

### Telas e sessões

- R1 A prova 1 deve passar antes de qualquer outra parte ser construída.
- R2 O Palco deve abrir Claude Code, Codex e qualquer outra CLI ou shell.
- R3 Claude Code e Codex devem ter estado completo, isto é, todos os dados da tabela da seção 2.3 que a prova 2 confirmar. OpenCode vem depois.
- R4 O card deve mostrar símbolo do provedor, modelo, projeto, frase, contexto, progresso (conforme R7), estado e fechar. Em 80 colunas, o card vira o ícone de A11.
- R5 A frase do tema deve ocupar até 2 linhas do card. O corte só pode vir depois da segunda.
- R6 Contexto e progresso de tarefas devem aparecer como sinais diferentes.
- R7 O progresso deve aparecer somente quando a CLI informa as tarefas.
- R8 No card, na aba Geral e na aprovação, quando a CLI não informa um dado, a tela deve mostrar "sem dado"; o contexto aparece como "contexto: sem dado". Há só três exceções: sem tarefas, o progresso e as listas de feito e não feito somem (R7); no quadro de R47 aparece "..."; no ícone de 80 colunas, o contexto ausente aparece como "--". O Palco não deve estimar nem inventar.
- R9 Cada estado deve ter símbolo próprio, além da cor. O card B deve mostrar também a palavra.
- R10 O card que precisa do dono deve se destacar e piscar.
- R11 A frase do tema e o texto do quadro de R47 devem vir só do que a CLI informa ou o agente escreveu. Nenhum modelo extra escreve por eles.
- R12 O Palco deve remover sequências de controle de todo texto de CLI antes de desenhá-lo fora da área da CLI.
- R13 A primeira entrega deve usar um símbolo por provedor. A logo real da empresa substitui o símbolo quando der; ela não é exigida nesta entrega.

### Aprovação

- R14 O Palco não deve responder a uma aprovação. O dono responde na CLI.
- R15 A aprovação de edição deve mostrar os arquivos, as linhas novas e removidas, e os contadores, quando a CLI informar.
- R16 A aprovação de comando deve mostrar o comando inteiro, com cada parte identificada.
- R17 A explicação das partes deve vir de regras fixas para programas conhecidos. Parte sem regra deve aparecer como "desconhecida".
- R18 Se o Palco não conseguir separar o comando, deve mostrá-lo sem alteração e dizer que não separou.
- R19 O alerta de perigo deve vir de uma lista fixa de padrões.
- R20 O Palco não deve dizer que um comando é seguro. A falta de alerta não mostra selo nem texto de aprovação.
- R21 A tela deve dizer que a explicação ajuda a entender e não garante segurança.

- R47 O quadro "O que vai ser feito" deve mostrar o resumo da CLI ou a última frase que o agente escreveu antes do pedido. Sem nenhum dos dois, mostra "...". O texto é exibido e nunca gravado (R44).

A explicação sem modelo funciona assim. O Palco separa o comando em programa, opções, caminhos e ligações. Uma tabela fixa dá o texto de cada parte conhecida. O plano define a lista inicial de programas e de padrões perigosos.

### Segundo plano

- R22 Fechar a janela do Palco não deve encerrar nem interromper as sessões.
- R23 A queda da conexão deve ter o mesmo efeito de fechar a janela.
- R24 Ao reabrir, o Palco deve listar as sessões vivas e permitir retomar ou encerrar cada uma.
- R25 Depois de reiniciar a máquina, o Palco deve listar as sessões que estavam abertas ou em segundo plano quando ela parou. O dono escolhe quais retomar. Sessões que o dono encerrou, ou cuja CLI já tinha saído, ficam só no histórico.
- R26 O Palco não deve retomar sessão sozinho.
- R27 Quando a CLI não permite retomar a conversa, a lista deve dizer isso antes de abrir uma sessão nova.
- R57 Ao retomar, o Palco deve repetir, da abertura da sessão, só o nome que o dono digitou. Um apelido do shell volta completo; opções escritas à mão se perdem. A pasta e o identificador da conversa dizem onde e o que retomar.
- R28 Fechar uma sessão que trabalha ou espera o dono deve pedir confirmação: segundo plano, encerrar ou cancelar.
- R29 Só o usuário dono das sessões deve conseguir ler ou controlar o processo em segundo plano.

### Teclado, configuração e avisos

- R30 Todo atalho do Palco deve passar pela tecla de prefixo, exceto o previsto em R31.
- R31 Nas telas do próprio Palco, setas, Enter, Esc e a tecla de busca no histórico devem funcionar sem prefixo.
- R32 Na tela de sessão, toda tecla que não é o prefixo deve ir para a CLI.
- R33 Apertar o prefixo duas vezes deve enviar essa tecla à CLI.
- R34 O prefixo e todos os atalhos devem ser editáveis, inclusive o de busca no histórico.
- R35 O prefixo padrão é `ctrl+]`. A tecla chega ao terminal (`cat -v` mostra `^]`).
- R36 O Palco deve avisar quando duas ações usam a mesma tecla, ou quando o prefixo está na lista fixa de atalhos de tmux, shell, Claude Code e Codex.
- R37 Valor inválido na configuração não deve impedir o Palco de abrir. Ele usa o padrão e avisa qual valor ignorou.
- R38 O aviso "precisa de você" deve ter três opções: notificação do sistema (padrão), som ou nada.
- R39 A linha de baixo deve mostrar o prefixo e como ver os atalhos.
- R48 Os avisos de R38 e R56 devem sair também com a janela do Palco fechada.
- R56 Além do "precisa de você", o Palco deve avisar quando uma sessão termina e o dono não está olhando para ela. "Termina" é a CLI acabar a resposta ou sair sem o dono pedir; numa sessão de shell, só a saída. O aviso usa a opção escolhida em R38 ("nada" silencia os dois avisos), e o dono pode desligar só este aviso de término.

### Configuração das CLIs

- R49 O Palco deve pedir o ok do dono antes de mudar a configuração do Claude Code ou do Codex, e mostrar o que vai mudar.
- R50 Se o dono recusar, a CLI deve abrir e funcionar. Os dados que dependem da mudança seguem R8.
- R51 O Palco deve saber desfazer a mudança. Ele retira só o que mudou e preserva o que o dono alterou.

### Dados

- R40 O Palco deve guardar seus dados em `~/.palco`, em arquivos de texto.
- R41 A pasta e os arquivos devem ter permissão de leitura e escrita só para o dono.
- R42 A configuração deve ficar em `~/.palco/config.toml`.
- R43 O histórico deve guardar título, datas e resultado. Projeto e CLI entram para permitir a busca.
- R44 O Palco não deve gravar texto de conversa, comando, diff, saída de tela nem variável de ambiente.
- R45 O Palco não deve gravar como título um pedido ou uma resposta da conversa. Sem título próprio da CLI, grava "sem título".

Formato proposto (sugestão): TOML para a configuração e uma linha JSON por sessão para o histórico e a lista de sessões. A lista de sessões guarda identificador, CLI, projeto, pasta inteira, nome digitado, título, identificador da conversa, início, fim e resultado. O modelo não é guardado nem repetido; aparece no card só enquanto a sessão vive.

- R52 O Palco não deve apagar o histórico sozinho. O dono apaga os arquivos de texto em `~/.palco` quando quiser. Esta entrega não tem comando próprio para isso.

Limite conhecido: o título dado pela CLI pode conter um segredo. O Palco não consegue garantir que não.

### Plataforma e futuro

- R46 A primeira entrega deve rodar em Linux e WSL.

O desenho não deve travar o que vem depois. Ele deve evitar:

- chamadas exclusivas de Linux espalhadas pelo código (Windows e macOS);
- regra de uma CLI misturada com o desenho das telas (OpenCode e outras);
- supor que a sessão e a tela estão sempre no mesmo computador (time);
- histórico sem identificador próprio por sessão (time).

## Aceite

### Provas

- A1 Quando a prova 1 roda, então os 10 itens têm resultado passa ou falha da `charm.land/cvt`, testada à mão, por CLI e terminal, e da `tuios.dev/vt` pelo teste automático; a `tuios.dev/vt` só é testada à mão se a `cvt` falhar; o item Prefixo é conferido à mão uma vez por terminal, porque a tecla é tratada pela tela do Palco e não pela CLI. [requirement]
- A2 Quando nenhuma das duas bibliotecas passa os 10 itens, então a construção para e o dono decide. [requirement]
- A3 Quando a prova 2 termina, então cada célula diz "confirmado em execução" ou "sem dado". [requirement]

### Sessões

- A4 Quando o dono escolhe CLI, pasta e modelo, então a sessão abre e o que ele digita chega à CLI. [requirement]
- A5 Quando há várias sessões, então cada uma tem um card com os itens de R4. [requirement]
- A6 Quando a CLI informa um novo título, então a frase do card muda para esse título. [requirement]
- A7 Quando a CLI não informa o contexto, então o card mostra "contexto: sem dado". [requirement]
- A8 Quando a CLI informa 3 de 7 tarefas, então o card mostra 3/7 separado do contexto. [requirement]
- A9 Quando uma sessão precisa do dono, então o card pisca e a aba Geral a lista no topo. O card B mostra "PRECISA DE VOCÊ"; o ícone de 80 colunas mostra "!". [requirement]
- A10 Quando há mais cards do que cabem, então o dono alcança todos por teclado, clique e roda do mouse. [requirement]
- A11 Quando o terminal tem 80 colunas, então a barra vira ícones com símbolo, estado e contexto, nenhum texto sai da janela e toda ação da tela continua alcançável pelo teclado. [requirement]
- A12 Quando não há sessão, então a tela mostra o atalho de nova sessão e o do segundo plano. [suggestion]

### Geral e aprovação

- A13 Quando o dono abre a aba Geral, então vê as pendências, o feito e o não feito informados, o tempo de cada sessão e a atividade recente. [requirement]
- A14 Quando há edição pendente e a CLI informa o diff, então o Palco o mostra colorido, com contadores por arquivo. [requirement]
- A15 Quando há comando pendente, então o Palco mostra cada parte com cor, nome e explicação. [requirement]
- A16 Quando o comando tem um padrão da lista de perigo, então aparece um alerta com texto, além da cor. [requirement]
- A17 Quando o programa é desconhecido, então a parte aparece como "desconhecida". [requirement]
- A18 Quando o dono escolhe "ir para a sessão", então responde na própria CLI. [requirement]

### Segundo plano

- A19 Quando o dono fecha a janela e reabre, então as sessões continuam e aparecem na lista. [requirement]
- A20 Quando a conexão cai, então as sessões continuam. [requirement]
- A21 Quando a máquina reinicia, então a lista tem só as sessões abertas ou em segundo plano na parada, e nenhuma é retomada sozinha. [requirement]
- A22 Quando o dono fecha uma sessão que trabalha ou espera por ele, então o Palco pede confirmação com as três opções. [requirement]

### Configuração e dados

- A23 Quando o dono troca o prefixo, então os atalhos passam a usar o novo. [requirement]
- A24 Quando duas ações recebem a mesma tecla, ou o prefixo está na lista de R36, então o Palco avisa o conflito. [requirement]
- A25 Quando a configuração tem um valor inválido, então o Palco abre, usa o padrão e avisa. [requirement]
- A26 Quando o dono escolhe "som" ou "nada", então o aviso segue a escolha. [requirement]
- A27 Quando uma sessão termina, então o histórico ganha título, datas, resultado, projeto e CLI. [requirement]
- A28 Quando o dono busca no histórico, então vê só os itens cujo título, projeto ou CLI contém o texto, separados por dia. [requirement]
- A29 Quando `~/.palco` é inspecionado após o uso, então não há texto de conversa, comando nem diff, e só o dono lê. [requirement]
- A31 Quando o Palco precisa mudar a configuração de uma CLI, então mostra a mudança e só a faz depois do ok. [requirement]

### Aviso, configuração das CLIs e histórico

- A33 Quando há aprovação sem resumo nem frase do agente, então o quadro mostra "..." e o diff ou o comando informado continua visível. [requirement]
- A34 Quando a CLI dá o resumo ou o agente escreveu uma frase antes do pedido, então o quadro a mostra, e `~/.palco` não a contém. [requirement]
- A35 Quando uma sessão precisa do dono com a janela fechada, então o aviso escolhido sai. [requirement]
- A36 Quando o dono recusa a mudança de configuração, então a CLI abre e funciona, e o que dependia dela aparece como diz R8. [requirement]
- A37 Quando o dono desfaz a mudança, então só o que o Palco mudou sai, e as alterações do dono ficam. [requirement]
- A38 Quando o dono usa o Palco por vários dias, então o histórico antigo continua lá; quando ele apaga o arquivo, o Palco abre sem erro. [requirement]
- A39 Quando a CLI não informa tarefas, então o card não mostra progresso e a aba Geral não mostra listas de feito e não feito. [requirement]
- A40 Quando a prova 1 falha sobre o Bubble Tea v2, então a construção para e o dono decide, sem trocar de tecnologia antes. [requirement]
- A41 Quando a `charm.land/cvt` passa os 10 itens no teste à mão, então o Palco usa `charm.land/cvt`. [requirement]
- A42 Quando uma sessão termina e o dono não está olhando para ela, então o aviso escolhido sai, também com a janela fechada; com o aviso de término desligado, não sai, e o "precisa de você" continua. [requirement]
- A43 Quando o dono retoma uma sessão aberta por um apelido do shell, então o Palco abre o mesmo apelido, na mesma pasta e conversa, e opção digitada à mão não volta. [requirement]

## Medida de sucesso

- Sucesso: duas semanas de trabalho real no Palco, sem precisar voltar à ferramenta anterior.
- Se houver volta à ferramenta anterior, o motivo é registrado antes de qualquer função nova.
- Alerta: um painel sem uso acaba removido. A aba Geral precisa levar a uma ação.

## 4. Docs

O produto é novo. A primeira entrega cria ou atualiza:

- `README.md`: o que é o Palco, como instalar em Linux e WSL, como abrir, prefixo e atalhos.
- `docs/configuracao.md`: `~/.palco/config.toml`, atalhos, avisos, como apagar o histórico, o que o Palco muda no Claude Code e no Codex e como desfazer.
- `docs/tecnologia.md`: resultado das provas 1 e 2.
- `AGENTS.md`: a fase do projeto, as decisões novas do dono e o que das provas 1 e 2 virar regra.
- `docs/adr/`: decisão sobre a biblioteca de emulação de terminal e o processo em segundo plano.

`docs/prototipo/` continua como referência visual.

## Apêndice

### Alternativas descartadas

| Alternativa | Por que não |
|---|---|
| Ficar com um multiplexador existente | não mostra o que o dono quer entender |
| Plugin ou script sobre um multiplexador | o dono quer um produto novo e personalizado |
| Evoluir o dh | o dono decidiu por produto separado |
| Fork do Windows Terminal | o app deve rodar em qualquer terminal |
| Responder aprovações na aba Geral | o dono escolheu responder na sessão |

### Premissas confirmadas pelo dono em 2026-12-27

- A queda de conexão é tratada como fechar a janela.
- O histórico guarda também projeto e CLI, para a busca.
- Sem título próprio da CLI, o histórico grava "sem título".
- A notificação leva só o projeto e o tipo de pedido, sem o comando.
- Emenda de 2026-12-28 (D5 do plano, aprovada pelo dono em 2026-12-27): na prova 1, o dono testa à mão a `cvt`; a `tuios.dev/vt`, só se a `cvt` falhar. O teste automático cobre as duas. Muda a seção 2.2, A1 e A41. O A1 também segue a premissa P3 do plano aprovado: o Prefixo é conferido à mão uma vez por terminal.
- Emenda de 2026-12-28 (respostas do dono "1a, 2b, 3a"): a tela de aprovação continua, feita por último, sem mudar regra; há aviso também quando uma sessão termina sem o dono olhar, com opção de desligar (R48, R56, A42); a retomada repete só o nome digitado (R57, A43 e seção Dados); o modelo não é guardado nem repetido.

### Riscos

- A emulação das CLIs pode falhar. Mitigação: prova 1.
- O Codex pode não informar parte dos dados. Mitigação: prova 2 e R8.
- O quadro "O que vai ser feito" pode ficar em "..." com frequência, porque não há modelo extra.
- Com a janela fechada, o aviso não passa pelo terminal. No WSL, o caminho do aviso não foi testado.
- O dono pode já ter statusline e hooks nas CLIs. A prova 2 verifica a convivência.
- Uma atualização de CLI pode mudar de onde vem um dado. A tela passa a seguir R8.
- `ctrl+]` no bash busca um caractere. R33 mantém esse uso.

### Decisões pendentes

Nenhuma.

## Resumo executado

Fechado em 2026-12-29 por decisão do dono: a etapa de duas semanas de uso não foi feita e fica dispensada. O dono registrou que o uso do dia já valida a entrega para ele. Os números abaixo vêm do registro de evidência de regras de 2026-12-29 (estado do PR #18) e das PRs #20, #22 e #24, lidas no diff. A suíte não foi rodada nesta rodada, e o CI do `main` não foi consultado.

- **Entregue:** no Linux e no WSL, o terminal em Go com cards de sessão, aba Geral, aprovação que mostra diff ou comando explicado sem responder por conta própria, sessões que sobrevivem à janela, retomada após reinício por escolha do dono, histórico em `~/.palco` e avisos; a divisão de tela, a escolha de pasta e a cópia com o mouse vieram depois, fora do texto deste PRD.

- **Regras:** nenhuma regra está Não honrada. Das 57, 52 estão honradas com evidência, 1 foi julgada pelo dono e 4 não se aplicam. Cada veredito abaixo cita o teste ou o registro que o sustenta.

| R | Veredito | Evidência |
|---|---|---|
| R1 | Honrada, julgada pelo dono | `docs/tecnologia.md`, resultados de 2026-12-28. A ordem não foi provada pelo git: o resultado entrou nos docs no commit 55d492f e o teste automático da prova entrou no ecc86be, depois da primeira entrega de código |
| R2 | Honrada | `ui/screens_test` TestNewSession; `session/clis_test` TestPiAndAntigravity; manual com claude, pi, agy e bash |
| R3 | Honrada | `cmd/palco/statusline_test` TestModelAndContextEndToEnd; `tasks_test` TestCodexEndToEnd, TestClaudeTasksEndToEnd; `terminal/cvtterm/status_test` TestStatusQuery. OpenCode fica para depois, como diz a regra |
| R4 | Honrada | `ui/cards_test` TestCards; `status_test` TestStateOnTheCard |
| R5 | Honrada | `ui/cards_test` TestPhraseWrap |
| R6 | Honrada | `ui/tasks_test` TestProgressAndTasks; `context_test` TestModelAndContext |
| R7 | Honrada | `ui/tasks_test` TestProgressAndTasks |
| R8 | Honrada | `ui/cards_test` TestCards; `context_test` TestModelAndContext ("--" em 80 colunas) |
| R9 | Honrada | `ui/status_test` TestStateOnTheCard |
| R10 | Honrada | `ui/status_test` TestCardThatNeedsTheOwner |
| R11 | Honrada | `provider/provider_test` TestTopic; `go.mod` sem cliente de modelo (ausência verificada por leitura) |
| R12 | Honrada | `session/window_test` TestNothingLeavesWithControlSequences; `ui/cards_test` TestHostileNamesAndSizes; `overview_test` TestOverviewHostileNote |
| R13 | Honrada | `ui/cards_test` TestCards; `clis_test` TestPiAndAntigravityOnScreen |
| R14 | Honrada | `cmd/palco/approval_test` TestApprovalEndToEnd; `ui/approval_test` TestApprovalEnterGoesToTheSession, TestApprovalScrollsAndSendsNothing; `provider` TestPermissionHookSaysNothing; teste manual com Claude Code e Codex |
| R15 | Honrada | `ui/approval_test` TestApprovalOfAnEditAndOfOtherTools, TestApprovalSaysWhatHappensToAFile; `codexsession` TestPending |
| R16 | Honrada | `explain` TestCommandKeepsEveryByte, TestCommandParts, TestSameWordsAsBash; `ui` TestApprovalOfACommand |
| R17 | Honrada | `explain` TestCommandParts, TestUnknownHasANote, TestOnlyWhatIsAllowed |
| R18 | Honrada | `explain` TestCommandRefuses, TestZshReadsAnotherThing; `ui` TestApprovalHidesNothing |
| R19 | Honrada | `explain` TestDangersSeesThroughDisguises, TestMoreDangers, TestCommentsOnlyAddAlerts; `ui` TestApprovalShowsAlertsFirst |
| R20 | Honrada | `explain` TestDangersQuiet, TestNoteWithoutPromise |
| R21 | Honrada | texto fixo em `ui/approval.go`; `ui` TestApprovalOfACommand; visto na tela em teste manual |
| R22 | Honrada | `cmd/palco/main_test` TestSessionsAcrossWindows; manual |
| R23 | Honrada | `cmd/palco/screen_test` TestConnectionDropped, TestOuterTerminalGone; `tests/prova1/drop_test` TestReconectarConexaoCai |
| R24 | Honrada | `ui/screens_test` TestBackground; manual |
| R25 | Honrada, com limite | `session/resume_test` TestResume, TestEndBeforeShutdownIsInterrupted; `history_test` TestHistory; manual com kill -9. Reinício real da máquina não rodado |
| R26 | Honrada | `session/resume_test` TestResume; `ui/past_test` TestPastScreen |
| R27 | Honrada | `ui/past_test` TestPastScreen; manual |
| R28 | Honrada | `ui/screens_test` TestConfirmClose; `status_test` TestClosingACalmSession |
| R29 | Honrada, com limite | `session/hostile_test` TestProcessRefusesAnotherUser, TestScreenSendsNothingToAnotherUser; `platform` TestPrepareDirAndSocketModes. Teste com outro usuário real ficou SKIP |
| R30 | Honrada, não reverificada após #20 e #24 | `ui/model_test` TestPrefix; `screens_test` TestEndedTakesNoKeyWithoutPrefix |
| R31 | Honrada, não reverificada após #20 e #24 | `ui/overview_test` TestOverviewKeys; `history_test` TestHistoryScreen, TestSettingsScreen |
| R32 | Honrada, com exceção registrada | `ui/model_test` TestKeysKeepModifiers; `cmd/palco` TestScreenEndToEnd. Exceção: pausa de 300 ms nas teclas depois de troca de foco não pedida (`ui/quiet_test` TestPauseOnUnaskedChange), decidida pelo dono no ADR-003 |
| R33 | Honrada, não reverificada após #20 e #24 | `ui/model_test` TestPrefix; `cmd/palco` TestScreenEndToEnd |
| R34 | Honrada | `history_test` TestSettingsScreen; `config/save_test` |
| R35 | Honrada | `config/save_test` TestDefaults |
| R36 | Honrada | `config/save_test` TestConflicts, TestShellPrefixes, TestCommonKeysAreNoPrefix; manual |
| R37 | Honrada | `config/save_test` TestBadValuesAreIgnoredOneByOne; manual |
| R38 | Honrada | `session/notify_test` TestNotice (sistema e som; o silêncio de "nada" em teste próprio); `platform` TestNotifyCommand; `config_test` |
| R39 | Honrada | `ui/cards_test` TestCards, TestStatusLine |
| R40 | Honrada | `session/history_test` TestHistory; manual |
| R41 | Honrada | `history_test` TestHistory; `platform` TestPrepareDirAndSocketModes; manual (0700 e 0600) |
| R42 | Honrada | `history_test` TestSettingsScreen; manual |
| R43 | Honrada | `session/history_test` TestHistory |
| R44 | Honrada | `history_test` TestHistory; `resume_test` TestResume; manual (busca em `~/.palco`) |
| R45 | Honrada | `history_test` TestHistory, TestClaudeTitleIsKeptWhileRunning |
| R46 | Honrada | manual no WSL com clone limpo. CI em Ubuntu não consultado nesta rodada |
| R47 | Honrada | `ui` TestApprovalOfACommand; `codexsession` TestPending; `session` TestBound |
| R48 | Honrada, com limite | `session/notify_test` TestNotice. O mecanismo com a janela fechada foi provado no WSL2 em 2026-12-28 (`docs/tecnologia.md`, "Aviso com a janela fechada"). O aviso disparado pelo próprio binário ponta a ponta não foi rodado |
| R49 | Não se aplica | nenhum arquivo de CLI é alterado. O dono decidiu, em 2026-12-28, que as opções entram na abertura sem tela de ok (`docs/tecnologia.md`). Esta decisão difere do texto de R49, que pede o ok, e a regra não foi reescrita |
| R50 | Não se aplica | o mesmo motivo de R49 |
| R51 | Não se aplica | o mesmo motivo de R49 |
| R52 | Honrada | `history/history_test` TestFileIsKept |
| R53 | Honrada | `go.mod` e build com Bubble Tea v2 |
| R54 | Não se aplica | a condição não ocorreu: a prova 1 passou com `charm.land/cvt` |
| R55 | Honrada | `cmd/palco/window_test` TestBinaryLeavesTuiosOut; escolha da `cvt` em `docs/tecnologia.md` |
| R56 | Honrada | `session/notify_test` TestNoticeOfTheEnd, TestNoticeOfASessionShownButNotWatched, TestNoNoticeOfWhatTheOwnerCloses |
| R57 | Honrada, não reverificada após #22 | `session/resume_test` TestResume |

Vale reverificar, antes de confiar nelas de novo: R2 (escolha de pasta, PR #22), R12 e R32 (seleção com o mouse, PR #24), R25 e R57 (`platform/alias.go`, PR #22), e R30 a R33 (divisão de tela, PRs #20 e #24).

- **Tickets:** não havia tickets no PRD ("nenhum ainda"). As entregas foram feitas por PR. Estado das issues não consultado, porque o clone não tem remoto do GitHub.

| Ticket | Lane | Veredito | Evidência |
|---|---|---|---|
| Issue #16, divisão de tela | não informada | não verificado; o commit diz "Closes #16" | PR #20, commit 706992c, `docs/adr/ADR-003-dividir-tela.md` |
| Issue #17, pasta pela caixa do sistema | não informada | não verificado; o commit diz "Closes #17" | PR #22, commit 4d62802 |
| Issue #21, copiar com o mouse | não informada | não verificado; o commit diz "Closes #21" | PR #24, commit 47dbecb |
| Issue #19, até 4 painéis | não informada | em aberto, fora desta entrega | ADR-003 |

- **Docs:** nesta rodada, só este PRD foi alterado. Na árvore de 47dbecb existem `README.md`, `docs/configuracao.md`, `docs/tecnologia.md`, `AGENTS.md`, `docs/adr/` com ADR-001 a ADR-003 e `docs/prototipo/`, este como referência visual. As cinco divergências listadas no registro de 2026-12-29 foram dadas como corrigidas na PR #18; não foram reconferidas nesta rodada.

- **Fora de escopo:** os sete itens da seção 2.1 não aparecem nos commits lidos: motor do dh, trabalho em time, Windows e macOS, responder aprovação pela aba Geral, texto das conversas no histórico, modelo extra e painel de arquivos. Ficaram pendentes: OpenCode (R3), reinício real da máquina e teste com outro usuário (R25, R29), aviso ponta a ponta com a janela fechada (R48), e a issue #19. As duas semanas de uso e a medida de sucesso foram dispensadas pelo dono em 2026-12-29.
