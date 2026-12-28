# Palco

O Palco é um terminal que guarda várias sessões de Claude Code, Codex, OpenCode, shell ou outro comando numa janela só. Cada sessão tem um card na barra lateral. As sessões continuam vivas quando a janela fecha.

## Compilar e abrir (Linux e WSL)

Ainda não há pacote de instalação. É preciso ter Go 1.26 ou mais novo e `make`:

```sh
make build
./bin/palco                  # abre a janela na aba Geral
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
| `ctrl+] g` | aba Geral |
| `ctrl+] n` | nova sessão |
| `ctrl+] r` | segundo plano |
| `ctrl+] k` | sessão anterior |
| `ctrl+] j` | próxima sessão |
| `ctrl+] 1-9` | ir para a sessão de 1 a 9 |
| `ctrl+] x` | fechar a sessão |
| `ctrl+] q` | sair sem encerrar nada |
| `ctrl+] ?` | mostrar os atalhos |
| `ctrl+] ctrl+]` | enviar `ctrl+]` à CLI |

Nas telas do próprio Palco, setas, Enter e Esc funcionam sem o prefixo. O mouse escolhe cards, botões e linhas, e a roda rola a barra e a aba Geral.

Ao fechar uma sessão viva, o Palco pergunta: deixar em 2º plano, encerrar ou cancelar. Abaixo de 112 colunas a barra vira ícones.

## Modelo e contexto

Ao abrir o Claude Code, o Palco passa uma statusline só para aquela sessão, para mostrar no card o modelo e quanto do contexto foi usado. A sua statusline continua sendo chamada e nenhum arquivo do Claude Code é alterado. Para desligar, ponha `dados_extras = false` em `~/.palco/config.toml`. O que é passado está em [docs/configuracao.md](docs/configuracao.md).

No Codex e no OpenCode o card ainda mostra "sem dado".

## Aba Geral

É a primeira tela de `palco` sem comando, também ao voltar a sessões que continuaram vivas. `ctrl+] g` ou um clique na aba volta a ela. Com sessões esperando por você, a aba mostra `Geral !N`.

- **PRECISA DE VOCÊ**: as sessões que esperam resposta, na barra ou em 2º plano, com o projeto e a frase curta que a CLI deu, ou "precisa de você". A frase pode trazer um comando: ela só aparece na tela, limpa e cortada, e não é gravada. Sem nenhuma, "✓ nada esperando".
- **SESSÕES**: projeto, tema, estado e há quanto tempo cada uma está aberta.
- **ATIVIDADE RECENTE**: hora, projeto e o que houve (começou, precisa de você, terminou, saiu), também com a janela fechada. O processo em segundo plano guarda as últimas 50 só em memória; a tela mostra até 6.

Setas escolhem a linha, Enter (ou o clique) vai à sessão e Esc volta à aba Sessão. Uma sessão em 2º plano volta à barra quando você vai a ela. O Palco não responde nada por você.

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

O tema, em até duas linhas, vem do título que o programa define; no Claude Code, o nome da sessão, quando houver, vale no lugar dele. No Codex ele ainda aparece como "sem dado".

Só uma sessão do Claude Code `ocioso` ou `terminou`, sem tarefa em segundo plano, fecha sem pedir confirmação. Todas as outras sessões vivas pedem.

Um programa que morre dentro de um shell sem apagar o próprio relato deixa o card com o último estado. O card só se limpa se o shell marcar o prompt (OSC 133 A), se outro relato chegar ou com `reset`.

Sessões abertas antes da atualização continuam no processo em segundo plano antigo e mostram "sem dado" até serem encerradas (`palco --encerrar-tudo`) e reabertas.
