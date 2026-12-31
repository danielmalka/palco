<div align="center">

# Palco

**Um terminal para conduzir várias sessões de CLIs de agente numa janela só.**

[![Release](https://img.shields.io/github/v/release/danielmalka/palco)](https://github.com/danielmalka/palco/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/danielmalka/palco/total)](https://github.com/danielmalka/palco/releases)
[![Licença](https://img.shields.io/github/license/danielmalka/palco)](LICENSE)
![Plataforma](https://img.shields.io/badge/plataforma-Linux%20%7C%20WSL-blue)
[![Go](https://img.shields.io/github/go-mod/go-version/danielmalka/palco)](go.mod)

[Baixar](https://github.com/danielmalka/palco/releases/latest) · [Instalar](#instalar) · [Configuração](docs/configuracao.md) · [Contribuir](CONTRIBUTING.md) · [Problemas e ideias](https://github.com/danielmalka/palco/issues)

</div>

O Palco guarda várias sessões de Claude Code, Codex, OpenCode, Pi (`pi`), Antigravity (`agy`), shell ou outro comando numa janela só. Cada sessão tem um card na barra lateral. As sessões continuam vivas quando a janela fecha.

## Telas

Imagens da própria interface, com dados fictícios.

| Visão geral | Sessão |
|---|---|
| ![Aba Geral com o que precisa de você, sessões e atividade](docs/screenshots/visao-geral.png) | ![Sessão do Claude Code com os cards na barra lateral](docs/screenshots/sessao.png) |
| **Tela dividida** | **Nova sessão** |
| ![Codex e Claude Code lado a lado](docs/screenshots/tela-dividida.png) | ![Formulário de nova sessão com o ícone do seletor de pastas](docs/screenshots/nova-sessao.png) |
| **Configurações** | |
| ![Atalhos, dados extras e avisos](docs/screenshots/configuracoes.png) | |

## Recursos

- Um card por sessão, com o estado, o modelo, o contexto e as tarefas que a CLI informa.
- Sessões em segundo plano: fechar a janela não encerra nada; depois de reiniciar o computador, você escolhe o que retomar.
- Aba Geral com o que precisa de você, as sessões e a atividade recente.
- Tela de aprovação com o diff ou o comando explicado (Claude Code e Codex). Ela nunca aprova nem nega por você.
- Tela dividida em dois painéis, cópia de texto com o mouse, histórico com busca e atalhos configuráveis.
- Sessões encerradas reabertas pelo histórico, retomando a conversa ou começando uma nova.
- Uso de CPU e memória da máquina ao lado do nome, na barra lateral.
- Aviso do sistema quando uma sessão precisa de você ou termina, também com a janela fechada.

## Instalar

Só Linux e WSL. O Palco não compila no macOS nem no Windows nativo.

### Binário da release (linux/amd64)

```sh
base=https://github.com/danielmalka/palco/releases/latest/download
curl -fLO $base/palco-linux-amd64.tar.gz -O $base/SHA256SUMS
sha256sum -c SHA256SUMS
tar -xzf palco-linux-amd64.tar.gz
install -D palco-linux-amd64/palco ~/.local/bin/palco   # uma pasta do seu PATH
```

### Compilar

Com Go 1.26 ou mais novo e `make`:

```sh
git clone https://github.com/danielmalka/palco
cd palco
make build                   # gera bin/palco
```

### Abrir

```sh
palco                  # abre a janela na aba Geral
palco -- claude        # abre a janela com uma sessão nova
palco --encerrar-tudo  # encerra todas as sessões
```

No WSL, rode os comandos dentro da distribuição Linux.

## Requisitos

- Linux ou WSL. As CLIs que você quiser usar, já instaladas e com login feito: o Palco não instala nenhuma.
- Versões em que o estado, o modelo, o contexto e a aprovação foram testados (2026-12-28): Claude Code 2.1.358 e codex-cli 0.180.0. Outras versões podem abrir com "sem dado". OpenCode, Pi e Antigravity não têm versão testada registrada.
- Para copiar com o mouse, um terminal que aceite OSC 52. O Palco foi testado no Windows Terminal e no `foot` (WSL).
- Opcional: `zenity` (ou `kdialog`) para escolher a pasta numa janela do sistema.
- Opcional, para avisos no Linux: `notify-send`; para som, `canberra-gtk-play` ou `paplay`. No WSL o Palco usa o `powershell.exe` do Windows.
- No WSL, o Windows pode desligar a distribuição ociosa, e as sessões junto. `vmIdleTimeout=-1` no `.wslconfig` evita.

## O que o Palco faz na sua máquina

- **Processo em segundo plano.** A primeira abertura inicia um processo, sem terminal, que guarda as sessões e conversa com a janela por um socket em `~/.palco`, acessível só a você. Sem janela e sem sessão, ele sai.
- **Arquivos.** Os dados do Palco ficam em `~/.palco` (socket, histórico, configuração). Nenhum arquivo de configuração do Claude Code ou do Codex é escrito nem alterado.
- **Claude Code.** Na abertura, o Palco passa por `--settings` uma statusline e ganchos, só para aquela sessão. A sua statusline continua sendo chamada e os seus ganchos continuam rodando. Também define `PALCO_SESSION` (identificador da sessão) e, com as tarefas ligadas, `CLAUDE_CODE_ENABLE_TODO_TOOLS=1`.
- **Codex.** Passa por `-c` o título do terminal e a ferramenta de tarefas. O seu `notify` não é tocado.
- **Leitura de arquivos de sessão.** Lê o arquivo de configuração do Claude Code para achar a sua statusline, o fim da transcrição para a tela de aprovação e o fim do arquivo de conversa do Codex para modelo, contexto, tarefas e pedidos.

Se o seu comando já traz `--settings`, `--bare`, `--safe-mode` ou `--restricted`, ou se `CLAUDE_CODE_SAFE_MODE` ou `CLAUDE_CODE_SIMPLE` está definida, o Palco não passa nada ao Claude Code.

`dados_extras = false` em `~/.palco/config.toml` desliga as opções passadas às CLIs. O detalhe de cada uma está em [docs/configuracao.md](docs/configuracao.md).

## Desinstalar

```sh
palco --encerrar-tudo      # encerra as sessões e o processo em segundo plano
rm ~/.local/bin/palco      # o binário, onde você o pôs
rm -rf ~/.palco            # histórico e configuração (apaga de vez)
```

## Depois de reiniciar o computador

"Segundo plano" (`ctrl+] r`) lista o que estava aberto, e você escolhe o que retomar; nada abre sozinho. Voltam a pasta, o programa ou apelido digitado e, no Claude Code e no Codex, a conversa que já tinha resposta. Não voltam: os argumentos digitados à mão, o que estava na tela, o trabalho em curso e a conversa de shell ou de outros programas. Detalhes em [docs/configuracao.md](docs/configuracao.md#retomar-depois-de-reiniciar).

## Avisos

O Palco manda uma notificação quando uma sessão precisa de você, ou termina sem você estar olhando, também com a janela fechada; som, nada ou só "precisa de você" se escolhem na aba Configurações ([detalhes](docs/configuracao.md#avisos-fora-da-janela)). Com a tela dividida, as duas sessões à vista contam como olhando.

## Apelidos do shell

Em "outro comando", ou em `palco -- nome`, o nome pode ser um apelido (`alias`) do seu shell, com argumentos a mais depois. Se não houver programa com esse nome no `PATH`, o Palco pergunta ao `$SHELL` (só zsh ou bash, lendo o `~/.zshrc` ou o `~/.bashrc`) o que o apelido diz e abre o programa direto, sem shell no meio. Um apelido que leva a `claude` ou `codex` ganha o card dessa CLI. Uma função do shell com o mesmo nome de um programa não é usada: o Palco abre o programa do `PATH`. O texto do apelido não é gravado.

O Palco não roda apelido com `;`, `|`, `&&`, `$`, redirecionamento, curinga ou variável antes do programa, nem função do shell: para esses, abra uma sessão de shell. O shell tem 10 segundos para responder; se o arquivo de início demora mais, o apelido não abre. `Esc` em "abrindo…" e `palco --encerrar-tudo` cancelam a abertura.

## Escolher a pasta

Em "nova sessão" (também no painel novo da tela dividida), o ícone 📁 ao lado do caminho abre o seletor de pastas do Linux, na pasta escolhida no formulário (ou na pessoal). Clique nele, ou vá até ele com ↓ ou Tab e aperte Enter ou espaço. A pasta escolhida vai para o campo "outra"; cancelar não muda nada. Com o seletor aberto o formulário continua usável: se você mudar a pasta ou sair dele, a resposta é ignorada, e sair do formulário fecha o seletor.

O `zenity` é opcional (sem ele, o `kdialog` serve). Sem nenhum dos dois, ou sem tela gráfica (`DISPLAY` ou `WAYLAND_DISPLAY`, como numa sessão SSH comum), o ícone não aparece e você digita o caminho.

## Limite

O Palco guarda até 100 sessões abertas, contando as de segundo plano.

## Dividir a tela

A tela mostra duas sessões, lado a lado ou uma em cima da outra.

- **Dividir:** o botão `Dividir`, na ponta direita do cabeçalho da sessão, ou `ctrl+] d`. Escolha a direção do painel novo (direita, esquerda, em cima ou embaixo) com as setas e Enter, ou com um clique; Esc cancela.
- **O que entra no painel:** depois da direção abre "nova sessão", com a pasta da sessão atual já marcada. Para pôr ali uma sessão já aberta, clique no card dela ou use `ctrl+] 1-9`. A tela só se divide quando a sessão chega; Esc ou uma falha não mudam nada. A mesma sessão não fica nos dois painéis.
- **Foco:** só um painel recebe o que você digita. Ele tem o cursor, o nome em destaque e o sinal `❯`. Vá ao outro com `ctrl+] o` ou um clique.
- **Tamanho:** `ctrl+] +` e `ctrl+] -` aumentam e diminuem o painel em foco; também dá para arrastar a divisória com o mouse (as CLIs redesenham quando você solta). Cada painel fica entre 20% e 80%.
- **Outra sessão:** escolher uma sessão que não está à vista troca a do painel em foco. Anterior e próxima pulam a do outro painel.
- **Fechar:** fechar ou mandar ao segundo plano a sessão de um painel deixa a outra na tela inteira. Uma sessão que termina sozinha continua no painel até você fechar o card.
- **Desfazer:** o botão `Desfazer` ou `ctrl+] u` volta a uma sessão na tela e mantém as duas abertas.
- **Tela estreita:** lado a lado pede 60 colunas por painel: a partir de 128 colunas de janela (abaixo de 156 a barra vira ícones para caber). Em janela menor, como 80 colunas, só há em cima e embaixo, e uma divisão lado a lado é desenhada assim até caber de novo. Sem 5 linhas por painel, só o painel em foco aparece.
- **Ao reabrir:** fechar a janela e abrir de novo traz a divisão. Depois de reiniciar o computador, não.

## Copiar texto

Arraste com o botão esquerdo dentro de um painel e solte: o trecho vai para a área de transferência, a seleção fica em destaque enquanto você arrasta e a última linha avisa "texto copiado".

- Arrastar sempre seleciona, também nas CLIs que usam o mouse. O clique sem arrastar e a rolagem continuam indo para a CLI (o clique chega quando você solta o botão).
- A seleção não sai do painel onde começou e só vale para o que está na tela: arrastar até a borda não rola.
- O texto sai sem a barra lateral, sem caracteres de controle e sem espaços no fim das linhas. Texto escondido (oculto ou quase da cor do fundo) sai como espaços, e caracteres invisíveis são removidos.
- Limite: uma linha quebrada só pela largura do painel sai em duas.
- A cópia usa a sequência OSC 52, que o terminal precisa aceitar (o Windows Terminal aceita). Só o seu gesto grava na área de transferência; o OSC 52 enviado pela CLI não é repassado.

## Atualizar

Ao trocar de versão, as sessões antigas continuam vivas no processo da versão antiga. Para encerrá-las e passar a usar a nova, rode `palco --encerrar-tudo`. Isso vale para dividir a tela: enquanto o processo antigo estiver rodando, o Palco só avisa que ele é antigo, e nada é encerrado sozinho.

## Atalhos

O prefixo é `ctrl+]`: aperte o prefixo, solte e aperte a tecla. Na tela de sessão, o resto vai para a CLI, menos por um instante (300 ms) quando a sessão da frente muda sem você pedir, para uma tecla não cair na sessão errada. Quando a área do programa em foco muda de lugar ou de tamanho sem isso (o outro painel sumiu ou a janela foi redimensionada), só os cliques param por 300 ms.

| Atalho | O que faz |
|---|---|
| `ctrl+] g` | aba Geral |
| `ctrl+] n` | nova sessão |
| `ctrl+] r` | segundo plano |
| `ctrl+] h` | histórico |
| `ctrl+] c` | configurações |
| `ctrl+] k` | sessão anterior |
| `ctrl+] j` | próxima sessão |
| `ctrl+] 1-9` | ir para a sessão de 1 a 9 |
| `ctrl+] d` | dividir a tela |
| `ctrl+] o` | ir ao outro painel |
| `ctrl+] +` | aumentar o painel em foco |
| `ctrl+] -` | diminuir o painel em foco |
| `ctrl+] u` | desfazer a divisão |
| `ctrl+] x` | fechar a sessão, nas abas Sessão e Segundo plano |
| `ctrl+] q` | sair sem encerrar nada |
| `ctrl+] ?` | mostrar os atalhos |
| `ctrl+] ctrl+]` | enviar `ctrl+]` à CLI |
| `/` | buscar no histórico, sem prefixo |

Nas telas do próprio Palco, setas, Enter, Esc e a tecla de busca funcionam sem o prefixo. O mouse escolhe cards, botões e linhas, e a roda rola a barra e as abas Geral, Histórico e Configurações.

Com a tela dividida, o mouse só chega ao programa do painel em foco: o primeiro clique no outro painel muda o foco e não é repassado (os cliques seguintes passam depois de 600 ms), e a roda e o movimento fora do foco são ignorados. Arrastar copia o texto (veja [Copiar texto](#copiar-texto)).

### Como trocar

Na aba Configurações (`ctrl+] c`, ou um clique), escolha a linha com as setas, aperte Enter e depois a tecla nova. A troca vale na hora e é gravada em `~/.palco/config.toml`; o resto do arquivo, com os seus comentários, fica como está. Você também pode editar o arquivo à mão: vale na próxima vez que abrir o Palco ou a aba. As chaves estão em [docs/configuracao.md](docs/configuracao.md).

Ao fechar uma sessão viva, o Palco pergunta: deixar em 2º plano, encerrar ou cancelar. Abaixo de 112 colunas a barra vira ícones.

## Histórico

`ctrl+] h` abre as sessões que já rodaram, separadas por dia, com hora, CLI, projeto, título e resultado. `/` busca por título, projeto ou CLI; Esc limpa e, apertado de novo, volta à sessão. O Palco guarda título, projeto, CLI, datas, resultado, a pasta inteira, o nome digitado para abrir (sem argumentos), o identificador da conversa e, quando a pasta foi aberta por um link, para onde ele levava; nunca o texto dela, em `~/.palco/history.jsonl`, e nunca apaga sozinho: para limpar, apague o arquivo. Detalhes em [docs/configuracao.md](docs/configuracao.md#histórico).

Para reabrir uma sessão encerrada, escolha a linha com as setas e aperte Enter, ou clique nela. O Palco pergunta "Retomar a conversa" (já marcada) ou "Começar nova"; as duas abrem o mesmo programa ou apelido na mesma pasta, sem os argumentos digitados à mão, e Esc não abre nada. Só há "Começar nova" quando a conversa não pode ser retomada (shell, outros programas, conversa sem resposta ou já aberta em outra sessão). Uma sessão ainda aberta, ou uma linha sem pasta ou programa gravados, não abre, e a última linha diz por quê. Se a pasta não é sua ou mudou, o Palco pede confirmação; se não existe, mostra o erro. Com um processo antigo em segundo plano, o histórico não reabre: rode `palco --encerrar-tudo`.

## Uso da máquina

Ao lado de "Palco", a barra mostra `cpu 23% · mem 61%`: quanto a máquina (no WSL, a distribuição e o que mais roda na máquina virtual do WSL) usa de processador e de memória, atualizado a cada 2 s. A janela lê `/proc/stat` e `/proc/meminfo`; o que não puder ser lido não aparece, e o de CPU surge na segunda leitura. Com a barra em ícones (abaixo de 112 colunas), o medidor some.

## Modelo, contexto e tarefas

Ao abrir o Claude Code, o Palco passa uma statusline só para aquela sessão, para mostrar no card o modelo e quanto do contexto foi usado. A sua statusline continua sendo chamada e nenhum arquivo do Claude Code é alterado. Para desligar, ponha `dados_extras = false` em `~/.palco/config.toml`. O que é passado está em [docs/configuracao.md](docs/configuracao.md).

No Codex, o Palco passa por `-c`, só naquela sessão, o título do terminal (o seu `notify` não é tocado) e lê o modelo e o contexto do arquivo da conversa, a partir da primeira resposta. No OpenCode, no Pi e no Antigravity o card ainda mostra "sem dado".

| CLI | Estado | Modelo e contexto | Tema | Tarefas |
|---|---|---|---|---|
| Claude Code | o que a CLI emitir (OSC 7501) | sim | sim | sim |
| Codex | o que a CLI emitir | sim, da primeira resposta em diante | sim | sim |
| OpenCode | o que a CLI emitir | sem dado | o título que definir | sem dado |
| Pi | o que a CLI emitir | sem dado | sem dado | sem dado |
| Antigravity | o que a CLI emitir | sem dado | sem dado | sem dado |

O estado de cada uma está em [Estado no card](#estado-no-card). No Pi e no Antigravity, o campo Modelo da nova sessão vira `--model`; vazio, vale o padrão da CLI.

As duas CLIs abrem com a ferramenta de tarefas ligada: o card mostra `3/7` e a aba Geral, o que foi feito (✓) e o que falta (○). Para desligar, ponha `tarefas = false` no mesmo arquivo. Nenhum arquivo do Codex é alterado.

## Aba Geral

É a primeira tela de `palco` sem comando, também ao voltar a sessões que continuaram vivas. `ctrl+] g` ou um clique na aba volta a ela. Com sessões esperando por você, a aba mostra `Geral !N`.

- **PRECISA DE VOCÊ**: as sessões que esperam resposta, na barra ou em 2º plano, com o projeto e a frase curta que a CLI deu, ou "precisa de você". A frase pode trazer um comando: ela só aparece na tela, limpa e cortada, e não é gravada. Sem nenhuma, "✓ nada esperando".
- **SESSÕES**: projeto, tema, estado e há quanto tempo cada uma está aberta.
- **ATIVIDADE RECENTE**: hora, projeto e o que houve (começou, precisa de você, terminou, saiu), também com a janela fechada. O processo em segundo plano guarda as últimas 50 só em memória; a tela mostra até 6.

Setas escolhem a linha, Enter (ou o clique) vai à sessão e Esc volta à aba Sessão. Uma sessão em 2º plano volta à barra quando você vai a ela. O Palco não responde nada por você.

## Aprovação

Em **PRECISA DE VOCÊ**, Enter (ou `ver ▶`) numa sessão do Claude Code ou do Codex que contou o que quer fazer abre a tela de aprovação: o resumo da CLI ou a última frase do agente; numa edição, os arquivos com as linhas novas (`+`) e removidas (`-`); num comando, o comando inteiro, parte por parte, com explicação e alertas. Sem esses dados, Enter vai direto para a sessão.

**A tela não aprova nem nega nada.** Você responde na própria CLI: Enter leva até ela, Esc volta, setas, PgUp, PgDn, Home e End rolam.

Os alertas vêm primeiro. O resumo aparece em até 4 linhas, dizendo se é da CLI ou do agente. Caractere que não apareceria é marcado (`␍`, `‹U+200B›`), a tela diz que há caracteres escondidos e não separa o comando; letra de outro alfabeto no meio de palavra latina também gera alerta. O que foi cortado é dito. Só é separado o que dá para ler por inteiro: texto, aspas simples e `$NOME` ou `${NOME}` entre aspas duplas (mostrado como escrito, sem o valor). `$X` fora de aspas, `$(…)`, crase, `{a,b}`, comentário, quebra de linha ou curinga no lugar do programa fazem o comando aparecer sem alteração.

O que ela não garante:

- A explicação vem de regras fixas e os alertas, de uma lista fixa. Comando sem alerta **não** é comando seguro. Vale a pergunta que a CLI mostra.
- Com mais de um pedido, a tela lista todos, do mais antigo ao mais novo; a CLI pergunta um de cada vez, e um já aprovado pode continuar na lista até a ferramenta terminar.
- O Claude Code não informa números de linha, nem o que sai num arquivo escrito inteiro ("sem dado").
- No Codex os dados vêm do arquivo da conversa, de formato interno: só chamadas simples de comando e de `apply_patch` são lidas. Na dúvida (outra chamada pendente, campo desconhecido, trecho não lido), a tela não abre.
- Nada do pedido é gravado em disco.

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

O tema, em até duas linhas, vem do título que o programa define; no Claude Code, o nome da sessão, quando houver, vale no lugar dele. No Codex é o título da conversa.

Só uma sessão do Claude Code `ocioso` ou `terminou`, sem tarefa em segundo plano, fecha sem pedir confirmação. Todas as outras sessões vivas pedem.

Um programa que morre dentro de um shell sem apagar o próprio relato deixa o card com o último estado. O card só se limpa se o shell marcar o prompt (OSC 133 A), se outro relato chegar ou com `reset`.

Sessões abertas antes da atualização continuam no processo em segundo plano antigo e mostram "sem dado" até serem encerradas (`palco --encerrar-tudo`) e reabertas.

## Contribuir

Problemas e ideias vão para as [issues](https://github.com/danielmalka/palco/issues). Antes de mandar código, leia o [CONTRIBUTING.md](CONTRIBUTING.md).

## Licença

[MIT](LICENSE). As licenças das dependências compiladas no binário estão em [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
