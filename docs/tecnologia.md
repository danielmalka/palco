# Tecnologia do Palco

Direção aceita pelo dono em 2026-12-27. As decisões valem pelo [AGENTS.md](../AGENTS.md). Fontes consultadas em 2026-12-27.

## Decidido
- **Go.** Versão estável atual: 1.27.5 ([go.dev/dl](https://go.dev/dl/)). A versão mínima do projeto está em aberto; as bibliotecas abaixo exigem 1.26 ou mais.
- **Linux e WSL primeiro.** Windows e macOS no futuro.
- **Dados em `~/.palco`, em texto.**
- **Tela em Bubble Tea v2** (`charm.land/bubbletea/v2`). Versão v2.4.1, de 2026-12-16, licença MIT, exige Go 1.26 ([go.mod](https://github.com/charmbracelet/bubbletea/blob/v2.4.1/go.mod)). O projeto declara uso em produção e suporte a teclado, mouse e área de transferência ([README](https://github.com/charmbracelet/bubbletea/blob/v2.4.1/README.md)). A prova 1 roda sobre ela; se falhar ali, a escolha volta ao dono.

## A decidir pela prova técnica: terminal embutido
O `charmbracelet/x/vt` saiu da lista: o [go.mod da v0.1.2](https://github.com/charmbracelet/x/blob/vt/v0.1.2/vt/go.mod) o marca como obsoleto e indica o `charm.land/cvt`.

| | `charm.land/cvt` | `tuios.dev/vt` |
|---|---|---|
| Versão | [v1.1.0](https://github.com/charmbracelet/cvt/releases/tag/v1.1.0), de 2026-12-23 | [v0.3.3](https://github.com/Gaurav-Gosain/tuios/tree/vt/v0.3.3/vt), de 2026-11-16; a API pode mudar entre versões menores |
| Licença | Apache-2.0 | MIT |
| Uso com Bubble Tea | [exemplo oficial](https://github.com/charmbracelet/cvt/tree/v1.1.0/examples/bubbletea), da mesma equipe | citado no [README](https://github.com/Gaurav-Gosain/tuios/blob/vt/v0.3.3/vt/README.md); é o emulador do tuios |
| Redimensionar, histórico, teclado kitty | sim ([notas da v1.1.0](https://github.com/charmbracelet/cvt/releases/tag/v1.1.0)) | sim |
| Salvar e restaurar a tela (reconectar) | nada dedicado no README nem na API da v1.1.0; a tela sai como texto ANSI (`Render`) | subpacote [`snapshot`](https://pkg.go.dev/tuios.dev/vt/snapshot), feito para isso |

As capacidades acima são o que cada projeto declara; nada foi executado. A prova é o primeiro passo da construção e roda Claude Code e Codex nas duas.

- **Preferência inicial:** `charm.land/cvt`, por já estar na v1, ser da mesma equipe do Bubble Tea e ter exemplo oficial. A `tuios.dev/vt` ganha se a `cvt` falhar em algum item do PRD, inclusive reconectar com a tela intacta.
- **Hipótese a confirmar:** se o processo em segundo plano mantiver o emulador na memória, reconectar é só redesenhar a tela, e a falta de `snapshot` na `cvt` pesa pouco. Salvar em disco só importaria depois de reiniciar a máquina, quando a sessão já morreu e é retomada pela CLI.

## Processo em segundo plano
- Um único processo guarda todas as sessões e o emulador de cada uma. A janela recebe quadros prontos, em JSON por linha, pelo socket Unix `~/.palco/palco.sock`, acessível só ao dono. Código em `internal/session` e `internal/protocol`.
- Pseudoterminal: [`creack/pty`](https://github.com/creack/pty) v1.1.24, isolada em `internal/platform` porque Windows é futuro declarado: ela devolve ["não suportado" no Windows](https://github.com/creack/pty/blob/v1.1.24/start_windows.go). Alternativa para esse dia: [`charmbracelet/x/xpty`](https://github.com/charmbracelet/x/blob/xpty/v0.1.4/xpty/xpty.go) v0.1.4, que usa a `creack/pty` no Unix e o ConPTY no Windows; ainda é v0.
- O histórico de rolagem é de 4.000 linhas por sessão, para limitar a memória.
