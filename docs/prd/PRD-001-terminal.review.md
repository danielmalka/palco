# Revisão do PRD-001

Revisor: cli:agy/gemini-4-hydrogen-medium. Data: 2026-12-27.

## Rodada 1

Veredito: changes required

Pontos:

- P1: Decisão por Bubble Tea v2 e retorno ao dono caso a prova 1 falhe sobre ela estão ausentes do PRD. Bloqueava: sim.
- P2: Preferência inicial por `charm.land/cvt` na prova 1 não está declarada. Bloqueava: sim.
- P3: `AGENTS.md` omitido da seção 4 (`Docs`). Bloqueava: sim.
- P4: Critério subjetivo "as telas continuam usáveis" em `A11`. Bloqueava: sim.
- P5: Escopo de "sessões anteriores" após reinício da máquina em `R25` é ambíguo. Bloqueava: sim.
- P6: Identificadores `R47`–`R52` fora de ordem sequencial na seção 3. Bloqueava: não.
- P7: Sugestões `A30` e `A32` sem regra correspondente na seção 3 ou na fonte. Bloqueava: não.

## Rodada 2

Veredito: approved

### Compreensão

- O que o documento propõe: Criar o Palco, um aplicativo de terminal em Go com interface em Bubble Tea v2 para Linux e WSL que exibe cards de sessões de CLIs de agente à esquerda e alterna à direita entre uma aba Geral e o terminal da CLI ativa. As sessões seguem em segundo plano ao fechar a janela ou cair a conexão, podem ser listadas e retomadas após reconexão ou reinício da máquina, e seus dados (configuração em TOML e histórico sem conteúdo de conversa) ficam em `~/.palco`. Antes da construção completa, o projeto exige duas provas técnicas em sequência: primeiro a emulação das CLIs (com preferência inicial por `charm.land/cvt` sobre `tuios.dev/vt`, voltando a escolha ao dono se falhar sobre o Bubble Tea v2) e depois a origem dos dados do Claude Code e do Codex. Na aba Geral, aprovações exibem diff ou explicação por regras fixas de comandos e levam o usuário à sessão para responder ali.
- Como o sistema atual funciona, segundo o documento: Hoje o dono conduz várias sessões simultâneas usando o `herdr` (versão 0.9.5), cuja barra lateral esquerda não permite entender visualmente o que está acontecendo em cada sessão. Além disso, o `herdr` não reúne em uma visão única o que foi feito, o que falta, o que aguarda aprovação e o histórico entre dias, nem explica o que está sendo aprovado antes da resposta.
- Seções não parafraseadas: nenhuma
- Seção de documentação: presente na seção 4, nomeando `README.md`, `docs/configuracao.md`, `docs/tecnologia.md`, `AGENTS.md`, `docs/adr/` e `docs/prototipo/`

### Achados

Nenhum achado novo aberto. Resoluções da rodada 1:

- **P1** [applied] [gap] Decisão por Bubble Tea v2 e retorno ao dono caso a prova 1 falhe sobre ela estão ausentes do PRD.
  - Local: docs/prd/PRD-001-terminal.md seção 2.2 e seção 3
  - Resolução: Adicionada a exigência de Bubble Tea v2 na seção 2.2 e em `R53`, e a regra de parada e retorno da escolha ao dono em `2.2`, `R54` e `A40`, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P2** [applied] [gap] Preferência inicial por `charm.land/cvt` na prova 1 não está declarada.
  - Local: docs/prd/PRD-001-terminal.md seção 2.2
  - Resolução: Explicitada a preferência inicial por `charm.land/cvt` na seção 2.2, em `R55` e em `A41`, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P3** [applied] [gap] `AGENTS.md` omitido da seção 4 (`Docs`).
  - Local: docs/prd/PRD-001-terminal.md seção 4
  - Resolução: `AGENTS.md` incluído na seção 4 especificando a atualização da fase do projeto, das decisões novas do dono e das regras derivadas das provas 1 e 2, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P4** [applied] [weak criterion] Critério subjetivo "as telas continuam usáveis" em `A11`.
  - Local: docs/prd/PRD-001-terminal.md seção Aceite, A11
  - Resolução: Substituído por critérios verificáveis em `A11` (barra em ícones com símbolo, estado e contexto, nenhum texto saindo da janela e toda ação da tela alcançável pelo teclado), rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P5** [applied] [ambiguity] Escopo de "sessões anteriores" após reinício da máquina em `R25` é ambíguo.
  - Local: docs/prd/PRD-001-terminal.md seção 3, R25
  - Resolução: `R25` e `A21` passaram a restringir a lista às sessões abertas ou em segundo plano na parada da máquina, mantendo sessões encerradas ou finalizadas apenas no histórico, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P6** [rejected] [organization] Identificadores `R47`–`R52` fora de ordem sequencial na seção 3.
  - Resolução: O autor manteve a numeração não sequencial e documentou na seção 3 que a numeração de regras e aceites é estável, com itens novos fora de ordem e números removidos não reaproveitados, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium
- **P7** [applied] [excess] Sugestões `A30` e `A32` sem regra correspondente na seção 3 ou na fonte.
  - Local: docs/prd/PRD-001-terminal.md seção Aceite, A30 e A32
  - Resolução: `A30` e `A32` removidas da seção `Aceite`, rodada 2.
  - Reportado por: cli:agy/gemini-4-hydrogen-medium

### Não levantado

- Problema, escopo negativo (`2.1`), fluxo de abas, sessão em segundo plano, regras de aprovação sem modelo extra e medida de sucesso de duas semanas mapeiam de `tasks/TERMINAL-1/discovery.md` e `AGENTS.md` para o PRD.
- Prova 1 (10 itens, Bubble Tea v2, preferência por `charm.land/cvt` e fallback para `tuios.dev/vt`) e Prova 2 (Claude Code e Codex) mapeiam para `2.2`, `2.3`, `R53`–`R55` e `A1`–`A3`, `A40`–`A41`.
- Card B, tratamento de "sem dado"/"...", atalhos com prefixo `ctrl+]` configurável, consentimento/desfazer em Claude Code e Codex, dados em `~/.palco` sem conteúdo de conversa e seção 4 (`Docs`) mapeiam para as regras da seção 3 e critérios observáveis em `Aceite`.
- Todas as seis categorias obrigatórias (lacunas, ambiguidades, conflitos, excessos, critérios fracos e organização) foram conferidas integralmente.
