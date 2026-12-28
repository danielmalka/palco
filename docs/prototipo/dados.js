/* Invented data only. */
const PROV = {
  claude:   { s: '✻', c: 'f-laranja', nome: 'Claude Code' },
  codex:    { s: '◈', c: 'f-ciano',   nome: 'Codex' },
  opencode: { s: '▣', c: 'f-roxo',    nome: 'OpenCode' },
  shell:    { s: '$', c: 'f-dim',     nome: 'shell' },
};
const ESTADO = {
  trabalhando: { s: '⠿', c: 'f-azul',     t: 'trabalhando' },
  precisa:     { s: '!', c: 'f-amarelo',  t: 'PRECISA DE VOCÊ' },
  ocioso:      { s: '○', c: 'f-dim',      t: 'ocioso' },
  terminou:    { s: '✓', c: 'f-verde',    t: 'terminou' },
  erro:        { s: '✗', c: 'f-vermelho', t: 'erro' },
};
const SESSOES = [
  { id: 1, prov: 'claude', modelo: 'Sonnet 5.6', projeto: 'loja-aurora', estado: 'precisa', ap: 'edicao', tempo: '12 min', ctx: 34, usado: '68k', total: '200k', feitas: 3, tarefas: 7,
    frases: ['criando portal do cliente', 'criando portal do cliente com design system personalizado'],
    feito: ['tela de login do cliente', 'lista de pedidos', 'testes da lista'], falta: ['limite de requisições na API', 'tela de perfil'] },
  { id: 2, prov: 'codex', modelo: 'GPT-6.3', projeto: 'api-farol', estado: 'precisa', ap: 'comando', tempo: '27 min', ctx: 56, usado: '145k', total: '258k', feitas: 2, tarefas: 4,
    frases: ['corrigindo cálculo de frete', 'corrigindo frete para CEP de área remota'],
    feito: ['teste que reproduz o erro', 'correção da faixa de CEP'], falta: ['rodar a suíte', 'atualizar o changelog'] },
  { id: 7, prov: 'claude', modelo: 'Sonnet 5.6', projeto: 'portal-ipe', estado: 'precisa', ap: 'perigoso', tempo: '8 min', ctx: 41, usado: '82k', total: '200k',
    frases: ['publicando a central de ajuda', 'publicando a central de ajuda com a busca nova'],
    feito: ['gerou o build'], falta: ['enviar para o repositório'] },
  { id: 3, prov: 'claude', modelo: 'Opus 5.6', projeto: 'loja-aurora', estado: 'trabalhando', tempo: '4 min', ctx: 71, usado: '142k', total: '200k',
    frases: ['revisando o checkout', 'revisando o checkout: cupom e parcelas', 'medindo o tempo do checkout'],
    feito: ['leu o fluxo de pagamento'], falta: ['relatório da revisão'] },
  { id: 4, prov: 'opencode', modelo: 'DeepSeek V4.1', projeto: 'estudio-pipa', estado: 'terminou', tempo: '41 min', ctx: null,
    frases: ['migrando imagens para webp'], feito: ['converteu 212 imagens', 'atualizou os links'], falta: [] },
  { id: 5, prov: 'shell', modelo: 'shell', projeto: 'api-farol', estado: 'erro', tempo: '2 min', ctx: null,
    frases: ['servidor local parou (porta ocupada)'], feito: [], falta: ['subir o servidor de novo'] },
  { id: 6, prov: 'claude', modelo: 'Haiku 5.5', projeto: 'portal-lume', estado: 'ocioso', tempo: '1 h', ctx: 9, usado: '18k', total: '200k',
    frases: ['ajustando textos da ajuda'], feito: ['revisou 4 páginas'], falta: [] },
];
const FUNDO = [
  { prov: 'claude', modelo: 'Sonnet 5.6', projeto: 'portal-lume', estado: 'trabalhando', ha: 'há 2 h', frase: 'gerando relatório mensal de acessos', tempo: '2 h', ctx: 48, usado: '96k', total: '200k',
    previa: ['● Li 14 arquivos de registro', '● Escrevendo relatorios/acessos.md', '  ⠿ agrupando por semana…'] },
  { prov: 'codex', modelo: 'GPT-6.3', projeto: 'estudio-pipa', estado: 'precisa', ha: 'há 5 h', frase: 'publicando galeria nova', tempo: '5 h', ctx: 22, usado: '57k', total: '258k',
    previa: ['• Pronto para publicar a galeria.', '  Posso rodar o envio?', '  [y] sim   [n] não'] },
  { prov: 'opencode', modelo: 'DeepSeek V4.1', projeto: 'api-farol', estado: 'ocioso', ha: 'ontem', frase: 'estudando cache de cotações', tempo: '1 dia', ctx: null,
    previa: ['Comparei duas opções de cache.', 'Qual você prefere seguir?'] },
];
const ATIVIDADE = [
  ['14:32', 1, 'pediu aprovação para editar 2 arquivos'], ['14:31', 2, 'pediu aprovação para rodar um comando'],
  ['14:30', 7, 'pediu aprovação para um comando perigoso'], ['14:28', 3, 'começou a revisar o checkout'], ['14:20', 4, 'terminou a migração das imagens'],
  ['14:18', 5, 'o processo saiu com código 1'], ['14:02', 1, 'concluiu: testes da lista'],
];
const HISTORICO = [
  ['hoje', [['14:20', 'opencode', 'estudio-pipa', 'migrou imagens para webp', '✓'], ['11:05', 'claude', 'loja-aurora', 'tela de login do cliente', '✓'], ['09:40', 'codex', 'api-farol', 'investigou frete errado', '✓']]],
  ['ontem', [['18:12', 'claude', 'portal-lume', 'busca na central de ajuda', '✓'], ['16:47', 'codex', 'loja-aurora', 'cupom duplicado no checkout', '✗'], ['10:03', 'claude', 'api-farol', 'documentou a rota de cotação', '✓']]],
  ['sexta, 25/12', [['15:30', 'opencode', 'estudio-pipa', 'miniaturas da galeria', '✓'], ['09:12', 'claude', 'loja-aurora', 'layout da lista de pedidos', '✓']]],
];
const DIFF = [
  { arq: 'src/servidor.ts', mais: 4, menos: 1, linhas: [
    [1, ' ', 'import { App } from "framework"'], [2, '+', 'import { limite } from "./limite"'], [3, ' ', 'import { pedidos } from "./rotas/pedidos"'],
    [4, ' ', ''], [5, ' ', 'const app = new App()'], [6, '-', 'app.use(registro())'], [6, '+', 'app.use(registro({ semCorpo: true }))'],
    [7, '+', 'app.use("/v1/*", limite({ max: 60, janelaMs: 60000 }))'], [8, '+', ''], [9, ' ', 'app.route("/v1/pedidos", pedidos)']] },
  { arq: 'test/limite.test.ts', mais: 3, menos: 0, linhas: [
    [1, '+', 'test("a 61a chamada recebe 429", async () => {'], [2, '+', '  await chamar(61)'], [3, '+', '})']] },
];
/* Each part: [text, color, kind, explanation, dangerous] */
const COMANDOS = {
  comum: { resumo: 'Roda só os testes de frete, sem usar resultado em cache. Não altera arquivos.', partes: [
    ['go test', 'f-azul', 'programa', 'roda os testes do Go'],
    ['./internal/frete/...', 'f-ciano', 'caminho', 'só a pasta do frete e o que está dentro'],
    ['-run TestFaixaRemota', 'f-roxo', 'opção', 'só os testes com esse nome'],
    ['-count=1', 'f-roxo', 'opção', 'ignora o cache e executa de novo']] },
  perigoso: { resumo: 'Apaga a pasta de build e FORÇA o envio para o ramo principal. O que outra pessoa enviou pode ser perdido.', partes: [
    ['rm', 'f-azul', 'programa', 'apaga arquivos'],
    ['-rf', 'f-vermelho', 'PERIGO', 'apaga tudo dentro, sem perguntar', true],
    ['./build', 'f-ciano', 'caminho', 'a pasta que será apagada'],
    ['&&', 'f-dim', 'ligação', 'só segue se o anterior deu certo'],
    ['git push', 'f-azul', 'programa', 'envia commits para o servidor'],
    ['--force', 'f-vermelho', 'PERIGO', 'sobrescreve o histórico do servidor', true],
    ['origin main', 'f-amarelo', 'destino', 'o ramo principal do repositório']] },
};
