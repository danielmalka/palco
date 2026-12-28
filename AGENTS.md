# palco

Terminal próprio, em Go, para conduzir várias sessões de CLIs de agente. Fase atual: descoberta e PRD, sem código.

## Decisões do dono

- 2026-12-27: produto novo, separado do dev-harness, que continua como está. O Palco absorve parte dele depois.
- 2026-12-27: aplicativo em Go que roda dentro de qualquer terminal; não é um fork do Windows Terminal.
- 2026-12-27: a primeira entrega é o terminal: sessões à esquerda; à direita, a aba geral ou a CLI da sessão. O motor que conduz as etapas vem depois.
- 2026-12-27: Claude Code e Codex têm estado completo primeiro; OpenCode em seguida. Qualquer outra CLI abre.
- 2026-12-27: a sessão continua em segundo plano quando a janela fecha e pode ser resgatada.
- 2026-12-27: na aba geral, a aprovação mostra o diff ou o comando explicado e leva à sessão; não responde por ela.
- 2026-12-27: o histórico fica guardado entre dias. Pasta em estudo: `~/.palco`, em texto.
- 2026-12-27: no começo só o dono usa. No futuro, um time em computadores diferentes trabalha na mesma feature.
- 2026-12-27: não usar nem propor Orca ou LionClaw.
- 2026-12-27: card da barra no estilo completo: símbolo do provedor, modelo, projeto, frase do tema em até 2 linhas, contexto, progresso, estado e fechar. As logos reais das empresas substituem o símbolo quando der.
- 2026-12-27: atalhos passam por uma tecla de prefixo, como no tmux. O prefixo e todos os atalhos são configuráveis.
- 2026-12-27: frase do tema e resumo mostram só o que a CLI informa; nenhum modelo extra escreve por ela.
- 2026-12-27: aviso por notificação do sistema por padrão; som e nenhum são opções de configuração.
- 2026-12-27: depois de reiniciar o computador, o Palco lista as sessões e o dono escolhe quais retomar.
- 2026-12-27: o histórico guarda título, datas e resultado, não o texto das conversas.
- 2026-12-27: Linux e WSL primeiro; Windows e macOS no futuro.
- 2026-12-27: protótipo visual aprovado em `docs/prototipo/`. É referência de tela, não base de código.
- Repositório privado no início.
