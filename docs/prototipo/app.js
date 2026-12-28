/* State, addresses, shortcuts, settings screen and window sizing. */
const parado = new URLSearchParams(location.search).has('parado');
const calmo = { matches: parado || matchMedia('(prefers-reduced-motion: reduce)').matches };
document.documentElement.classList.toggle('parado', parado);
const term = document.getElementById('term');
const PASTAS = ['~/codigo/loja-aurora', '~/codigo/api-farol', '~/codigo/estudio-pipa', '~/codigo/portal-lume'];
const MODELOS = { claude: ['Sonnet 5.6', 'Opus 5.6', 'Haiku 5.5'], codex: ['GPT-6.3'], opencode: ['DeepSeek V4.1'], shell: ['shell'] };
const est = { tela: 'geral', sel: 1, estreita: false, forcaEstreita: false, vazio: false, cmd: 'comum', fsel: 0, busca: '', buscando: false,
  rol: 0, visto: '', confirma: null, acoes: [], foco: 0, tick: 0, nova: { cli: 'claude', pasta: 0, modelo: 0 }, campo: 0,
  cfg: 0, gravando: false, ajuda: false, prefixo: 'ctrl+]', armado: false, aviso: 'sistema' };

/* [id, key after the prefix, label] */
const ATALHOS = [['geral', 'g', 'ir para a Geral'], ['nova', 'n', 'nova sessão'], ['resgatar', 'r', 'segundo plano'], ['historico', 'h', 'histórico'],
  ['config', 'c', 'configurações'], ['anterior', 'k', 'sessão anterior'], ['proxima', 'j', 'próxima sessão'], ['fechar', 'x', 'fechar a sessão'], ['ajuda', '?', 'mostrar os atalhos']];
const teclas = Object.fromEntries(ATALHOS.map(a => [a[0], a[1]]));
const atalho = id => `${est.prefixo} ${teclas[id]}`;
/* Keys other programs already use; taking one as prefix steals it from them. */
const OCUPADAS = { 'ctrl+a': 'screen e início de linha no shell', 'ctrl+b': 'tmux, herdr e Claude Code', 'ctrl+c': 'interromper', 'ctrl+d': 'sair', 'ctrl+g': 'editor no Claude Code e Codex',
  'ctrl+o': 'Claude Code e Codex', 'ctrl+r': 'busca no histórico', 'ctrl+t': 'Claude Code e Codex', 'ctrl+w': 'apagar palavra', 'ctrl+z': 'suspender' };
function conflitos() {
  const out = [];
  if (OCUPADAS[est.prefixo]) out.push(`${est.prefixo} já é usado por: ${OCUPADAS[est.prefixo]}`);
  for (const [id, , nome] of ATALHOS) {
    const igual = ATALHOS.find(o => o[0] !== id && teclas[o[0]] === teclas[id]);
    if (igual) out.push(`"${teclas[id]}" repetida: ${nome} e ${igual[2]}`);
  }
  return [...new Set(out)];
}

const atual = () => SESSOES.find(s => s.id === est.sel) || SESSOES[0];
const frase = s => s.frases[calmo.matches ? s.frases.length - 1 : Math.floor(est.tick / 2) % s.frases.length];
const simbolo = s => s.estado === 'trabalhando' && !calmo.matches ? '⠋⠙⠹⠸⠼⠴⠦⠧'[est.tick % 8] : ESTADO[s.estado].s;
const visiveis = () => est.vazio ? [] : SESSOES;

function ir(tela, id) { Object.assign(est, { tela, buscando: false, confirma: null, gravando: false, ajuda: false }); if (id) est.sel = id; render(); }
function abrirSessao(id) { ir('sessao', id); }
function verAprovacao(s) {
  if (s.ap === 'edicao') return ir('edicao', s.id);
  est.cmd = s.ap === 'perigoso' ? 'perigoso' : 'comum';
  ir(s.ap ? 'comando' : 'sessao', s.id);
}
function fechar(s) {
  if (s.estado === 'trabalhando' || s.estado === 'precisa') { est.confirma = { s, acao: 'fechar' }; est.foco = 0; return render(); }
  remover(SESSOES, s);
}
function remover(lista, s) {
  lista.splice(lista.indexOf(s), 1);
  est.confirma = null;
  if (lista === SESSOES && s.id === est.sel && SESSOES.length) est.sel = SESSOES[0].id;
  if (!SESSOES.length) est.vazio = true;
  render();
}

function config(x, w) {
  G.txt(x + 1, 2, 'CONFIGURAÇÕES', 'neg');
  G.txt(x + 17, 2, '↑ ↓ escolhem · Enter altera', 'f-dim', w - 18);
  const linha = (y, i, rotulo, valor, fn) => {
    const on = est.cfg === i;
    G.fundo(x + 1, y, Math.min(w - 2, 62), 1, on ? 'b-sel' : '');
    G.txt(x + 2, y, on ? '❯' : ' ', 'neg f-azul');
    G.txt(x + 4, y, rotulo, on ? 'neg' : '', 34);
    G.txt(x + 40, y, on && est.gravando ? 'aperte a tecla…' : valor, on && est.gravando ? 'f-amarelo neg' : 'f-ciano neg', w - 41);
    G.alvo(x + 1, y, w - 2, 1, () => { est.cfg = i; fn(); });
  };
  const gravar = () => { est.gravando = true; render(); };
  G.txt(x + 1, 4, 'Tecla de prefixo', 'neg f-ciano');
  linha(5, 0, 'antes de todo atalho do Palco', est.prefixo, gravar);
  G.txt(x + 1, 7, 'Atalhos (depois do prefixo)', 'neg f-ciano');
  ATALHOS.forEach(([id, , nome], i) => linha(8 + i, i + 1, nome, teclas[id], gravar));
  let y = 9 + ATALHOS.length;
  const erros = conflitos();
  if (!erros.length) G.txt(x + 2, y++, '✓ nenhum conflito conhecido', 'f-verde');
  erros.slice(0, 3).forEach(t => G.txt(x + 2, y++, '▲ conflito: ' + t, 'neg f-amarelo', w - 3));
  G.txt(x + 1, ++y, 'Quando uma sessão precisar de você', 'neg f-ciano');
  [['sistema', 'notificação do sistema'], ['som', 'só um som'], ['nada', 'nada']].forEach(([v, t], k) => {
    linha(++y, ATALHOS.length + 1 + k, (est.aviso === v ? '(•) ' : '( ) ') + t, '', () => { est.aviso = v; render(); });
  });
  y += 2;
  const arquivo = [`prefixo = "${est.prefixo}"`, `notificacao = "${est.aviso}"`, '', '[atalhos]', ...ATALHOS.map(([id]) => `${id} = "${teclas[id]}"`)];
  const h = Math.min(arquivo.length + 2, G.rows - y - 1);
  if (h < 4) return G.txt(x + 1, G.rows - 1, 'arquivo: ~/.palco/config.toml', 'f-dim', w - 2);
  G.caixa(x + 1, y, Math.min(w - 2, 62), h, 'f-dim', '~/.palco/config.toml');
  arquivo.slice(0, h - 2).forEach((t, i) => G.txt(x + 3, y + 1 + i, t, 'f-dim', w - 6));
}
function ajuda() {
  const w = 46, h = ATALHOS.length + 4, x = Math.floor((G.cols - w) / 2), y = 6;
  G.alvos = [];
  G.fundo(x, y, w, h, 'b-sel');
  G.caixa(x, y, w, h, 'f-azul neg', 'Atalhos');
  ATALHOS.forEach(([id, , nome], i) => { G.txt(x + 3, y + 2 + i, atalho(id), 'neg f-ciano'); G.txt(x + 18, y + 2 + i, nome); });
  G.alvo(x, y, w, h, () => { est.ajuda = false; render(); });
}

const DESENHO = { geral, sessao, edicao, comando, resgatar, historico, nova, config };
const medida = () => {
  const s = document.createElement('span');
  s.textContent = '0'.repeat(100);
  term.append(s);
  const r = s.getBoundingClientRect();
  const out = [r.width / 100, parseFloat(getComputedStyle(term).fontSize) * 1.2];
  s.remove();
  return out;
};
function render() {
  const [cw, ch] = medida();
  const cabemC = Math.floor(innerWidth / cw), cabemL = Math.floor(innerHeight / ch);
  /* a small window gets the 80-column layout; below that the page scrolls instead of squeezing letters */
  est.estreita = est.forcaEstreita || cabemC < 112;
  const cols = est.forcaEstreita ? 80 : Math.max(est.estreita ? 80 : 122, cabemC);
  const rows = Math.max(40, cabemL), w = est.estreita ? 6 : 34;
  G.novo(cols, rows);
  G.rows = rows - 1; /* last row is the status line */
  lado(w);
  for (let y = 0; y < G.rows; y++) G.txt(w, y, '│', 'f-dim');
  const x = w + 1, rw = cols - x;
  abas(x, rw);
  if (!visiveis().length && ['geral', 'sessao', 'edicao', 'comando'].includes(est.tela)) vazio(x, rw);
  else DESENHO[est.tela](x, rw);
  if (est.confirma) confirmacao();
  if (est.ajuda) ajuda();
  G.rows = rows;
  G.fundo(0, rows - 1, cols, 1, 'b-sel');
  if (est.armado) G.txt(1, rows - 1, `${est.prefixo} …  aperte a tecla do atalho (Esc cancela)`, 'neg f-amarelo');
  else { const fim = G.txt(1, rows - 1, `${atalho('ajuda')}  atalhos`, 'f-dim'); G.alvo(1, rows - 1, fim - 1, 1, () => { est.ajuda = !est.ajuda; render(); }); }
  G.desenha(term);
}

/* ---------- addresses ---------- */
const ENDERECOS = {
  'geral': () => ir('geral', 1), 'sessao-claude': () => ir('sessao', 1), 'sessao-codex': () => ir('sessao', 2),
  'aprovar-edicao': () => ir('edicao', 1), 'aprovar-comando': () => { est.cmd = 'comum'; ir('comando', 2); },
  'aprovar-comando-perigoso': () => { est.cmd = 'perigoso'; ir('comando', 7); }, 'segundo-plano': () => ir('resgatar'),
  'historico': () => ir('historico'), 'nova-sessao': () => ir('nova'), 'configuracoes': () => ir('config'),
  'fechar': () => { ir('geral', 1); fechar(atual()); }, 'vazio': () => { est.vazio = true; ir('geral'); },
  'estreito': () => { est.forcaEstreita = true; ir('geral', 1); },
};
function abrirEndereco() {
  Object.assign(est, { forcaEstreita: false, vazio: !SESSOES.length, fsel: 0, rol: 0, visto: '', armado: false });
  (ENDERECOS[location.hash.slice(1)] || ENDERECOS.geral)();
}

/* ---------- input ---------- */
const larguraBarra = () => est.estreita ? 6 : 34;
term.addEventListener('click', ev => { const a = G.achar(term, ev); if (a) a.fn(); });
term.addEventListener('mousemove', ev => { term.style.cursor = G.achar(term, ev) ? 'pointer' : 'default'; });
term.addEventListener('wheel', ev => {
  const r = term.getBoundingClientRect();
  if (Math.floor((ev.clientX - r.left) / (r.width / G.cols)) >= larguraBarra() || !ev.deltaY || !G.alvos.some(a => a.rola)) return;
  ev.preventDefault();
  rolar(Math.sign(ev.deltaY));
}, { passive: false });

function comPrefixo(k) {
  const id = (ATALHOS.find(a => teclas[a[0]] === k) || [])[0];
  if (/^[1-9]$/.test(k) && visiveis()[k - 1]) return abrirSessao(visiveis()[k - 1].id);
  if (id === 'ajuda') { est.ajuda = !est.ajuda; return render(); }
  if (id === 'anterior' || id === 'proxima') {
    const l = visiveis(); if (!l.length) return render();
    const s = l[(l.indexOf(atual()) + (id === 'proxima' ? 1 : -1) + l.length) % l.length];
    return est.tela === 'sessao' ? abrirSessao(s.id) : (est.sel = s.id, render());
  }
  if (id === 'fechar') return visiveis().length ? fechar(atual()) : render();
  if (id) return ir(id);
  render();
}
function nomeTecla(ev) {
  if (ev.ctrlKey) {
    const k = ev.code === 'BracketRight' ? ']' : ev.code === 'Space' ? 'espaço' : ev.key.toLowerCase();
    return k === 'control' ? '' : 'ctrl+' + k;
  }
  return ev.key.length === 1 ? ev.key.toLowerCase() : '';
}
function mover(d) {
  if (est.confirma) est.foco = (est.foco + d + est.acoes.length) % est.acoes.length;
  else if (est.tela === 'config') est.cfg = (est.cfg + d + ATALHOS.length + 4) % (ATALHOS.length + 4);
  else if (est.tela === 'resgatar') est.fsel = (est.fsel + d + FUNDO.length) % (FUNDO.length || 1);
  else if (est.tela === 'edicao') est.fsel = (est.fsel + d + DIFF.length) % DIFF.length;
  else if (est.tela === 'nova') est.campo = (est.campo + d + 3) % 3;
  else if (est.tela === 'geral' && visiveis().length) { const l = visiveis(); est.sel = l[(l.indexOf(atual()) + d + l.length) % l.length].id; }
  render();
}
function trocarValor(d) {
  const n = est.nova, clis = Object.keys(PROV), roda = (i, t) => (i + d + t) % t;
  if (est.campo === 0) { n.cli = clis[roda(clis.indexOf(n.cli), clis.length)]; n.modelo = 0; }
  else if (est.campo === 1) n.pasta = roda(n.pasta, PASTAS.length);
  else n.modelo = roda(n.modelo, MODELOS[n.cli].length);
  render();
}
function gravarTecla(ev) {
  if (ev.key === 'Escape') { est.gravando = false; return render(); }
  const t = nomeTecla(ev);
  if (!t || (est.cfg === 0) !== ev.ctrlKey) return; /* prefix needs ctrl, shortcuts do not */
  if (est.cfg === 0) est.prefixo = t; else teclas[ATALHOS[est.cfg - 1][0]] = t;
  est.gravando = false;
  render();
}
function digitarBusca(k) {
  if (k === 'Escape') { est.busca = ''; est.buscando = false; }
  else if (k === 'Enter') est.buscando = false;
  else if (k === 'Backspace') est.busca = est.busca.slice(0, -1);
  else if (k.length === 1) est.busca += k;
  else return false;
  render();
  return true;
}
document.addEventListener('keydown', ev => {
  const k = ev.key;
  if (['Control', 'Shift', 'Alt', 'Meta'].includes(k)) return;
  if (est.gravando) { ev.preventDefault(); return gravarTecla(ev); }
  if (nomeTecla(ev) === est.prefixo) { ev.preventDefault(); est.armado = !est.armado; return render(); }
  if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
  if (est.armado) { ev.preventDefault(); est.armado = false; return k === 'Escape' ? render() : comPrefixo(k.toLowerCase()); }
  if (est.ajuda) { if (k === 'Escape') { est.ajuda = false; render(); } return; }
  if (est.buscando && !est.confirma) { if (digitarBusca(k)) ev.preventDefault(); return; }
  /* on a session screen every other key belongs to the CLI */
  if (est.tela === 'sessao' && !est.confirma) return;
  if (k === 'ArrowDown' || k === 'ArrowUp') { ev.preventDefault(); return mover(k === 'ArrowDown' ? 1 : -1); }
  if (k === 'ArrowLeft' || k === 'ArrowRight') {
    const d = k === 'ArrowRight' ? 1 : -1;
    if (est.confirma) return mover(d);
    if (est.tela === 'nova') return trocarValor(d);
    return;
  }
  if (k === 'Escape') { if (est.confirma) { est.confirma = null; return render(); } return ir('geral'); }
  if (k === '/' && est.tela === 'historico') { ev.preventDefault(); est.buscando = true; return render(); }
  if (k !== 'Enter') return;
  ev.preventDefault();
  if (est.confirma) return est.acoes[est.foco]();
  if (est.tela === 'config') {
    if (est.cfg > ATALHOS.length) { est.aviso = ['sistema', 'som', 'nada'][est.cfg - ATALHOS.length - 1]; return render(); }
    est.gravando = true; return render();
  }
  if (est.tela === 'nova') return criar();
  if (est.tela === 'resgatar') return retomar();
  if (est.tela === 'edicao' || est.tela === 'comando') return abrirSessao(est.sel);
  if (est.tela === 'geral' && visiveis().length) return atual().ap ? verAprovacao(atual()) : abrirSessao(est.sel);
});
addEventListener('resize', render);
addEventListener('hashchange', abrirEndereco);
if (!parado) setInterval(() => { est.tick++; if (!calmo.matches) render(); }, 1500);
abrirEndereco();
