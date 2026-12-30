# palco

Terminal próprio, em Go, para conduzir várias sessões de CLIs de agente. Melhorias entram por issue.

## Produto

- O Palco é um produto separado do [Dev Harness](https://github.com/danielmalka/dev-harness).
- É um aplicativo em Go que roda dentro de qualquer terminal; não é um fork do Windows Terminal.
- Sessões à esquerda; à direita, a aba geral ou a CLI da sessão. O motor que conduz as etapas vem depois. Trabalho em time, em computadores diferentes, é futuro.
- Claude Code e Codex têm estado completo primeiro; OpenCode em seguida. Qualquer outra CLI abre.
- A sessão continua em segundo plano quando a janela fecha e pode ser resgatada.
- Só Linux (nativo e WSL).
- `docs/prototipo/` é referência de tela, não base de código.

## Arquitetura

- Um único processo em segundo plano guarda todas as sessões; a janela só mostra a tela e envia as teclas.
- Uma janela por vez. A nova assume e a antiga mostra "aberto em outra janela".
- Se a versão nova do Palco não falar com o processo antigo, ela avisa e o usuário escolhe quando encerrar as sessões. O Palco nunca as encerra sozinho.
- Tela em Bubble Tea v2.
- O terminal embutido é a `charm.land/cvt`; a `tuios.dev/vt` fica só nos testes.
- O Palco abre pseudoterminal só por `internal/platform/open.go`. A `creack/pty` v1.1.24 podia abrir `/dev/pts/0`, o terminal de outro programa, no lugar do novo, e não volta ao projeto. Os testes de regressão que garantem isso não podem ser removidos, pulados nem enfraquecidos.
- O que é próprio de cada CLI fica em `internal/provider` (e na leitura dos arquivos dela), separado das telas; uma CLI nova é provada em execução antes do código. Essa prova não muda nenhum arquivo de configuração do usuário nem lê ou copia credencial; as escutas entram só por opção na abertura.
- Só `internal/platform` importa `syscall`, `os/signal` e `golang.org/x/sys`, e nenhum código de produção importa `log` (`TestSystemCallsAndLogging`).
- `internal/ui` só conhece a conexão: não depende, nem indiretamente, de `internal/platform`, `internal/session`, `internal/terminal/` nem das bibliotecas de emulação (`TestImports`).
- Até 100 sessões abertas por vez, somando a barra e o segundo plano.

## Segurança e dados

- Os dados ficam em `~/.palco`, em texto.
- O histórico guarda título, datas e resultado, não o texto das conversas. Para retomar depois de reiniciar, guarda também a pasta, o nome digitado e o identificador da conversa.
- O Palco não apaga histórico sozinho.
- Na aba geral, a aprovação mostra o diff ou o comando explicado e leva à sessão. O Palco nunca responde à CLI. A tela de aprovação vale para Claude Code e Codex.
- Frase do tema e resumo mostram só o que a CLI informa; nenhum modelo extra escreve por ela.
- O Palco pode mudar a configuração do Claude Code e do Codex para receber os dados: pede o ok, mostra o que muda e sabe desfazer. O ok vale para mudança em arquivo. As opções passadas ao abrir uma CLI (modelo, contexto, tarefas) não pedem ok: valem só para aquela sessão, nenhum arquivo do usuário muda, a statusline e o `notify` dele continuam sendo chamados, estão descritas em `docs/configuracao.md` e desligam por configuração.
- A ferramenta de tarefas das CLIs vem ligada nas sessões abertas pelo Palco e dá para desligar por configuração.
- Ao retomar depois de reiniciar, o Palco lista as sessões e o usuário escolhe. Repete só o nome digitado (programa ou apelido) e a conversa; argumentos digitados à mão não vão para o disco.

## Telas e atalhos

- Card da barra: símbolo do provedor, modelo, projeto, frase do tema em até 2 linhas, contexto, progresso, estado e fechar. As logos reais substituem o símbolo quando der. O quadro "O que vai ser feito" mostra "..." enquanto não houver texto.
- Atalhos passam por uma tecla de prefixo, como no tmux; o padrão é `ctrl+]`. O prefixo e todos os atalhos são configuráveis.
- Aviso por notificação do sistema por padrão; som e nenhum são opções. Ele sai quando uma sessão precisa do usuário, também com a janela fechada, e quando ela termina sem ele estar olhando. Dá para desligar.
- A tela se divide em dois painéis, lado a lado ou em cima e embaixo; até 4 fica para depois (issue #19). O painel recebe uma sessão nova na mesma pasta ou uma já aberta. Lado a lado exige 60 colunas por painel; em janela estreita (80 colunas) só há em cima e embaixo.
- Com a tela dividida, escolher uma sessão fora da vista troca a do painel em foco. Há um atalho que desfaz a divisão e mantém as duas. A divisão volta ao fechar e abrir a janela, não depois de reiniciar.
- A pasta de uma sessão nova pode ser escolhida no programa de arquivos do sistema. Onde ele não existe (SSH, por exemplo), o ícone some e fica só a digitação; o Palco não desenha um navegador de pastas.
- Arrastar com o botão esquerdo num painel sempre seleciona e copia, mesmo em CLI que usa o mouse; a cópia pega só a tela visível (issue #21).

## Contribuição

- O CI (`.github/workflows/ci.yml`) roda `make lint`, `make test` e `make build` em cada PR. Só há merge com o CI verde e, em PR com código, verificação e revisão aprovadas. Não pular, tirar nem enfraquecer teste para o CI passar.
- Caminhos críticos são `internal/platform/open.go`, `internal/protocol/` e `.github/` (lista em `REVIEW.md`). A PR que toca um deles espera o ok do mantenedor antes do merge.
- Issue, PR e commit não citam ferramentas internas de acompanhamento.

## Dev Harness

O projeto é conduzido com o [Dev Harness](https://github.com/danielmalka/dev-harness) (DH), um conjunto de agentes, skills e comandos para Claude Code que organiza descoberta, plano, construção, verificação e revisão. Não é dependência de compilação nem de uso do Palco.

Fatos do sistema: mantidos pelo dev-harness fora deste repositório; caminho em "dh harness-path --json" (campo dir) mais FACTS.md.
Como provar cada parte: ver REPO-MAP §7 no harness dir (caminho em "dh harness-path --json", campo dir).
Riscos do projeto: antes de planejar, decidir arquitetura, corrigir área sensível ou desempatar regras, consulte RISKS.md (incidentes e prevenção) e FACTS.md (só confirmado; o código vence) no harness dir (caminho em "dh harness-path --json", campo dir).
