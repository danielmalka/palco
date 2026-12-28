# Protótipo do Palco

Referência visual da primeira entrega, com dados fictícios. Não é base de código: o aplicativo será escrito em Go, e nada daqui executa de verdade.

![Uma sessão passa a precisar de você, o card pisca e a aprovação mostra o diff](imagens/palco.gif)

## Como abrir

Abra `index.html` no navegador, ou sirva a pasta: `python3 -m http.server 8765 --bind 127.0.0.1`.
Com `?parado` antes do `#`, a tela não anima (bom para captura): `index.html?parado#geral`.

## Telas

- `#geral`: o que precisa de você, sessões e atividade
- `#sessao-claude`, `#sessao-codex`: a CLI dentro do Palco
- `#aprovar-edicao`: resumo e diff
- `#aprovar-comando`, `#aprovar-comando-perigoso`: comando explicado
- `#segundo-plano`: sessões para retomar
- `#historico`: busca por dia
- `#nova-sessao`: CLI, pasta e modelo
- `#fechar`: confirmação ao fechar
- `#configuracoes`: prefixo, atalhos e notificação
- `#vazio`: nenhuma sessão
- `#estreito`: 80 colunas

## Prints

**Geral**

![Geral](imagens/geral.png)

**Sessão com Claude Code**

![Sessão com Claude Code](imagens/sessao-claude.png)

**Sessão com Codex**

![Sessão com Codex](imagens/sessao-codex.png)

**Aprovar edição**

![Aprovar edição](imagens/aprovar-edicao.png)

**Aprovar comando**

![Aprovar comando](imagens/aprovar-comando.png)

**Aprovar comando perigoso**

![Aprovar comando perigoso](imagens/aprovar-comando-perigoso.png)

**Segundo plano**

![Segundo plano](imagens/segundo-plano.png)

**Histórico**

![Histórico](imagens/historico.png)

**Nova sessão**

![Nova sessão](imagens/nova-sessao.png)

**Fechar sessão**

![Fechar sessão](imagens/fechar.png)

**Configurações**

![Configurações](imagens/configuracoes.png)

**Nenhuma sessão**

![Nenhuma sessão](imagens/vazio.png)

**80 colunas**

![80 colunas](imagens/estreito.png)
