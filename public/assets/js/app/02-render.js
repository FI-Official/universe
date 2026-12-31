// ---------- Markdown aman ----------
marked.setOptions({ gfm: true, breaks: true });
const OK_TAGS = new Set('P BR STRONG EM B I U S DEL CODE PRE UL OL LI BLOCKQUOTE H1 H2 H3 H4 H5 H6 HR TABLE THEAD TBODY TR TH TD A IMG INPUT SPAN DIV SUP SUB KBD MARK DETAILS SUMMARY'.split(' '));
const DROP = new Set(['SCRIPT', 'STYLE', 'IFRAME', 'OBJECT', 'EMBED', 'TEMPLATE', 'NOSCRIPT', 'LINK', 'META', 'TITLE', 'SVG', 'MATH', 'FORM', 'TEXTAREA', 'SELECT', 'BUTTON']);
const OK_ATTR = { A: ['href', 'title'], IMG: ['src', 'alt', 'title'], TH: ['align'], TD: ['align'], OL: ['start'], INPUT: ['type', 'checked', 'disabled'], CODE: ['class'], DETAILS: ['open'] };
// Output AI tidak dipercaya: hanya tag/atribut allowlist yang lolos, URL hanya http(s)/mailto, gambar jarak jauh jadi tautan.
function clean(node) {
  for (const c of [...node.childNodes]) {
    if (c.nodeType === 3) continue;
    if (c.nodeType !== 1 || DROP.has(c.tagName)) { c.remove(); continue; }
    clean(c);
    if (!OK_TAGS.has(c.tagName)) { c.replaceWith(...c.childNodes); continue; }
    for (const a of [...c.attributes]) if (!(OK_ATTR[c.tagName] || []).includes(a.name)) c.removeAttribute(a.name);
    if (c.tagName === 'CODE' && !/^language-[\w+#.-]+$/.test(c.className)) c.removeAttribute('class');
    if (c.tagName === 'INPUT' && c.getAttribute('type') !== 'checkbox') c.remove();
    else if (c.tagName === 'A') {
      if (/^(https?:|mailto:|#)/i.test(c.getAttribute('href') || '')) { c.target = '_blank'; c.rel = 'noopener noreferrer'; } else c.removeAttribute('href');
    } else if (c.tagName === 'IMG') {
      const s = c.getAttribute('src') || '';
      if (/^https?:/i.test(s)) c.replaceWith(h('a', { href: s, target: '_blank', rel: 'noopener noreferrer' }, c.alt || s)); // cegah kebocoran data lewat URL gambar
      else if (!/^data:image\/(png|jpe?g|gif|webp);base64,/i.test(s)) c.remove();
    }
  }
}
const KW = 'and|as|async|await|break|case|catch|class|const|continue|def|default|del|do|elif|else|elseif|enum|except|export|extends|false|finally|fn|func|fun|for|foreach|from|function|global|if|impl|implements|import|in|interface|is|lambda|let|match|mut|namespace|new|nil|none|nonlocal|not|null|of|or|override|package|pass|private|protected|public|pub|raise|readonly|return|self|static|struct|super|switch|this|throw|trait|true|try|type|typeof|undefined|use|using|val|var|void|while|with|yield|None|True|False';
const R_STR = /"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`/.source;
const COMM = { hash: /#[^\n]*/.source, sql: /--[^\n]*/.source, c: /\/\/[^\n]*|\/\*[\s\S]*?\*\//.source };
const esc = (s) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const W = (x) => `\\b(?:${x})\\b`;
const PRIM = 'int|float|double|char|bool|boolean|string|str|long|short|byte|number|any|object|dict|list|set|tuple|usize|isize|u8|u16|u32|u64|i8|i16|i32|i64|f32|f64';
const BUILTIN = 'print|println|printf|len|range|console|log|require|document|window|Math|JSON|input|open|map|filter|sum|min|max|abs|sorted|enumerate|zip|isinstance|echo|fmt|System|os|sys|json|re|time';
const NUM = /0[xX][\da-fA-F]+|\b\d[\d_]*\.?\d*(?:[eE][+-]?\d+)?\b/.source;
const SQLKW = 'select|from|where|insert|into|values|update|set|delete|create|table|alter|drop|join|left|right|inner|outer|on|group|by|order|having|limit|offset|as|and|or|not|null|in|like|distinct|primary|key|foreign|references|default|unique|index|count|sum|avg|min|max|case|when|then|else|end|union|exists|between|is|asc|desc';
const ALIAS_L = { py: 'python', js: 'javascript', jsx: 'javascript', mjs: 'javascript', node: 'javascript', ts: 'typescript', tsx: 'typescript', sh: 'bash', shell: 'bash', zsh: 'bash', htm: 'html', xml: 'html', svg: 'html', xhtml: 'html', scss: 'css', less: 'css', jsonc: 'json', mysql: 'sql', postgres: 'sql', postgresql: 'sql', sqlite: 'sql', yml: 'yaml', 'c++': 'cpp', cs: 'csharp', 'c#': 'csharp', rs: 'rust', rb: 'ruby', kt: 'kotlin', kts: 'kotlin', golang: 'go', md: 'markdown', vue: 'html', svelte: 'html', cjs: 'javascript', mts: 'typescript', cts: 'typescript', cc: 'cpp', cxx: 'cpp', hpp: 'cpp', h: 'c', mk: 'make', env: 'bash', pyw: 'python', htaccess: 'conf' };
// Warna titik bahasa di kepala blok kode.
const LANG_COLOR = { python: '#ffd43b', javascript: '#f7df1e', typescript: '#4aa3ff', html: '#ff7043', css: '#42a5f5', json: '#cfd8dc', bash: '#69f0ae', sql: '#ffb74d', java: '#ef5350', c: '#64b5f6', cpp: '#64b5f6', csharp: '#ab87ff', go: '#26d0e0', rust: '#ff8a50', php: '#9fa8da', ruby: '#ff5252', kotlin: '#b388ff', swift: '#ff8a65', yaml: '#e6e6e6', lua: '#5c9dff' };
const langOf = (l) => { l = (l || '').toLowerCase(); return ALIAS_L[l] || l; };
// Aturan per bahasa: [pola tanpa grup penangkap, kelas warna]. Yang paling atas menang.
function rulesFor(l) {
  const num = [NUM, 'n'], str = [R_STR, 's'], fn = [/\b[A-Za-z_]\w*(?=\s*\()/.source, 'f'];
  if (l === 'html') return [[/<!--[\s\S]*?-->/.source, 'c'], [/<\/?[A-Za-z][\w:-]*|\/?>/.source, 't'], [/(?<==)(?:"[^"\n]*"|'[^'\n]*')/.source, 's'], [/[\w:@.-]+(?==)/.source, 'a'], [/&#?\w+;/.source, 'n']];
  if (l === 'css') return [[/\/\*[\s\S]*?\*\//.source, 'c'], str, [/@[\w-]+/.source, 'k'], [/#[\da-fA-F]{3,8}\b|-?\d*\.?\d+(?:%|[a-z]{1,4}\b)?/.source, 'n'], [/[.#][A-Za-z_][\w-]*/.source, 'y'], [/[\w-]+(?=\s*:)/.source, 'a'], fn];
  if (l === 'json') return [[/"(?:\\.|[^"\\\n])*"(?=\s*:)/.source, 'a'], str, num, [W('true|false|null'), 'k']];
  if (l === 'bash') return [[COMM.hash, 'c'], str, [/\$\{?\w+\}?/.source, 'b'], [/(?<=\s)--?[A-Za-z][\w-]*/.source, 'a'], [W('if|then|else|elif|fi|for|while|do|done|case|esac|function|in|return|export|local|source'), 'k'],
    [W('echo|cd|ls|cat|grep|sed|awk|curl|wget|git|npm|npx|node|pip3?|python3?|pkg|apt|sudo|mkdir|rm|cp|mv|chmod|chown|tar|unzip|ssh|docker|make|kill|touch|head|tail|sort|find|which|nano|vim'), 'f'], num];
  if (l === 'sql') return [[COMM.sql, 'c'], str, num, [W(SQLKW), 'k'], fn];
  if (l === 'markdown') return [[/```[\s\S]*?```|`[^`\n]+`/.source, 's'], [/(?<=^|\n)#{1,6}[^\n]*/.source, 'k'], [/\[[^\]\n]+\]\([^)\n]+\)/.source, 'f'], [/\*\*[^*\n]+\*\*|__[^_\n]+__/.source, 'y'], [/(?<=^|\n)[ \t]*(?:[-*+]|\d+\.)(?=\s)|(?<=^|\n)>/.source, 'n']];
  if (/^(yaml|toml|ini|conf)$/.test(l)) return [[COMM.hash, 'c'], str, [/(?<=^|\n)[ \t]*\[[^\]\n]+\]/.source, 'y'], [/(?<=^|\n)[ \t]*(?:-[ \t]+)?[\w.\/-]+(?=[ \t]*[:=])/.source, 'a'], [W('true|false|null|yes|no|on|off'), 'k'], num];
  if (l === 'dockerfile') return [[COMM.hash, 'c'], str, [/(?<=^|\n)[ \t]*(?:FROM|RUN|CMD|COPY|ADD|ENV|EXPOSE|WORKDIR|ENTRYPOINT|ARG|USER|VOLUME|LABEL|AS)\b/.source, 'k'], [/\$\{?\w+\}?/.source, 'b'], num];
  const cm = /^(python|ruby|yaml|toml|ini|r|perl|dockerfile|make|conf)$/.test(l) ? COMM.hash : COMM.c;
  const py = l === 'python' ? [[/"""[\s\S]*?"""|'''[\s\S]*?'''/.source, 's']] : [];
  return [[cm, 'c'], ...py, str, [/@[A-Za-z_][\w.]*/.source, 'a'], num, [W(KW), 'k'], [W(PRIM), 'y'], [W(BUILTIN), 'b'], [/\b[A-Z][A-Za-z0-9_]*\b/.source, 'y'], fn];
}
const HL = {};
function hl(code, lang) { // semua potongan di-escape, jadi aman dari HTML di dalam kode
  const l = langOf(lang);
  if (!l || /^(text|txt|plaintext|log|output|console)$/.test(l)) return esc(code);
  const k = HL[l] ||= (() => { const r = rulesFor(l); return { re: new RegExp(r.map((x) => `(${x[0]})`).join('|'), l === 'sql' ? 'gi' : 'g'), cls: r.map((x) => x[1]) }; })();
  k.re.lastIndex = 0;
  let out = '', last = 0, m;
  while ((m = k.re.exec(code))) {
    if (!m[0]) { k.re.lastIndex++; continue; }
    out += esc(code.slice(last, m.index)) + `<span class="t-${k.cls[m.findIndex((v, i) => i && v !== undefined) - 1]}">${esc(m[0])}</span>`;
    last = k.re.lastIndex;
  }
  return out + esc(code.slice(last));
}
// Tebak bahasa untuk blok kode tanpa label (model sering lupa menulisnya)
function guessLang(c) {
  const t = c.trim();
  if (/^<(!doctype|html|head|body|div|section|nav|header|footer|main|ul|form|script|style|link|meta)\b/i.test(t)) return 'html';
  if (/^[{\[][\s\S]*[}\]]$/.test(t) && /"[^"\n]*"\s*:/.test(t)) return 'json';
  if (/^(\$ |#!\/bin\/|(?:cd|ls|cat|npm|npx|pkg|apt|git|curl|nohup|python3?|node|pip|mkdir|rm|cp|mv|chmod|echo|export|sed|grep|kill|pkill)\s)/m.test(t) && !/[;{]\s*$/m.test(t)) return 'bash';
  if (/^\s*(def |class \w+(\(.*\))?:|import \w+|from \w+ import|print\()/m.test(t)) return 'python';
  if (/(^|\s)(function\s*\w*\(|const |let |var |=>|document\.|console\.)/.test(t)) return 'javascript';
  if (/^[^{}\n]+\{[^}]*:[^}]*;[^}]*\}/m.test(t)) return 'css';
  return '';
}
function md(text) {
  const t = document.createElement('template');
  t.innerHTML = marked.parse(text || '');
  clean(t.content);
  for (const tb of t.content.querySelectorAll('table')) tb.replaceWith(h('div', { class: 'tw' }, tb.cloneNode(true)));
  for (const pre of t.content.querySelectorAll('pre')) {
    const code = pre.querySelector('code'), lang = (code?.className.match(/language-([\w+#.-]+)/) || [])[1] || '';
    const src = pre.textContent;
    const lg = lang || guessLang(src);
    if (code) code.innerHTML = hl(src, lg);
    pre.replaceWith(h('div', { class: 'code' }, h('div', {}, h('span', { class: 'lg' }, h('i', { style: 'background:' + (LANG_COLOR[langOf(lg)] || 'var(--dim)') }), lg || 'kode'), iconBtn('copy', 'Salin kode', (e) => copy(src, e.currentTarget))), pre.cloneNode(true)));
  }
  return t.content;
}
async function copy(text, btn) {
  try {
    await navigator.clipboard.writeText(text);
    if (btn) { const o = btn.innerHTML; btn.innerHTML = svg('check'); setTimeout(() => (btn.innerHTML = o), 1200); } else toast('Tersalin');
  } catch { toast('Tidak bisa menyalin. Browser menolak akses clipboard.'); }
}
// Model penalaran kadang menulis <think>…</think> di dalam teks biasa.
const split = (m) => {
  const x = (m.content || '').match(/^\s*<think>([\s\S]*?)(?:<\/think>\s*|$)/);
  return [[m.think || '', x?.[1] || ''].join('').trim(), (x ? m.content.slice(x[0].length) : m.content || '').replace(/<choices>[\s\S]*?(?:<\/choices>|$)/, '').replace(/<ready\s*\/>/g, '').trimEnd()]; // pilihan rencana tampil sebagai kartu, bukan teks
};

// Daftar blok kode di jawaban: [bahasa, jumlah baris]. Blok yang belum ditutup (sedang ditulis) ikut dihitung.
const codes = (s) => [...s.matchAll(/```([\w+#.-]*)[^\n]*\n?([\s\S]*?)(?:```|$)/g)].map((x) => [x[1] || 'kode', x[2].replace(/\n$/, '').split('\n').length]);

// ---------- render pesan ----------
const near = () => { const b = $('#msgs'); return b.scrollHeight - b.scrollTop - b.clientHeight < 140; };
// Ikut ke bawah saat AI menjawab hanya selama pengguna tidak menggulir ke atas (niat dibaca dari sentuhan/roda, bukan dari jarak ke dasar).
const pinned = (el) => {
  if (el._fl) return el._fl;
  const f = el._fl = { on: true, t: 0, y: 0 }, hand = () => { f.t = Date.now(); };
  for (const ev of ['wheel', 'touchstart', 'touchmove', 'pointerdown', 'keydown']) el.addEventListener(ev, hand, { passive: true });
  el.addEventListener('scroll', () => {
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 24) f.on = true; else if (Date.now() - f.t < 1000 && el.scrollTop < f.y) f.on = false;
    f.y = el.scrollTop;
  }, { passive: true });
  return f;
};
const toEnd = () => { const b = $('#msgs'), go = () => { b.scrollTop = b.scrollHeight; }; pinned(b).on = true; go(); requestAnimationFrame(go); }; // dua kali: content-visibility memakai tinggi perkiraan sampai pesan bawah dihitung
function fileEl(f) {
  if (f.mime?.startsWith('image/')) return h('a', { href: dataUrl(f), download: f.name || 'gambar', title: 'Unduh' }, h('img', { src: dataUrl(f), alt: f.name || 'gambar', decoding: 'async', loading: 'lazy' }));
  if (f.mime?.startsWith('audio/')) return h('audio', { controls: true, src: dataUrl(f) });
  return h('span', { class: 'chip', html: svg('clip') }, f.name);
}
function paint(m, el) {
  if (m.role === 'user') {
    $('.body', el).replaceChildren(h('div', { class: 'att' }, (m.files || []).map(fileEl)), m.content, m.web?.results?.length ? h('div', { class: 'src' }, h('i', { html: svg('globe') }), m.web.results.map((r, i) => h('a', { href: r.url, target: '_blank', rel: 'noopener noreferrer', title: r.title }, `[${i + 1}] ${new URL(r.url).host}`))) : '');
    return;
  }
  const [think, ans] = split(m);
  $('.meta', el).textContent = [m.model || 'AI', m.streaming ? 'menulis…' : m.ms && (m.ms / 1000).toFixed(1) + ' dtk', m.usage?.in && '↑' + m.usage.in, m.usage?.out && '↓' + m.usage.out, m.stopped && 'dihentikan']
    .filter(Boolean).join(' · ');
  // Kartu proses: muncul bila ada pikiran atau kode. Selama menulis kode, jawaban ditahan di kartu dan baru tampil penuh setelah selesai.
  const cs = codes(ans), open = m.streaming && (ans.match(/```/g) || []).length % 2 === 1, hold = m.streaming && cs.length > 0;
  const pr = $('.proc', el), sec = ((m.streaming ? Date.now() - m.ts : m.ms) || 0) / 1000, last = cs.at(-1), dt = (a, b) => ` · ${((b - a) / 1000).toFixed(1)} dtk`;
  const timed = !!m.think && m.tk != null, end = m.ms ?? 0;
  // Sebelum jawaban muncul kartu proses tetap tampil: pengguna melihat model sedang bekerja (dan sudah berapa lama), bukan layar kosong lalu jawaban tiba-tiba.
  const me = provOf(m.provider)?.models?.find((x) => x.id === m.model), canThink = !!me && (thinkOf(me) || me.think), waiting = !!m.streaming && !ans && !cs.length && !m.steps?.length;
  pr.hidden = !think && !cs.length && !waiting;
  pr.classList.toggle('run', !!m.streaming);
  if (m.streaming && think && !el.dataset.auto) { pr.open = true; el.dataset.auto = '1'; } // pikiran mulai mengalir: buka kartu supaya terlihat
  else if (ans && !cs.length && el.dataset.auto === '1') { pr.open = false; el.dataset.auto = '2'; } // jawaban mulai: tutup lagi
  $('summary', pr).textContent = m.streaming
    ? (!ans ? (think || canThink ? 'Berpikir…' : 'Menunggu model…') : open ? `Menulis kode ${last[0]} · ${last[1]} baris…` : cs.length ? 'Menyusun jawaban…' : 'Menulis jawaban…') + ` · ${sec.toFixed(0)} dtk`
    : 'Proses selesai' + (m.ms ? ` · ${sec.toFixed(1)} dtk` : '');
  $('.steps', pr).replaceChildren(...[
    waiting && h('li', { class: 'now' }, 'Permintaan terkirim' + (m.tk == null ? ` · menunggu balasan pertama${sec >= 1 ? ` ${sec.toFixed(0)} dtk` : ''}` : '')),
    waiting && !think && canThink && sec >= 3 && h('li', { class: 'now' }, 'Model sedang berpikir. Isi pikirannya tidak dikirim oleh model ini.'),
    think && h('li', { class: m.streaming && !ans ? 'now' : '' }, 'Berpikir' + (timed ? dt(m.tk, m.tx ?? end) : m.streaming ? ` · ${Math.max(0, (Date.now() - m.ts - (m.tk ?? 0)) / 1000).toFixed(0)} dtk` : '')),
    ...cs.map((c, i) => h('li', { class: m.streaming && open && i === cs.length - 1 ? 'now' : '' }, `Kode ${c[0]} · ${c[1]} baris`)),
  ].filter(Boolean));
  $('.pthink', pr).replaceChildren(...(pr.open ? [md(think)] : [])); // kartu tertutup: isinya dibangun saat dibuka (toggle memanggil paint)
  const live = $('.live', pr);
  if (hold && pr.open) { live.replaceChildren(md(ans)); live.scrollTop = live.scrollHeight; } else live.replaceChildren();
  const tl = $('.tl', el);
  tl.hidden = !m.steps?.length;
  if (m.steps?.length) {
    if (!m.streaming && m.content && m.steps.length > 3) { // tugas selesai: kartu pergantian model tetap tampak, langkah kerja dirapikan dalam satu kartu yang dibangun saat dibuka
      const bad = m.steps.filter((x) => x.k === 'tool' && x.status === 'error').length, d2 = h('details', { class: 'steps2' }, h('summary', {}, `Langkah kerja (${m.steps.filter((x) => x.k === 'tool').length} alat${bad ? `, ${bad} gagal` : ''})`));
      tl.replaceChildren(...tlView(m, SWC), lazy(d2, () => d2.append(...tlView(m, (x) => !SWC(x)))));
    } else tl.replaceChildren(...tlView(m));
  }
  const a = $('.ans', el);
  a.hidden = hold;
  a.classList.toggle('wait', !!m.streaming && !think && !m.steps?.length && !waiting);
  a.replaceChildren(...(hold ? [] : [!m.streaming && m.report?.files?.length ? reportView(m.report) : null, md(ans), !m.streaming && m.raw ? h('details', { class: 'rawans' }, h('summary', {}, 'Jawaban asli dari Pekerja (sebelum dirapikan)'), md(m.raw)) : null].filter(Boolean))); // perubahan berkas di paling atas, lalu jawaban yang sudah diformat
  $('.imgs', el).replaceChildren(...(m.files || []).map(fileEl));
  $('.err', el).textContent = m.error ? 'Error: ' + m.error : '';
}
// ---------- Incode: garis waktu langkah agen (alat, izin, pindah model) ----------
const OPEN = new Set(); // langkah alat yang dibuka pengguna; bertahan walau layar digambar ulang
const TL = { list_dir: 'Melihat folder', read_file: 'Membaca', search: 'Mencari', system_info: 'Memeriksa sistem', web_search: 'Mencari di web', web_fetch: 'Membaca halaman web', write_file: 'Menulis', edit_file: 'Mengubah', run_command: 'Menjalankan', fix: 'Perbaiki error?' };
const ST = { ask: 'menunggu izin', run: 'berjalan', ok: 'selesai', error: 'gagal', denied: 'ditolak' };
const sayText = (t) => t.replace(/<tool\b[^>]*\/>|<tool\b[^>]*>[\s\S]*?<\/tool>/g, '').replace(/[ \t]*<\/?\s*(?:[|｜]|DSML\b)[\s\S]*$/, '').replace(/<tool\b[\s\S]*$/, '').trim(); // sembunyikan blok alat, termasuk yang masih ditulis
const SHUT = new Set(); // kartu yang sengaja ditutup pengguna
const answer = (m, s, allow) => api(`/jobs/${m.id}/answer`, 'POST', { tool: s.id, allow }).catch((e) => toast(e.message));
// Isi kartu dibangun saat pertama dibuka: chat Incode lama berisi ratusan langkah, dan membangun semuanya (dengan pewarnaan sintaks) membuat membuka chat berdetik-detik.
function lazy(d, build) { let done = false; const fill = () => { if (!done && d.open) { done = true; build(); } }; d.addEventListener('toggle', fill); fill(); return d; }
const STEPS = new WeakMap(); // elemen langkah dipakai ulang selama isinya tidak berubah, jadi streaming tidak membangun ulang semua langkah tiap frame
const cached = (s, sig, mk) => { const c = STEPS.get(s); if (c?.sig === sig) return c.el; const el = mk(); STEPS.set(s, { sig, el }); return el; };
const SWC = (s) => s.k === 'switch' || s.k === 'skip' || ((s.k === 'vision' || s.k === 'format') && s.state !== 'start' && s.state !== 'done'); // kartu pergantian/kegagalan model: selalu tampak
function toolView(m, s) {
  const a = s.args || {}, key = m.id + s.id, ask = s.status === 'ask';
  const target = a.pkg || a.path || a.url || a.pattern || (a.command || '').split('\n')[0].slice(0, 90), title = a.pkg ? 'Memasang paket' : TL[s.name] || s.name;
  const ext = (a.path || '').split('.').pop(), [eo, en] = (a.edit || '').split(/\n\+\+\+ baru\n/);
  const body = () => [a.command && h('pre', { html: '<span class="t-c">$</span> ' + hl(a.command, 'bash') }), a.content != null && h('pre', { html: hl(a.content, ext) }),
    a.edit && h('pre', { html: en == null ? esc(a.edit) : `<span class="dl">− lama</span>\n${hl(eo.replace(/^--- lama\n/, ''), ext)}\n<span class="dp">+ baru</span>\n${hl(en, ext)}` }),
    s.shots?.length && h('div', { class: 'shots' }, s.shots.map((u) => h('a', { href: u, target: '_blank', rel: 'noopener' }, h('img', { src: u, alt: 'Tangkapan layar halaman', loading: 'lazy' })))),
    s.out && (s.name === 'read_file' ? h('pre', { class: 'out', html: hl(s.out, ext) }) : h('pre', { class: 'out' }, s.out))];
  const tb = h('div', { class: 'tb' });
  const d = h('details', { class: 'tool ' + s.status, open: ask || OPEN.has(key) || (!SHUT.has(key) && (s.status === 'error' || s.name === 'run_command' || s.name === 'edit_file')) }, // perintah, perubahan, dan galat langsung terlihat
    h('summary', { onclick: () => { if (d.open) { OPEN.delete(key); SHUT.add(key); } else { OPEN.add(key); SHUT.delete(key); } } }, h('b', {}, title), h('small', { class: 'tn' }, s.name), target && h('code', {}, target), h('span', { class: 'st' }, s.label || (ST[s.status] || s.status) + (s.exit ? ' · exit ' + s.exit : ''))),
    tb,
    ask && h('div', { class: 'go' }, h('button', { type: 'button', class: 'btn p', onclick: (e) => { e.target.disabled = true; answer(m, s, true); } }, 'Izinkan'), h('button', { type: 'button', class: 'btn', onclick: (e) => { e.target.disabled = true; answer(m, s, false); } }, 'Tolak')));
  return lazy(d, () => tb.append(...body().filter(Boolean)));
}
function reportView(r) {
  const ext = (p) => p.split('.').pop(), files = r.files || [], cmds = r.cmds || [];
  const diff = (e, x) => h('pre', { html: `<span class="dl">− lama</span>\n${hl(e.old, x)}\n<span class="dp">+ baru</span>\n${hl(e.new, x)}` });
  const part = (sum, build) => { const d = h('details', {}, sum); return lazy(d, () => d.append(...[].concat(build()))); };
  return h('div', { class: 'rep' }, h('b', {}, 'Ringkasan perubahan'),
    files.length ? h('div', { class: 'rf' }, files.map((f) => part(h('summary', {}, h('code', {}, f.path), h('small', {}, f.edits.length ? `${f.edits.length} perubahan` : f.kinds.includes('baru') ? `baru · ${f.lines} baris` : `ditimpa · ${f.lines} baris`)),
      () => (f.edits.length ? f.edits.map((e) => diff(e, ext(f.path))) : h('pre', { html: hl(f.text || '', ext(f.path)) }))))) : h('p', { class: 'mute' }, 'Tidak ada berkas yang diubah.'),
    cmds.length ? part(h('summary', {}, `Perintah dijalankan (${cmds.length})`), () => h('pre', { html: cmds.map((c) => `<span class="${c.exit ? 'dl' : 'dp'}">${c.exit ? 'exit ' + c.exit : 'ok'}</span> ${hl(c.cmd, 'bash')}`).join('\n') })) : null);
}
function tlView(m, only) { // only: saring langkah mana yang digambar (indeks tetap dari daftar penuh)
  const last = m.steps.length - 1;
  return m.steps.flatMap((s, i) => {
    if (only && !only(s)) return [];
    if (s.k === 'switch') return [h('div', { class: 'swc' }, h('b', {}, 'Model diganti'),
      h('div', {}, h('span', { class: 'bad' }, s.from), ' bermasalah: ', s.reason, '.'), h('div', {}, h('span', { class: 'good' }, s.to), s.resumed ? ' melanjutkan dari catatan kerja yang sudah ada.' : ' mengerjakan tugas ini dari awal.'),
      s.pause ? h('small', {}, `${s.from} tidak dicoba lagi selama ${s.pause} menit (bisa diatur di Pengaturan > Incode).`) : null)];
    if (s.k === 'handoff') return s.to ? [h('details', { class: 'tool ok' }, h('summary', {}, h('b', {}, 'Serah-terima'), h('code', {}, `${s.from} → ${s.to}`), h('span', { class: 'st' }, s.ai ? 'diringkas AI' : 'dari catatan kerja')), h('div', { class: 'tb' }, h('pre', { class: 'out' }, s.summary)))] : [];
    if (s.k === 'skip') return [h('div', { class: 'swc' }, h('b', {}, 'Model dilewati'), h('div', {}, h('span', { class: 'bad' }, s.model), `: ${s.reason} pada percobaan sebelumnya, dijeda sekitar ${s.left || '?'} menit lagi.`))];
    if (s.k === 'vision') return [s.state === 'start' ? h('div', { class: 'sw' }, `Vision membaca lampiran: ${s.names}…`)
      : s.state === 'done' ? h('details', { class: 'tool ok' }, h('summary', {}, h('b', {}, 'Vision membaca lampiran'), h('code', {}, s.model), h('span', { class: 'st' }, 'selesai')), h('div', { class: 'md pbody' }, md(s.summary || '')))
      : s.state === 'fail' ? h('div', { class: 'swc' }, h('b', {}, 'Vision bermasalah'), h('div', {}, h('span', { class: 'bad' }, s.model), `: ${s.reason}.`, s.next ? ' Mencoba model Vision cadangan.' : ''))
      : h('div', { class: 'swc' }, h('b', {}, 'Vision gagal membaca lampiran'), h('div', {}, `${s.error || ''} Lampiran dikirim apa adanya ke Pekerja.`))];
    if (s.k === 'format') return [s.state === 'start' ? h('div', { class: 'sw' }, `Pemformat (${s.model}) merapikan jawaban…`) : s.state === 'done' ? h('div', { class: 'sw' }, `Jawaban dirapikan oleh ${s.model}.`) : h('div', { class: 'swc' }, h('b', {}, 'Pemformat gagal'), h('div', {}, `${s.model}: ${s.error || 'tidak ada jawaban'}. Jawaban asli Pekerja ditampilkan.`))];
    if (s.k === 'wait') return [h('div', { class: 'sw' }, `Menunggu ${s.model} pulih ${s.secs} dtk (${s.reason})`)];
    if (s.k === 'verify') return [h('div', { class: 'sw' }, `Memeriksa hasil (${s.round}/${s.of}): ${s.why}`)];
    if (s.k === 'compact') return [h('div', { class: 'sw' }, `Riwayat dipadatkan: ±${s.before} → ±${s.after} token`)];
    if (s.k === 'tool') { const a = s.args || {}; return [cached(s, [m.id, s.status, s.label, s.exit, (s.out || '').length, (s.shots || []).length, (a.content || '').length, (a.edit || '').length, (a.command || '').length].join('|'), () => toolView(m, s))]; }
    const t = sayText(s.text);
    return !t || (i === last && !m.streaming && m.content) ? [] : [cached(s, 'say|' + t.length, () => h('div', { class: 'md say' }, md(t)))]; // teks terakhir = jawaban akhir, tampil di .ans
  });
}

const idxOf = (m) => S.chat.messages.indexOf(m);
function msgEl(m) {
  const user = m.role === 'user', el = h('div', { class: 'msg ' + (user ? 'user' : 'ai') });
  el.innerHTML = user ? '<div class="body"></div>' : '<div class="meta"></div><details class="proc"><summary></summary><div class="pbody"><ul class="steps"></ul><div class="md pthink"></div><div class="md live"></div></div></details><div class="tl" hidden></div><div class="md ans"></div><div class="imgs"></div><div class="err"></div>';
  if (!user) $('.proc', el).addEventListener('toggle', () => paint(m, el)); // buka kartu: langsung isi tampilan langsungnya
  const acts = h('div', { class: 'acts' }, iconBtn('copy', 'Salin', () => copy(user ? m.content : split(m)[1])));
  if (user) acts.append(iconBtn('edit', 'Edit dan kirim ulang', () => edit(m)));
  else {
    acts.append(iconBtn('volume', 'Bacakan', () => speak(split(m)[1])), iconBtn('refresh', 'Buat ulang jawaban', () => regen(m)));
  }
  if (!user) acts.append(iconBtn('flag', 'Laporkan respons', () => reportDlg(S.chat, m)));
  acts.append(iconBtn('trash', 'Hapus pesan', () => { if (S.busy) return; S.chat.messages.splice(idxOf(m), 1); renderMsgs(); saveChat(); }));
  el.append(acts);
  paint(m, el);
  return el;
}
const SUGS = [['Uji penalaran', 'Mana yang lebih besar, 9,11 atau 9,9? Jelaskan langkah-langkahnya.'], ['Tulis kode', 'Buatkan fungsi JavaScript untuk mengurutkan array objek berdasarkan tanggal.'],
  ['Ringkas teks', 'Ringkas teks berikut menjadi 3 poin utama:\n\n'], ['Terjemahkan', 'Terjemahkan ke bahasa Inggris yang natural:\n\n']];
// Beranda = layar chat baru: sapaan, model aktif, contoh perintah, dan chat terakhir. Dibuka setiap server baru dijalankan.
function home(fade) {
  const none = !S.cfg.providers.length, hr = new Date().getHours(), hi = hr < 4 ? 'Selamat malam' : hr < 11 ? 'Selamat pagi' : hr < 15 ? 'Selamat siang' : hr < 18 ? 'Selamat sore' : 'Selamat malam', recent = S.chats.slice(0, 3);
  return h('div', { class: 'home' + (fade ? ' in' : '') }, h('h1', { class: 'hello' }, hi + '.'),
    h('p', { class: 'sub' }, none ? 'Belum ada AI. Tambahkan provider dan API key di Pengaturan, lalu mulai menguji.' : 'Apa yang ingin kamu uji hari ini?'),
    none ? h('button', { class: 'btn p hmodel', onclick: () => openSettings('providers') }, 'Tambah provider')
      : h('button', { class: 'btn hmodel', onclick: openPicker }, h('span', {}, pickLabel()), h('i', { html: svg('chev') })),
    none ? '' : h('div', { class: 'sugs' }, SUGS.map(([t, p]) => h('button', { type: 'button', class: 'sug', onclick: () => { $('#input').value = p; autosize(); $('#input').focus(); } }, h('b', {}, t), h('small', {}, p.trim())))),
    recent.length ? h('div', {}, h('h2', {}, 'Lanjutkan'), h('div', { class: 'recent' }, recent.map((c) => h('button', { type: 'button', onclick: () => openChat(c.id) }, h('i', { html: svg('note') }), h('span', {}, c.title))))) : '');
}
function renderMsgs() {
  const box = $('#msgs'), fade = S.fade; S.fade = false;
  if (!S.chat.messages.length) { box.replaceChildren(home(fade)); return; }
  box.replaceChildren(h('div', { class: 'col' + (fade ? ' fade' : '') }, S.chat.messages.map(msgEl)));
  toEnd();
}
// Fitur composer redup bila model pendukungnya belum diisi; klik tetap memberi tahu alasannya.
const FEAT = {
  web: () => [!!(provOf(S.chat.provider) && S.chat.model), 'Pilih model chat dulu untuk mencari di web.'],
  img: () => [!!(provOf(S.cfg.settings.imageProvider) && S.cfg.settings.imageModel), 'Atur model buat gambar di Pengaturan > Media.'],
  mic: () => [!!(provOf(S.cfg.settings.sttProvider) && S.cfg.settings.sttModel), 'Atur model suara-ke-teks di Pengaturan > Media.'],
};
// Tombol utama: kolom kosong = obrolan suara, ada isi = kirim, sedang menjawab = hentikan. Mikrofon (suara ke teks) tombol sendiri di sebelahnya.
const sendMode = () => (S.busy ? 'stop' : $('#input').value.trim() || S.files.length ? 'send' : 'voice');
const SENDBTN = { stop: ['stop', 'Hentikan'], send: ['send', 'Kirim'], voice: ['voice', 'Obrolan suara'] };
function drawBtn(el, key, icon, label) {
  if (el.dataset.mode === key) return;
  el.dataset.mode = key; el.innerHTML = svg(icon); el.title = label; el.setAttribute('aria-label', label);
}
function drawSend() {
  const k = sendMode(), el = $('#send'), m = $('#mic'), on = !!S.rec && S.rec.btn === m;
  drawBtn(el, k, ...SENDBTN[k]);
  el.disabled = !!S.rec && k !== 'stop'; // jangan kirim teks yang masih ditranskripsi
  drawBtn(m, on ? 'rec' : 'mic', on ? 'stop' : 'mic', on ? 'Selesai rekam' : 'Rekam suara');
  m.classList.toggle('off', !on && !FEAT.mic()[0]);
}
function plusMenu() {
  const opt = (v, icon, label, note) => [v, h('span', { class: 'oic' }, h('i', { html: svg(icon) }), h('span', {}, label)), h('small', { class: 'mute' }, note)];
  sheet('Tambah', [
    opt('persona', 'user', 'Kepribadian', (persona(S.chat.persona) || S.cfg.personas[0])?.name || ''),
    opt('img', 'image', 'Gambar', S.imgMode ? 'Aktif' : 'Buat gambar dari deskripsi'),
    opt('web', 'globe', 'Cari di web', S.cfg.settings.webChat ? 'Aktif' : 'Cari dulu sebelum menjawab'),
    opt('file', 'clip', 'Unggah berkas', 'Gambar, dokumen, atau teks')], null, (v) => {
    if (v === 'file') $('#file').click();
    else if (v === 'img') (S.imgMode || featTry('img')) && setImgMode(!S.imgMode);
    else if (v === 'web') { if (!S.cfg.settings.webChat && !featTry('web')) return; setWeb(!S.cfg.settings.webChat); saveCfg(); }
    else sheet('Kepribadian', S.cfg.personas.map((x) => [x.id, x.name, x.prompt ? h('small', { class: 'mute' }, x.prompt.slice(0, 70)) : '']), S.chat.persona, (id) => { S.chat.persona = S.cfg.settings.persona = id; saveCfg(); saveChat(); });
  });
}
function featTry(k) { // true bila fitur boleh dipakai; bila belum, tampilkan alasannya
  const [ok, msg] = FEAT[k]();
  if (!ok) toast(msg);
  return ok;
}
function renderBar() {
  const c = S.chat;
  const st = S.cfg.settings, ip = provOf(S.imgMode ? st.imageProvider : c.provider);
  drawSend();
  $('#pick').replaceChildren(ip ? badge(family(ip, S.imgMode ? st.imageModel : c.model)) : '', h('span', { class: 'pl' }, pickLabel()), h('i', { html: svg('chev') }));
}
function renderChips() {
  // Mode web/gambar kini ada di menu +, jadi tandanya (dan cara mematikan) tampil di sini.
  const mode = (on, icon, label, offLabel, off) => on && h('span', { class: 'chip' }, h('span', { html: svg(icon) }), label, h('button', { type: 'button', 'aria-label': offLabel, html: svg('x'), onclick: off }));
  $('#chips').replaceChildren(...[
    mode(S.cfg.settings.webChat, 'globe', 'Cari di web', 'Matikan cari di web', () => { setWeb(false); saveCfg(); }),
    mode(S.imgMode, 'image', 'Mode gambar', 'Matikan mode gambar', () => setImgMode(false)),
    ...S.files.map((f, i) => h('span', { class: 'chip' },
      f.mime.startsWith('image/') ? h('img', { src: dataUrl(f), alt: '' }) : h('span', { html: svg('clip') }), f.name,
      h('button', { type: 'button', 'aria-label': 'Buang ' + f.name, html: svg('x'), onclick: () => { S.files.splice(i, 1); renderChips(); } })))].filter(Boolean));
  drawSend();
}
function renderList() {
  const l = $('#list'), t0 = new Date().setHours(0, 0, 0, 0), D = 864e5;
  const grp = (u) => (u >= t0 ? 'Hari ini' : u >= t0 - D ? 'Kemarin' : u >= t0 - 7 * D ? '7 hari terakhir' : 'Lebih lama'); // daftar sudah urut terbaru dulu
  let last = '';
  l.replaceChildren(...(S.chats.length ? S.chats.flatMap((c) => {
    const g = grp(c.updated || 0), head = g !== last && !$('#q').value ? [h('div', { class: 'sb-grp' }, g)] : []; last = g;
    return [...head, h('div', { class: 'item' + (c.id === S.chat.id ? ' on' : '') },
      h('button', { class: 't', onclick: () => openChat(c.id) }, c.title, (c.running || LIVE.has(c.id)) && h('i', { class: 'ld', title: 'Sedang diproses' })), iconBtn('trash', 'Hapus chat', () => delChat(c)))];
  }) : [h('p', { class: 'mute pad' }, $('#q').value ? 'Tidak ada chat yang cocok.' : 'Belum ada riwayat.')]));
}
function renderAll() {
  $('#title').textContent = S.chat.title;
  renderBar(); renderMsgs(); renderList(); renderChips(); setImgMode(S.imgMode); setBusy(busy(S.chat));
}
