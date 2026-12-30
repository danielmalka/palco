# palco

Terminal próprio, em Go, para conduzir várias sessões de CLIs de agente. Fase atual: primeira entrega construída; em uso pelo dono por duas semanas antes de fechar o PRD; melhorias entram por issue.

## Decisões do dono

- 2026-12-27: produto novo, separado do dev-harness, que continua como está. O Palco absorve parte dele depois.
- 2026-12-27: aplicativo em Go que roda dentro de qualquer terminal; não é um fork do Windows Terminal.
- 2026-12-27: a primeira entrega é o terminal: sessões à esquerda; à direita, a aba geral ou a CLI da sessão. O motor que conduz as etapas vem depois.
- 2026-12-27: Claude Code e Codex têm estado completo primeiro; OpenCode em seguida. Qualquer outra CLI abre.
- 2026-12-27: a sessão continua em segundo plano quando a janela fecha e pode ser resgatada.
- 2026-12-27: na aba geral, a aprovação mostra o diff ou o comando explicado e leva à sessão; não responde por ela.
- 2026-12-27: o histórico fica guardado entre dias. Os dados ficam em `~/.palco`, em texto.
- 2026-12-27: no começo só o dono usa. No futuro, um time em computadores diferentes trabalha na mesma feature.
- 2026-12-27: não usar nem propor Orca ou LionClaw.
- 2026-12-27: card da barra no estilo completo: símbolo do provedor, modelo, projeto, frase do tema em até 2 linhas, contexto, progresso, estado e fechar. As logos reais das empresas substituem o símbolo quando der.
- 2026-12-27: atalhos passam por uma tecla de prefixo, como no tmux. O prefixo e todos os atalhos são configuráveis.
- 2026-12-27: frase do tema e resumo mostram só o que a CLI informa; nenhum modelo extra escreve por ela.
- 2026-12-27: aviso por notificação do sistema por padrão; som e nenhum são opções de configuração.
- 2026-12-27: depois de reiniciar o computador, o Palco lista as sessões e o dono escolhe quais retomar.
- 2026-12-27: o histórico guarda título, datas e resultado, não o texto das conversas. Para retomar depois de reiniciar (2026-12-28), guarda também a pasta, o nome digitado e o identificador da conversa.
- 2026-12-27: Linux e WSL primeiro; Windows e macOS no futuro.
- 2026-12-27: protótipo visual aprovado em `docs/prototipo/`. É referência de tela, não base de código.
- 2026-12-27: o prefixo padrão é `ctrl+]`, testado no teclado do dono.
- 2026-12-27: o Palco avisa que uma sessão precisa do dono mesmo com a janela fechada.
- 2026-12-27: o Palco pode mudar a configuração do Claude Code e do Codex para receber os dados. Ele pede o ok, mostra o que muda e sabe desfazer.
- 2026-12-27: o quadro "O que vai ser feito" mostra "..." enquanto não houver texto.
- 2026-12-27: o Palco não apaga histórico sozinho.
- 2026-12-27: a primeira entrega dá certo se o dono trabalhar duas semanas sem voltar ao herdr.
- 2026-12-27: tela em Bubble Tea v2. Se a prova técnica 1 falhar sobre ela, a escolha volta ao dono.
- 2026-12-28: o CI (`.github/workflows/ci.yml`) roda `make lint`, `make test` e `make build` em cada PR. A sessão faz o merge sem perguntar só com o CI verde e, em PR com código, QA e revisão aprovados. Não pular, tirar nem enfraquecer teste para o CI passar. O dono tem poucos minutos de CI: abrir a PR só depois de tudo aprovado localmente. (Substitui a regra de 2026-12-27, de merge sem CI.)
- 2026-12-27: um único processo em segundo plano guarda todas as sessões; a janela só mostra a tela e envia as teclas.
- 2026-12-27: uma janela por vez. A nova assume e a antiga mostra "aberto em outra janela".
- 2026-12-27: se a versão nova do Palco não falar com o processo antigo, ela avisa e o dono escolhe quando encerrar as sessões. O Palco nunca as encerra sozinho.
- 2026-12-27: na prova 1, o dono testa à mão a `cvt`; a `tuios.dev/vt` só se a `cvt` falhar. O teste automático cobre as duas.
- 2026-12-28: na prova 2, as CLIs rodam com o login que o dono já tem (muda a decisão de 2026-12-27, que pedia uma pasta isolada). As escutas entram só por opção na abertura de cada teste. Nenhum arquivo de configuração dele muda e nenhuma credencial é lida ou copiada.
- 2026-12-28: a prova 1 passou com Claude Code e Codex, no Windows Terminal e no `foot`. O terminal embutido é a `charm.land/cvt`; a `tuios.dev/vt` fica só nos testes.
- 2026-12-28: até 100 sessões abertas por vez, somando a barra e o segundo plano. Não gastar esforço com volume que o dono não vai usar.
- 2026-12-28: as opções que o Palco passa ao abrir uma CLI, para receber modelo e contexto, não pedem ok numa tela. Valem só para aquela sessão, nenhum arquivo do dono muda, a statusline e o `notify` dele continuam sendo chamados, ficam escritas em `docs/configuracao.md` e desligam por configuração. O pedido de ok (R49) vale só para mudança em arquivo.
- 2026-12-28: a ferramenta de tarefas das CLIs vem ligada nas sessões abertas pelo Palco, para mostrar o progresso (3/7) e as listas de feito e não feito. Dá para desligar por configuração.
- 2026-12-28: o Palco abre pseudoterminal só por `internal/platform/open.go`. A `creack/pty` v1.1.24 podia abrir `/dev/pts/0`, o terminal de outro programa, no lugar do novo, e não volta ao projeto. Os testes de regressão que garantem isso não podem ser removidos, pulados nem enfraquecidos.
- 2026-12-28: a tela de aprovação (diff e comando explicado) será feita para Claude Code e Codex, por último. O Palco nunca responde à CLI: leva o dono à pergunta.
- 2026-12-28: o aviso sai quando uma sessão precisa do dono e também quando ela termina e ele não está olhando para ela. Dá para desligar.
- 2026-12-28: ao retomar depois de reiniciar, o Palco repete só o nome digitado (programa ou apelido) e a conversa. Argumentos digitados à mão não vão para o disco e se perdem.
- 2026-12-28: o dono não testa cada etapa. O que depende dele se junta em um pedido por entrega; os testes automáticos cobrem o resto.
- 2026-12-28: o quadro do projeto fica no Vikunja, projeto "Palco" dentro de "Dev", e precisa ficar em dia: mover o cartão quando o trabalho começa, espera o dono ou termina, e comentar o resultado e o link da PR. Achar o projeto pelo nome, sem gravar id.
- 2026-12-29: o Vikunja pode citar issues do GitHub; issue, PR e commit não citam o Vikunja. O que fica para o futuro vira issue, com um cartão no Backlog apontando para ela.
- 2026-12-29: outras CLIs entram com o tempo. O que é próprio de cada CLI fica em `internal/provider` (e na leitura dos arquivos dela), separado das telas; a CLI nova é provada de verdade antes do código, como na prova 2.
- 2026-12-29: a tela se divide em dois painéis, lado a lado ou em cima e embaixo; até 4 fica para depois (issue #19). O painel recebe uma sessão nova na mesma pasta ou uma já aberta.
- 2026-12-29: em janela estreita (80 colunas) a divisão é só em cima e embaixo. Lado a lado exige 60 colunas por painel.
- 2026-12-29: com a tela dividida, escolher uma sessão fora da vista troca a do painel em foco. Há um atalho que desfaz a divisão e mantém as duas sessões.
- 2026-12-29: a divisão volta ao fechar e abrir a janela; não volta depois de reiniciar.
- 2026-12-29: para escolher a pasta de uma sessão nova, o Palco abre o programa de arquivos do sistema. Onde ele não existe (SSH, por exemplo), o ícone some e fica só a digitação; o Palco não desenha um navegador de pastas.
- 2026-12-29: caminhos críticos são `internal/platform/open.go`, `internal/protocol/` e `.github/` (lista em `REVIEW.md`). A PR que toca um deles espera o ok do dono antes do merge.
- 2026-12-29: arrastar com o botão esquerdo num painel sempre seleciona e copia, mesmo em CLI que usa o mouse; a cópia pega só a tela visível (issue #21).
- Repositório privado no início.

## Dev Harness

Fatos do sistema: mantidos pelo dev-harness fora deste repositório; caminho em "dh harness-path --json" (campo dir) mais FACTS.md.
Como provar cada parte: ver REPO-MAP §7 no harness dir (caminho em "dh harness-path --json", campo dir).
Riscos do projeto: antes de planejar, decidir arquitetura, corrigir área sensível ou desempatar regras, consulte RISKS.md (incidentes e prevenção) e FACTS.md (só confirmado; o código vence) no harness dir (caminho em "dh harness-path --json", campo dir).
