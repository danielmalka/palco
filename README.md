# Palco

O Palco é um terminal que guarda várias sessões de Claude Code, Codex, OpenCode, shell ou outro comando numa janela só. Cada sessão tem um card na barra lateral. As sessões continuam vivas quando a janela fecha.

## Compilar e abrir (Linux e WSL)

Ainda não há pacote de instalação. É preciso ter Go 1.26 ou mais novo e `make`:

```sh
make build
./bin/palco                  # abre a janela com as sessões vivas
./bin/palco -- claude        # abre a janela com uma sessão nova
./bin/palco --encerrar-tudo  # encerra todas as sessões
```

No WSL, rode os mesmos comandos dentro da distribuição Linux. Para chamar só `palco`, copie `bin/palco` para uma pasta do seu `PATH`.

Os arquivos de controle ficam em `~/.palco`.

## Limite

O Palco guarda até 100 sessões abertas, contando as de segundo plano.

## Atualizar

Ao trocar de versão, as sessões antigas continuam vivas no processo da versão antiga. Para encerrá-las e passar a usar a nova, rode `palco --encerrar-tudo`.

## Atalhos

O prefixo é `ctrl+]`: aperte o prefixo, solte e aperte a tecla. Na tela de sessão, todo o resto vai para a CLI.

| Atalho | O que faz |
|---|---|
| `ctrl+] n` | nova sessão |
| `ctrl+] r` | segundo plano |
| `ctrl+] k` | sessão anterior |
| `ctrl+] j` | próxima sessão |
| `ctrl+] 1-9` | ir para a sessão de 1 a 9 |
| `ctrl+] x` | fechar a sessão |
| `ctrl+] q` | sair sem encerrar nada |
| `ctrl+] ?` | mostrar os atalhos |
| `ctrl+] ctrl+]` | enviar `ctrl+]` à CLI |

Nas telas do próprio Palco, setas, Enter e Esc funcionam sem o prefixo. O mouse escolhe cards e botões, e a roda rola a barra.

Ao fechar uma sessão viva, o Palco pergunta: deixar em 2º plano, encerrar ou cancelar. Abaixo de 112 colunas a barra vira ícones.
