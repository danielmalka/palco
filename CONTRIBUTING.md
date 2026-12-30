# Contribuir com o Palco

## Reportar um problema

Abra uma [issue](https://github.com/danielmalka/palco/issues). Antes, veja se já não há uma aberta. Conte:

- o que você fez, o que esperava e o que aconteceu;
- sistema (distribuição Linux ou WSL) e terminal;
- a versão do Palco (release ou commit) e a da CLI envolvida (`claude --version`, `codex --version`).

Não cole segredos, tokens nem conversas privadas. Falha de segurança não vai em issue: relate em privado por **Security → Report a vulnerability**, no GitHub do repositório.

## Sugerir uma melhoria

Abra uma issue descrevendo o problema que a melhoria resolve. Para mudanças grandes, converse na issue antes de escrever código.

## Preparar o ambiente

Você precisa de Linux ou WSL, `git`, `make`, Go 1.26 ou mais novo (o CI usa 1.27.0), um compilador C para o `-race` dos testes e o [golangci-lint](https://golangci-lint.run) (o CI usa 2.13.2).

```sh
git clone https://github.com/danielmalka/palco
cd palco
make test    # go test -race ./...
make lint    # gofmt, go vet e golangci-lint
make build   # bin/palco
```

Se você usa o Palco enquanto desenvolve, teste a sua versão com um `HOME` temporário (`HOME=$(mktemp -d) ./bin/palco`), para não mexer nas suas sessões.

## Branch e pull request

1. Faça um fork (ou, com acesso, um branch) a partir de `main`, um assunto por branch.
2. Escreva os commits em inglês, no padrão [Conventional Commits](https://www.conventionalcommits.org) (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`, `build:`, `ci:`, `perf:`).
3. Rode `make test`, `make lint` e `make build`.
4. Abra o PR contra `main` e preencha o modelo. O CI roda as mesmas três checagens.

Comentários no código são em inglês; a interface e a documentação, em português.

## Regras técnicas

A lista completa está no [AGENTS.md](AGENTS.md). As que mais pegam:

- Não pule, tire nem enfraqueça teste para o CI passar.
- Pseudoterminal só é aberto por `internal/platform/open.go`; a `creack/pty` não volta.
- O Palco nunca responde a um pedido de aprovação da CLI.
- O histórico não guarda o texto das conversas, e o Palco não altera arquivos das CLIs sem pedir.
- O que é próprio de cada CLI fica em `internal/provider`.
- `ui` não depende de `internal/platform`; fora dele, código de produção não importa `syscall` nem `os/signal`.
- PR que toca um caminho crítico de [REVIEW.md](REVIEW.md) espera o ok do mantenedor.

## Licença das contribuições

Ao enviar uma contribuição, você concorda em licenciá-la sob a [licença MIT](LICENSE) do projeto.
