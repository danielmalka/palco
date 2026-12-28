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
- Pseudoterminal: [`creack/pty`](https://github.com/creack/pty) v1.1.24, isolada em `internal/platform` porque Windows é futuro declarado: ela devolve ["não suportado" no Windows](https://github.com/creack/pty/blob/v1.1.24/start_windows.go). Alternativa para esse dia: [`charmbracelet/x/xpty`](https://github.com/charmbracelet/x/blob/xpty/v0.1.4/xpty/xpty.go) v0.1.4, que usa a `creack/pty` no Unix e o ConPTY no Windows; ainda é v0.
- O histórico de rolagem é de 4.000 linhas por sessão, para limitar a memória.
