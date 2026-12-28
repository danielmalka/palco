/* Right side: one function per screen. */
function abas(x, w) {
  let cx = x + 1;
  const n = visiveis().filter(s => s.estado === 'precisa').length;
  const itens = [['geral', 'Geral' + (n ? ` !${n}` : '')], ['sessao', 'Sessão'], ['resgatar', est.estreita ? 'Fundo' : 'Segundo plano'], ['historico', 'Histórico'], ['config', est.estreita ? 'Config' : 'Configurações']];
  for (const [t, r] of itens) {
    const ativa = est.tela === t || (t === 'geral' && (est.tela === 'edicao' || est.tela === 'comando'));
    cx = G.botao(cx, 0, r, ativa ? 'b-azul f-inv' : 'b-sel', () => ir(t)) - 1;
  }
  G.txt(x, 1, '─'.repeat(w), 'f-dim');
}
function vazio(x, w) {
  const cx = x + Math.floor(w / 2) - 26;
  G.caixa(cx, 10, 52, 11, 'f-dim', 'nenhuma sessão');
  G.txt(cx + 4, 13, 'Nada aberto por aqui ainda.');
  G.txt(cx + 4, 15, `${atalho('nova')}  abre uma sessão nova`, 'f-dim');
  G.txt(cx + 4, 16, `${atalho('resgatar')}  retoma uma das ${FUNDO.length} em 2º plano`, 'f-dim');
  G.botao(cx + 4, 18, 'Nova sessão', 'b-azul f-inv', () => ir('nova'));
  G.botao(cx + 22, 18, 'Resgatar', 'b-sel', () => ir('resgatar'));
}
function geral(x, w) {
  const precisa = visiveis().filter(s => s.ap);
  let y = 3;
  G.txt(x + 1, y++, `PRECISA DE VOCÊ (${precisa.length})`, 'neg f-amarelo');
  if (!precisa.length) G.txt(x + 2, y++, '✓ nada esperando', 'f-verde');
  for (const s of precisa) {
    G.fundo(x + 1, y, w - 2, 1, 'b-alerta');
    G.txt(x + 2, y, '!', 'neg f-amarelo pisca');
    G.txt(x + 4, y, PROV[s.prov].s, PROV[s.prov].c);
    G.txt(x + 6, y, `${s.projeto} · ${{ edicao: 'quer editar 2 arquivos', comando: 'quer rodar um comando', perigoso: '▲ quer rodar um comando perigoso' }[s.ap]}`, 'neg', w - 16);
    G.txt(x + w - 9, y, 'ver ▶', 'neg f-azul');
    G.alvo(x + 1, y, w - 2, 1, () => verAprovacao(s));
    y++;
  }
  y++;
  G.txt(x + 1, y++, 'SESSÕES', 'neg');
  const meio = Math.floor(w / 2);
  for (const s of visiveis()) {
    if (y + 4 > G.rows - 9) { G.txt(x + 2, y++, `▼ mais ${visiveis().length - visiveis().indexOf(s)} sessões`, 'f-dim'); break; }
    const e = ESTADO[s.estado];
    G.txt(x + 1, y, PROV[s.prov].s, PROV[s.prov].c + ' neg');
    const fx = G.txt(x + 3, y, s.projeto, 'neg');
    G.txt(fx + 2, y, frase(s), 'f-dim', x + w - fx - 34);
    G.txt(x + w - 31, y, simbolo(s) + ' ' + e.t.toLowerCase(), e.c, 20);
    G.txt(x + w - 8, y, s.tempo, 'f-dim');
    G.alvo(x + 1, y, w - 2, 3, () => abrirSessao(s.id));
    for (let i = 0; i < 2; i++) {
      const f = i === 0 && s.feito.length > 2 ? `(+${s.feito.length - 1} antes) ${s.feito.at(-1)}` : s.feito[i];
      if (f) G.txt(x + 3, y + 1 + i, '✓ ' + f, 'f-verde', meio - 4);
      if (s.falta[i]) G.txt(x + meio, y + 1 + i, '○ ' + s.falta[i], '', w - meio - 1);
    }
    y += 3 + (s.feito[1] && s.feito.length <= 2 || s.falta[1] ? 1 : 0);
  }
  y = G.rows - 8;
  G.txt(x + 1, y++, 'ATIVIDADE RECENTE', 'neg');
  if (!visiveis().length) return;
  for (const [h, id, t] of ATIVIDADE) {
    const s = SESSOES.find(q => q.id === id);
    if (!s || y >= G.rows - 1) continue;
    G.txt(x + 2, y, h, 'f-dim'); G.txt(x + 9, y, PROV[s.prov].s, PROV[s.prov].c);
    G.txt(x + 11, y++, `${s.projeto}: ${t}`, '', w - 12);
  }
}
function linhasCli(s) {
  if (s.prov === 'claude') return [
    ['╭─ Claude Code ──────────────────────────╮', 'f-laranja'], ['│ ' + (s.modelo + '  ~/codigo/' + s.projeto).padEnd(38) + ' │', 'f-laranja'], ['╰────────────────────────────────────────╯', 'f-laranja'], [''],
    ['> ' + frase(s), 'neg'], [''], ['● Vou seguir o padrão das rotas que já existem.'], [''],
    ['● Read(src/servidor.ts)', 'f-verde'], ['  └  42 linhas', 'f-dim'], [s.ap === 'perigoso' ? '● Bash(rm -rf ./build && git push --force origin main)' : '● Update(src/servidor.ts)', 'f-verde'], ['  └  aguardando permissão', 'f-dim'], [''],
    ...(s.ap === 'perigoso' ? [['╭────────────────────────────────────────────────╮', 'f-azul'], ['│ Rodar este comando?                            │'], ['│ ❯ 1. Sim                                       │', 'f-azul'], ['│   2. Não, dizer o que fazer diferente          │'], ['╰────────────────────────────────────────────────╯', 'f-azul']]
      : s.ap ? [['╭────────────────────────────────────────────────╮', 'f-azul'], ['│ Editar src/servidor.ts?                        │'], ['│ ❯ 1. Sim                                       │', 'f-azul'], ['│   2. Sim, e não perguntar mais nesta sessão    │'], ['│   3. Não, dizer o que fazer diferente          │'], ['╰────────────────────────────────────────────────╯', 'f-azul']]
      : [['✻ Pensando… (18s · esc para interromper)', 'f-laranja'], [''], ['> ▏', 'f-dim']])];
  if (s.prov === 'codex') return [
    ['>_ OpenAI Codex', 'neg'], [`   modelo: ${s.modelo}   pasta: ~/codigo/${s.projeto}`, 'f-dim'], [''], ['› o frete sai errado para alguns CEPs, investigue', 'b-cod'], [''],
    ['• Plano atualizado', 'neg'], ['  ✔ escrever teste que reproduz', 'f-verde'], ['  ✔ corrigir a faixa de CEP', 'f-verde'], ['  □ rodar a suíte', ''], ['  □ atualizar o changelog', ''], [''],
    ['• Editado internal/frete/faixa.go (+6 -2)', 'f-ciano'], [''], ['  Posso rodar este comando?', 'neg'], [''], ['  $ go test ./internal/frete/... -run TestFaixaRemota -count=1', 'b-cod'], [''],
    ['› 1. Sim (y)', 'f-ciano'], ['  2. Não, explicar o que fazer (esc)']];
  if (s.prov === 'opencode') return [['▣ OpenCode · ' + s.modelo, 'f-roxo'], [''], ['┃ converta as imagens da galeria para webp', 'b-cod'], [''], ['✓ 212 imagens convertidas'], ['✓ links atualizados em 14 páginas'], [''], ['> ▏', 'f-dim']];
  return [['$ make servidor', ''], ['escutando em :8080…', 'f-dim'], ['erro: listen tcp :8080: address already in use', 'f-vermelho'], ['make: *** [servidor] Error 1', 'f-vermelho'], ['$ ▏']];
}
function sessao(x, w) {
  const s = atual(), p = PROV[s.prov], e = ESTADO[s.estado];
  let cx = G.txt(x + 1, 2, p.s + ' ', p.c + ' neg');
  cx = G.txt(cx, 2, s.modelo, 'neg') + 2;
  cx = G.txt(cx, 2, s.projeto, 'f-ciano') + 2;
  cx = G.txt(cx, 2, simbolo(s) + ' ' + e.t.toLowerCase(), e.c) + 2;
  if (s.ctx != null && cx + 16 < x + w) G.txt(cx, 2, `ctx ${G.barra(s.ctx, 8)} ${s.ctx}%`, 'f-dim');
  G.txt(x, 3, '─'.repeat(w), 'f-dim');
  linhasCli(s).forEach(([t, c], i) => G.txt(x + 1, 4 + i, t, c || '', w - 2));
  if (s.ap) {
    G.fundo(x, G.rows - 2, w, 1, 'b-alerta');
    G.txt(x + 1, G.rows - 2, '! esperando você', 'neg f-amarelo');
    G.botao(x + 20, G.rows - 2, 'Ver o que será aprovado', 'b-sel', () => verAprovacao(s));
  }
}
function cabecalhoAprovacao(x, w, s, oque) {
  G.txt(x + 1, 2, PROV[s.prov].s, PROV[s.prov].c + ' neg');
  G.txt(x + 3, 2, `${s.projeto} · ${s.modelo} ${oque}`, 'neg', w - 4);
}
function rodapeAprovacao(x, w, s) {
  G.botao(x + 1, G.rows - 2, 'Enter  ir para a sessão ▶', 'b-azul f-inv', () => abrirSessao(s.id));
  G.botao(x + 31, G.rows - 2, 'Esc  voltar', 'b-sel', () => ir('geral'));
  if (w > 75) G.txt(x + 48, G.rows - 2, 'aprova-se na sessão', 'f-dim', w - 49);
}
function edicao(x, w) {
  const s = SESSOES.find(q => q.ap === 'edicao');
  if (!s || est.vazio) return vazio(x, w);
  cabecalhoAprovacao(x, w, s, 'quer editar arquivos');
  G.caixa(x + 1, 4, w - 2, 5, 'f-dim', 'O que vai ser feito');
  G.quebra('Limita cada cliente a 60 chamadas por minuto nas rotas /v1, deixa de gravar o corpo das requisições no registro e cria um teste para o limite.', w - 6)
    .slice(0, 3).forEach((l, i) => G.txt(x + 3, 5 + i, l));
  let y = 10;
  DIFF.forEach((f, i) => {
    if (y > G.rows - 4) return;
    const aberto = i === est.fsel;
    G.fundo(x + 1, y, w - 2, 1, 'b-sel');
    let cx = G.txt(x + 2, y, (aberto ? '▾ ' : '▸ ') + f.arq, 'neg') + 2;
    cx = G.txt(cx, y, '+' + f.mais, 'neg f-verde') + 1;
    G.txt(cx, y, '-' + f.menos, 'neg f-vermelho');
    G.alvo(x + 1, y, w - 2, 1, () => { est.fsel = i; render(); });
    y++;
    if (aberto) for (const [n, sinal, t] of f.linhas) {
      if (y > G.rows - 4) break;
      const bg = sinal === '+' ? 'b-add' : sinal === '-' ? 'b-del' : '';
      G.fundo(x + 1, y, w - 2, 1, bg);
      G.txt(x + 2, y, String(n).padStart(3), 'f-dim');
      G.txt(x + 6, y, sinal, sinal === '+' ? 'neg f-verde' : 'neg f-vermelho');
      G.txt(x + 8, y, t, '', w - 10);
      y++;
    }
    y++;
  });
  rodapeAprovacao(x, w, s);
}
function comando(x, w) {
  const s = SESSOES.find(q => q.ap === (est.cmd === 'comum' ? 'comando' : 'perigoso'));
  if (!s || est.vazio) return vazio(x, w);
  const c = COMANDOS[est.cmd], ruim = est.cmd === 'perigoso';
  cabecalhoAprovacao(x, w, s, 'quer rodar um comando');
  G.caixa(x + 1, 4, w - 2, 4, ruim ? 'f-vermelho' : 'f-dim', 'O que vai ser feito');
  G.quebra(c.resumo, w - 6).slice(0, 2).forEach((l, i) => G.txt(x + 3, 5 + i, l, ruim ? 'neg' : ''));
  if (ruim) { G.fundo(x + 1, 9, w - 2, 1, 'b-vermelho'); G.txt(x + 3, 9, '▲ PERIGO: apaga arquivos e reescreve o histórico do ramo principal', 'neg f-inv', w - 6); }
  /* lay the parts out, wrapping whole parts */
  const linhas = [[]]; let larg = 0;
  c.partes.forEach((p, i) => {
    const t = p[0].length + 4;
    if (larg + t > w - 8 && larg) { linhas.push([]); larg = 0; }
    linhas.at(-1).push([p, i]); larg += t + 1;
  });
  const alt = linhas.length * 3 + 2;
  G.fundo(x + 1, 10, w - 2, alt, ruim ? 'b-perigo' : 'b-cod');
  G.caixa(x + 1, 10, w - 2, alt, ruim ? 'f-vermelho neg' : 'f-azul', 'comando');
  linhas.forEach((l, j) => {
    let px = x + 4; const y = 12 + j * 3;
    for (const [p, i] of l) {
      G.txt(px, y, p[0], p[1] + ' neg' + (p[4] ? ' sub' : ''));
      G.txt(px, y + 1, '╰' + (i + 1), p[1]);
      px += Math.max(p[0].length, 2) + 4;
    }
  });
  let y = 11 + alt;
  c.partes.forEach((p, i) => {
    if (y > G.rows - 4) return;
    G.txt(x + 2, y, String(i + 1), p[1] + ' neg');
    G.txt(x + 4, y, p[2], p[1] + (p[4] ? ' neg' : ''));
    G.txt(x + 14, y, p[0], p[1] + ' neg', 22);
    G.txt(x + 37, y++, p[3], '', w - 38);
  });
  rodapeAprovacao(x, w, s);
}
function resgatar(x, w) {
  G.txt(x + 1, 2, `RODANDO EM SEGUNDO PLANO (${FUNDO.length})`, 'neg');
  G.txt(x + 1, 3, 'Continuam vivas sem aba. Após reiniciar, ficam aqui para você retomar.', 'f-dim', w - 2);
  if (!FUNDO.length) return G.txt(x + 2, 5, '✓ nenhuma', 'f-verde');
  est.fsel = Math.min(est.fsel, FUNDO.length - 1);
  FUNDO.forEach((s, i) => {
    const y = 5 + i * 3, e = ESTADO[s.estado];
    G.fundo(x + 1, y, w - 2, 2, i === est.fsel ? 'b-sel' : '');
    G.txt(x + 2, y, i === est.fsel ? '❯' : ' ', 'neg f-azul');
    G.txt(x + 4, y, PROV[s.prov].s, PROV[s.prov].c + ' neg');
    G.txt(x + 6, y, `${s.projeto} · ${s.modelo}`, 'neg', w - 40);
    G.txt(x + w - 30, y, e.s + ' ' + e.t.toLowerCase(), e.c);
    G.txt(x + w - 9, y, s.ha, 'f-dim');
    G.txt(x + 6, y + 1, '"' + s.frase + '"', 'f-dim', w - 8);
    G.alvo(x + 1, y, w - 2, 2, () => { est.fsel = i; render(); });
  });
  const s = FUNDO[est.fsel], y = 6 + FUNDO.length * 3;
  G.caixa(x + 1, y, w - 2, 7, 'f-dim', 'prévia: ' + s.projeto);
  s.previa.forEach((l, i) => G.txt(x + 3, y + 2 + i, l, '', w - 6));
  const cx = G.botao(x + 1, y + 8, 'Enter  retomar', 'b-azul f-inv', () => retomar());
  G.botao(cx, y + 8, 'Encerrar', 'b-sel f-vermelho', () => { est.confirma = { s, acao: 'encerrar' }; render(); });
}
function retomar() {
  if (!FUNDO.length) return;
  const [s] = FUNDO.splice(est.fsel, 1);
  const id = Math.max(0, ...SESSOES.map(q => q.id)) + 1;
  SESSOES.push({ ...s, id, frases: [s.frase], feito: [], falta: [], ap: null });
  est.vazio = false; est.fsel = 0;
  abrirSessao(id);
}
function historico(x, w) {
  G.txt(x + 1, 2, 'Buscar:', 'neg');
  G.fundo(x + 9, 2, w - 11, 1, 'b-sel');
  if (est.buscando) G.txt(x + 10, 2, est.busca + '▏', '', w - 13);
  else G.txt(x + 10, 2, est.busca || 'aperte / ou clique aqui para buscar', est.busca ? '' : 'f-dim', w - 13);
  G.alvo(x + 1, 2, w - 2, 1, () => { est.buscando = true; render(); });
  let y = 4, achou = 0;
  const q = est.busca.toLowerCase();
  for (const [dia, itens] of HISTORICO) {
    const f = itens.filter(i => `${PROV[i[1]].nome} ${i[2]} ${i[3]}`.toLowerCase().includes(q));
    if (!f.length) continue;
    G.txt(x + 1, y++, dia.toUpperCase(), 'neg f-ciano');
    for (const [h, p, proj, t, r] of f) {
      G.txt(x + 2, y, h, 'f-dim'); G.txt(x + 9, y, PROV[p].s, PROV[p].c);
      G.txt(x + 11, y, proj, 'neg'); G.txt(x + 25, y, t, '', w - 39);
      G.txt(x + w - 11, y++, r === '✓' ? '✓ feito' : '✗ falhou', r === '✓' ? 'f-verde' : 'f-vermelho');
      achou++;
    }
    y++;
  }
  if (!achou) G.txt(x + 2, 4, 'Nada encontrado para essa busca.', 'f-dim');
  G.txt(x + 1, G.rows - 2, 'Guardado em ~/.palco: só título, datas e resultado.', 'f-dim', w - 2);
}
function nova(x, w) {
  const n = est.nova;
  G.txt(x + 1, 2, 'NOVA SESSÃO', 'neg');
  const grupo = (y, titulo, itens, marcado, escolher) => {
    G.txt(x + 1, y++, titulo, 'neg f-ciano');
    itens.forEach((t, i) => {
      const on = i === marcado;
      G.fundo(x + 2, y, 46, 1, on ? 'b-sel' : '');
      if (on && titulo === ['CLI', 'Pasta', 'Modelo'][est.campo]) G.txt(x + 1, y, '❯', 'neg f-azul');
      G.txt(x + 3, y, (on ? '(•) ' : '( ) ') + t, on ? 'neg' : '', 44);
      G.alvo(x + 2, y, 46, 1, () => { escolher(i); render(); });
      y++;
    });
    return y + 1;
  };
  const clis = Object.keys(PROV);
  let y = grupo(4, 'CLI', clis.map(k => PROV[k].s + ' ' + PROV[k].nome), clis.indexOf(n.cli), i => { n.cli = clis[i]; n.modelo = 0; });
  y = grupo(y, 'Pasta', PASTAS, n.pasta, i => { n.pasta = i; });
  y = grupo(y, 'Modelo', MODELOS[n.cli], n.modelo, i => { n.modelo = i; });
  const cx = G.botao(x + 1, Math.min(y, G.rows - 2), 'Enter  abrir', 'b-azul f-inv', criar);
  G.botao(cx, Math.min(y, G.rows - 2), 'Esc  cancelar', 'b-sel', () => ir('geral'));
}
function criar() {
  const n = est.nova, id = Math.max(0, ...SESSOES.map(q => q.id)) + 1;
  SESSOES.unshift({ id, prov: n.cli, modelo: MODELOS[n.cli][n.modelo], projeto: PASTAS[n.pasta].split('/').pop(), estado: 'ocioso', tempo: 'agora',
    ctx: n.cli === 'claude' || n.cli === 'codex' ? 0 : null, usado: '0k', total: n.cli === 'codex' ? '258k' : '200k', frases: ['sessão nova, sem assunto ainda'], feito: [], falta: [] });
  est.vazio = false;
  abrirSessao(id);
}
function confirmacao() {
  const { s, acao } = est.confirma, w = 58, x = Math.floor((G.cols - w) / 2), y = 12;
  G.alvos = [];
  G.fundo(x, y, w, 9, 'b-sel');
  G.caixa(x, y, w, 9, 'f-amarelo neg', acao === 'fechar' ? 'Fechar sessão?' : 'Encerrar sessão?');
  G.txt(x + 3, y + 2, `${PROV[s.prov].s} ${s.projeto} ainda está ${s.estado === 'precisa' ? 'esperando você' : s.estado}.`, 'neg', w - 6);
  G.txt(x + 3, y + 3, acao === 'fechar' ? 'Você pode tirar da tela sem parar o trabalho.' : 'A CLI será parada. O trabalho em curso se perde.', '', w - 6);
  let cx = x + 3;
  est.acoes = [];
  const opcao = (rotulo, cls, fn) => { cx = G.botao(cx, y + 6, rotulo, est.acoes.push(fn) - 1 === est.foco ? 'b-azul f-inv' : cls, fn); };
  const lista = acao === 'fechar' ? SESSOES : FUNDO;
  if (acao === 'fechar') opcao('Deixar em 2º plano', 'b-lado', () => {
    FUNDO.unshift({ ...s, ha: 'agora', frase: frase(s), previa: ['(continua rodando)'] }); remover(SESSOES, s);
  });
  opcao('Encerrar', 'b-lado f-vermelho', () => remover(lista, s));
  opcao('Cancelar', 'b-lado', () => { est.confirma = null; render(); });
}
