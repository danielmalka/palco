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

## Estado no card

O card mostra o que a própria CLI informa pelo terminal (OSC 7501). O Palco não adivinha.

| No card | Quer dizer |
|---|---|
| `⠿ trabalhando` | a CLI está trabalhando |
| `! PRECISA DE VOCÊ` | a CLI espera uma resposta sua; o card fica realçado e pisca |
| `○ ocioso` | a CLI está parada, à espera de um pedido |
| `✓ terminou` | a CLI disse que terminou, ou o programa saiu com código 0 |
| `✗ erro` | a CLI disse que falhou, ou o programa saiu com outro código |
| `? sem dado` | a CLI não informou o estado |

No Claude Code, depois que você aprova, o card só volta a `trabalhando` quando a ferramenta termina.

O tema, em até duas linhas, vem do título que o programa define. No Codex ele ainda aparece como "sem dado".

Só uma sessão do Claude Code `ocioso` ou `terminou`, sem tarefa em segundo plano, fecha sem pedir confirmação. Todas as outras sessões vivas pedem.

Um programa que morre dentro de um shell sem apagar o próprio relato deixa o card com o último estado. O card só se limpa se o shell marcar o prompt (OSC 133 A), se outro relato chegar ou com `reset`.

Sessões abertas antes da atualização continuam no processo em segundo plano antigo e mostram "sem dado" até serem encerradas (`palco --encerrar-tudo`) e reabertas.
