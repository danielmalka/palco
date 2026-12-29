# ADR-002 · O terminal embutido é a `charm.land/cvt`; o pseudoterminal é aberto por código próprio

| Campo | Valor |
|---|---|
| Status | aceito |
| Data | 2026-12-28 |
| Decisor | dono, 2026-12-27 (preferência e regra) e 2026-12-28 (resultado) |
| Origem | PRD-001 (2.2, R55); prova 1 |
| Reversibilidade | o emulador fica atrás de um adaptador por biblioteca, só no processo (ADR-001, 3.2) |

## 1. Contexto

- O Palco mostra a CLI numa área própria, ao lado da barra. O emulador de terminal vive no processo em segundo plano (ADR-001).
- O `charmbracelet/x/vt` saiu da lista: o `go.mod` da v0.1.2 o marca como obsoleto e indica o `charm.land/cvt`.

## 2. Opções comparadas

| | `charm.land/cvt` v1.1.0 | `tuios.dev/vt` v0.3.3 |
|---|---|---|
| Licença | Apache-2.0 | MIT |
| Uso com Bubble Tea | exemplo oficial, da mesma equipe | citado no README; é o emulador do tuios |
| Redimensionar, histórico, teclado kitty | sim | sim |
| Salvar e restaurar a tela | nada dedicado; a tela sai como texto ANSI | subpacote `snapshot` |
| Estabilidade declarada | v1.1.0, de 2026-12-23 | a API pode mudar entre versões menores |

## 3. Critérios

- Os 10 itens da prova 1 (PRD-001, 2.2): Tela, Cores, Teclas, Colar, Rolagem, Redimensionar, Mouse, Acentos, Reconectar e Prefixo.
- R55: fica a `cvt`; a `tuios.dev/vt` só entra se a `cvt` falhar em algum item e a `tuios.dev/vt` passar os 10.

## 4. Medidas da prova 1 (2026-12-28)

- Teste à mão, pelo dono, com a `cvt`: os 10 itens passam com Claude Code e Codex, no Windows Terminal e no `foot` (WSL).
- Teste automático (`tests/prova1`): os 10 itens passam com as duas bibliotecas.

| Medida | `cvt` | `tuios.dev/vt` |
|---|---|---|
| Memória no pior caso | 89 MB | 23 MB |
| Texto comum | 23 MB/s | 64 MB/s |
| Texto colorido | 28 MB/s | 51 MB/s |

## 5. Decisão

A `charm.land/cvt` fica no Palco. A `tuios.dev/vt` fica só nos testes, para ler a tela de fora com outra biblioteca.

- A `cvt` passou em tudo, então a regra R55 não pede troca.
- Reconectar não precisou de `snapshot`: o processo guarda o emulador na memória e redesenha a tela guardada.
- A `tuios.dev/vt` é mais leve e mais rápida, mas não codifica teclas no modo comum e pediu mais adaptação.

## 6. Consequências

O Palco ajusta a `cvt`:

- junta caracteres cortados entre duas escritas;
- apresenta-se como terminal sem imagens;
- limita links e o tamanho do caractere;
- tira controles C1.

## 7. Limites aceitos

- **Memória:** até 89 MB por sessão no pior caso medido, dentro do teto de 100 MB, com 4.000 linhas de histórico e o coletor de lixo do Go em 40%. Links diferentes na saída ocupam memória na proporção do texto recebido.
- **Overline:** nenhuma das duas bibliotecas o mostra.
- **Sixel:** o Palco não mostra imagens. Sixel e gráficos kitty são consumidos sem resposta, e nada deles é guardado.

## 8. Pseudoterminal por código próprio

- O Palco abre pseudoterminal só por `internal/platform/open.go`: a outra ponta vem do próprio mestre (`TIOCGPTPEER`, Linux 4.13), nunca pelo nome.
- Motivo: `pty.Open` da `creack/pty` v1.1.24 chegou a abrir `/dev/pts/0`, o terminal de outro programa, no lugar do novo, por entregar ao `ioctl` o endereço de uma variável de pilha que tinha mudado de lugar.
- A `creack/pty` não volta ao projeto. Os testes de regressão disso não podem ser removidos, pulados nem enfraquecidos.
- Isto substitui a seção 3.4 do ADR-001.

## 9. Revisar quando

- A `cvt` falhar em um item da prova 1 e a `tuios.dev/vt` passar os 10 (R55).

## 10. Referências

- `../tecnologia.md`, `../prd/PRD-001-terminal.md`, `../../AGENTS.md`, `ADR-001-processo-em-segundo-plano.md`, `../../internal/platform/open.go`.
