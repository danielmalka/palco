/* Sidebar: card B (approved) and the narrow icon rail. */
const ordem = () => visiveis();
function linhasFrase(t, w) {
  const l = G.quebra(t, w);
  return l.length > 2 ? [l[0], l.slice(1).join(' ')] : l;
}
/* Height comes from the longest phrase, so the list does not jump when the phrase changes. */
const altB = (s, w) => 5 + Math.max(...s.frases.map(f => linhasFrase(f, w - 4).length));
function ladoEstreito(s, y, w) {
  const e = ESTADO[s.estado], alerta = s.estado === 'precisa';
  G.fundo(0, y, w, 2, s.id === est.sel ? 'b-sel' : alerta ? 'b-alerta' : 'b-lado');
  G.txt(1, y, PROV[s.prov].s, PROV[s.prov].c + ' neg');
  G.txt(3, y, simbolo(s), e.c + ' neg' + (alerta ? ' pisca' : ''));
  G.txt(1, y + 1, s.ctx == null ? '--' : s.ctx + '%', 'f-dim');
  G.alvo(0, y, w, 2, () => abrirSessao(s.id));
}
function card(s, y, w) {
  const e = ESTADO[s.estado], p = PROV[s.prov], sel = s.id === est.sel, alerta = s.estado === 'precisa';
  const bg = sel ? 'b-sel' : alerta ? 'b-alerta' : 'b-lado';
  const h = altB(s, w);
  const x = 2, fim = w - 2;
  G.fundo(1, y, w - 2, h, bg);
  G.caixa(1, y, w - 2, h, alerta ? 'f-amarelo neg' : sel ? 'f-azul' : 'f-dim');
  G.txt(3, y, ' ' + s.projeto + ' ', 'f-dim', w - 6);
  const l = y + 1;
  G.txt(x, l, p.s, p.c + ' neg');
  G.txt(x + 2, l, s.modelo, 'neg', 24);
  G.txt(fim - 1, l, '×', 'f-dim');
  G.alvo(1, y, w - 2, h, () => abrirSessao(s.id));
  linhasFrase(frase(s), w - 4).forEach((t, i) => G.txt(x, y + 2 + i, t, '', w - 4));
  const c = y + h - 3;
  if (s.ctx == null) G.txt(x, c, 'contexto: sem dado', 'f-dim');
  else {
    G.txt(x, c, 'ctx ' + G.barra(s.ctx, 8), s.ctx >= 70 ? 'f-amarelo' : 'f-verde');
    G.txt(x + 13, c, `${s.ctx}% ${s.usado}/${s.total}`, 'f-dim', fim - x - 13);
  }
  G.txt(x, c + 1, simbolo(s) + ' ' + e.t, e.c + ' neg' + (alerta ? ' pisca' : ''));
  if (s.tarefas) G.txt(fim - 4, c + 1, `${s.feitas}/${s.tarefas}`, 'f-dim');
  G.alvo(fim - 2, l, 3, 1, () => fechar(s));
}
function rolar(d) { est.rol += d; render(); }
function lado(w) {
  G.fundo(0, 0, w, G.rows, 'b-lado');
  G.txt(est.estreita ? 0 : 1, 0, 'Palco', 'neg f-azul');
  const lista = ordem();
  const topo = 2, base = G.rows - (est.estreita ? 4 : 5);
  const alt = s => est.estreita ? 3 : altB(s, w);
  /* how many cards fit starting at ini */
  const cabem = ini => {
    let y = topo, i = ini;
    while (i < lista.length && y + alt(lista[i]) <= base) y += alt(lista[i++]);
    return i - ini;
  };
  let ultimo = 0;
  while (ultimo + cabem(ultimo) < lista.length) ultimo++;
  let ini = Math.max(0, Math.min(est.rol, ultimo));
  /* bring the selection into view only when it changes, so the wheel can roam freely */
  const marca = [est.sel, est.estreita, G.rows].join();
  if (est.visto !== marca) {
    const i = lista.findIndex(s => s.id === est.sel);
    if (i >= 0) { ini = Math.min(ini, i); while (i >= ini + cabem(ini)) ini++; }
    est.visto = marca;
  }
  est.rol = ini;
  const n = cabem(ini);
  let y = topo;
  for (let i = ini; i < ini + n; i++) {
    const s = lista[i];
    (est.estreita ? ladoEstreito : card)(s, y, w);
    y += alt(s);
  }
  const aviso = (ly, t, d) => { G.txt(est.estreita ? 0 : 2, ly, t, 'neg f-amarelo'); G.alvo(0, ly, w, 1, () => rolar(d)); G.alvos.at(-1).rola = true; };
  if (ini) aviso(1, est.estreita ? `↑ ${ini}` : `↑ mais ${ini} acima`, -1);
  const resto = lista.length - ini - n;
  if (resto) aviso(base, est.estreita ? `↓ ${resto}` : `↓ mais ${resto} abaixo`, 1);
  if (est.estreita) return G.botao(1, G.rows - 3, '+', 'b-sel', () => ir('nova'));
  G.botao(1, G.rows - 3, '+ Nova sessão', 'b-sel', () => ir('nova'));
  G.botao(1, G.rows - 2, `⇡ Segundo plano (${FUNDO.length})`, 'b-sel', () => ir('resgatar'));
}
