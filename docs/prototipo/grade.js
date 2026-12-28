/* Cell grid: everything on screen is one character per cell, so the mock cannot promise more than a terminal can do. */
const G = {
  cols: 122, rows: 40, cel: [], alvos: [],
  novo(cols, rows) {
    this.cols = cols; this.rows = rows; this.alvos = [];
    this.cel = Array.from({ length: rows }, () => Array.from({ length: cols }, () => [' ', '']));
  },
  txt(x, y, s, cls = '', max = 1e9) {
    let a = Array.from(String(s));
    const lim = Math.min(max, this.cols - x);
    if (a.length > lim) a = a.slice(0, Math.max(0, lim - 1)).concat('…');
    if (y >= 0 && y < this.rows) a.forEach((ch, i) => {
      const c = this.cel[y][x + i];
      const fundo = /\bb-/.test(cls) ? '' : (c[1].match(/\bb-\S+/) || [''])[0];
      this.cel[y][x + i] = [ch, (cls + ' ' + fundo).trim()];
    });
    return x + a.length;
  },
  fundo(x, y, w, h, cls) {
    for (let j = y; j < y + h && j < this.rows; j++)
      for (let i = x; i < x + w && i < this.cols; i++) this.cel[j][i] = [' ', cls];
  },
  caixa(x, y, w, h, cls = 'f-dim', titulo = '') {
    this.txt(x, y, '╭' + '─'.repeat(w - 2) + '╮', cls);
    for (let j = 1; j < h - 1; j++) { this.txt(x, y + j, '│', cls); this.txt(x + w - 1, y + j, '│', cls); }
    this.txt(x, y + h - 1, '╰' + '─'.repeat(w - 2) + '╯', cls);
    if (titulo) this.txt(x + 2, y, ' ' + titulo + ' ', cls + ' neg', w - 4);
  },
  alvo(x, y, w, h, fn) { this.alvos.push({ x, y, w, h, fn }); },
  botao(x, y, rotulo, cls, fn) {
    const fim = this.txt(x, y, ' ' + rotulo + ' ', cls + ' neg');
    this.alvo(x, y, fim - x, 1, fn);
    return fim + 2;
  },
  barra(pct, n) {
    const cheio = Math.max(pct > 0 ? 1 : 0, Math.round(pct / 100 * n));
    return '█'.repeat(cheio) + '░'.repeat(n - cheio);
  },
  quebra(s, w) {
    const out = [''];
    for (const p of s.split(' ')) {
      const l = out[out.length - 1];
      if (l && (l + ' ' + p).length > w) out.push(p); else out[out.length - 1] = l ? l + ' ' + p : p;
    }
    return out;
  },
  desenha(el) {
    const esc = c => c === '&' ? '&amp;' : c === '<' ? '&lt;' : c;
    el.innerHTML = this.cel.map(linha => {
      let h = '', i = 0;
      while (i < linha.length) {
        const cls = linha[i][1];
        let s = '', n = 0;
        // ASCII runs share a span; any other glyph gets its own one-cell span so font fallback cannot shift columns.
        while (i < linha.length && linha[i][1] === cls && linha[i][0].charCodeAt(0) < 127) { s += esc(linha[i][0]); i++; n++; }
        if (!n) { s = linha[i][0]; i++; n = 1; }
        h += `<span class="${cls}" style="width:${n}ch">${s}</span>`;
      }
      return '<div>' + h + '</div>';
    }).join('');
  },
  achar(el, ev) {
    const r = el.getBoundingClientRect();
    const x = Math.floor((ev.clientX - r.left) / (r.width / this.cols));
    const y = Math.floor((ev.clientY - r.top) / (r.height / this.rows));
    for (let i = this.alvos.length - 1; i >= 0; i--) {
      const a = this.alvos[i];
      if (x >= a.x && x < a.x + a.w && y >= a.y && y < a.y + a.h) return a;
    }
  },
};
