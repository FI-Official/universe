'use strict';
const $ = (s, r = document) => r.querySelector(s);
const uid = () => Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const enc = encodeURIComponent;
const ls = { get: (k) => { try { return localStorage.getItem(k); } catch { return null; } }, set: (k, v) => { try { localStorage.setItem(k, v); } catch {} } };

// ---------- ikon & helper DOM ----------
const IC = {
  gauge: '<path d="M4 17a8 8 0 1 1 16 0"/><path d="M12 17l4-5"/>', flag: '<path d="M4 22V4M4 4h13l-2 4 2 4H4"/>', bug: '<path d="M8 8h8v7a4 4 0 0 1-8 0Z"/><path d="M9 4l1.5 2M15 4l-1.5 2M4 12h4M16 12h4M5 19l3-2M19 19l-3-2"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>', plus: '<path d="M12 5v14M5 12h14"/>', x: '<path d="M18 6 6 18M6 6l12 12"/>',
  send: '<path d="M12 19V5M5 12l7-7 7 7"/>', stop: '<rect x="6" y="6" width="12" height="12" rx="2" fill="currentColor"/>',
  clip: '<path d="m21.4 11-9.2 9.2a6 6 0 0 1-8.5-8.5l9.2-9.2a4 4 0 0 1 5.7 5.7l-9.2 9.2a2 2 0 0 1-2.8-2.8l8.5-8.5"/>',
  voice: '<path d="M4 10v4M8 6v12M12 3v18M16 7v10M20 10v4"/>',
  mic: '<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M5 10v1a7 7 0 0 0 14 0v-1M12 18v4M8 22h8"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  wrench: '<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-.6-.6-2.4z"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/>',
  copy: '<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
  refresh: '<path d="M23 4v6h-6M1 20v-6h6"/><path d="M3.5 9a9 9 0 0 1 14.9-3.4L23 10M1 14l4.6 4.4A9 9 0 0 0 20.5 15"/>',
  trash: '<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v6M14 11v6"/>', edit: '<path d="M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/>',
  gear: '<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>',
  volume: '<path d="M11 5 6 9H2v6h4l5 4V5Z"/><path d="M15.5 8.5a5 5 0 0 1 0 7M19 5a10 10 0 0 1 0 14"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3"/>', check: '<path d="M20 6 9 17l-5-5"/>', chev: '<path d="m6 9 6 6 6-6"/>',
  dots: '<circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/>', play: '<path d="M7 4v16l13-8Z"/>', back: '<path d="m15 18-6-6 6-6"/>', next: '<path d="m9 18 6-6-6-6"/>',
  video: '<rect x="2" y="5" width="14" height="14" rx="2"/><path d="m16 10 6-3v10l-6-3Z"/>', info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  folder: '<path d="M3 6a2 2 0 0 1 2-2h4l2 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>', file: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9ZM14 3v6h6"/>',
  cpu: '<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/>',
  server: '<rect x="3" y="3" width="18" height="7" rx="2"/><rect x="3" y="14" width="18" height="7" rx="2"/><path d="M7 6.5h.01M7 17.5h.01"/>',
  user: '<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>', note: '<path d="M6 3h12v18l-6-4-6 4Z"/>',
  code: '<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>', palette: '<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18Z" fill="currentColor"/>',
  db: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
};
const svg = (n) => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${IC[n]}</svg>`;
const PROPS = new Set(['value', 'checked', 'disabled', 'selected']);
function h(tag, a = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(a)) {
    if (v == null || v === false || PROPS.has(k)) continue;
    if (k === 'class') e.className = v;
    else if (k === 'html') e.innerHTML = v; // hanya string konstan dari kode ini
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) e.append(c.nodeType ? c : document.createTextNode(c));
  for (const k of PROPS) if (a[k] !== undefined) e[k] = a[k]; // setelah anak: <select> butuh <option> dulu
  return e;
}
const iconBtn = (n, label, onclick, cls = '') => h('button', { type: 'button', class: 'icon ' + cls, title: label, 'aria-label': label, html: svg(n), onclick });
// Lembar pilihan pengganti <select> bawaan. opts = [[nilai, label, simpul tambahan (mis. label model)]].
function sheet(title, opts, val, on) {
  const d = h('dialog', { class: 'sheet', 'aria-label': title }), list = h('div', { class: 'opts' });
  const q = h('input', { type: 'search', class: 'msearch', placeholder: 'Cari', 'aria-label': 'Cari', autocomplete: 'off', oninput: () => draw() });
  const draw = () => { const k = q.value.trim().toLowerCase(); list.replaceChildren(...opts.filter((o) => !k || String(o[1]).toLowerCase().includes(k)).map(([v, l, x]) =>
    h('button', { type: 'button', class: 'opt' + (v === val ? ' on' : ''), onclick: () => { d.close(); on(v); } }, h('span', { class: 'ol' }, h('span', { class: 'ot' }, l), x || ''), v === val ? h('i', { html: svg('check') }) : ''))); };
  d.append(h('div', { class: 'shh' }, title), opts.length > 8 ? q : '', list);
  d.onclick = (e) => { if (e.target === d) d.close(); };
  d.addEventListener('close', () => d.remove());
  draw(); document.body.append(d); d.showModal(); $('.opt.on', d)?.scrollIntoView({ block: 'center' });
}
const sel = (opts, val, on, title = 'Pilih') => {
  const lab = h('span', {}), show = () => { lab.textContent = (opts.find((o) => o[0] === val) || opts[0] || [])[1] ?? ''; };
  show();
  return h('button', { type: 'button', class: 'selbtn', onclick: () => sheet(title, opts, val, (v) => { val = v; show(); on(v); }) }, lab, h('i', { html: svg('chev') }));
};
const dataUrl = (f) => `data:${f.mime};base64,${f.data}`;
const b64 = (blob) => new Promise((ok) => { const fr = new FileReader(); fr.onload = () => ok(fr.result.split(',')[1]); fr.readAsDataURL(blob); });

function toast(t) {
  try { devEv('toast', { msg: String(t?.textContent ?? t).slice(0, 300) }); } catch {} // apa yang dilihat pengguna ikut tercatat
  const d = h('div', {}, t);
  $('#toast').append(d);
  setTimeout(() => d.remove(), 4200);
  return d;
}
function ask(message, { input, ok = 'OK', cancel = 'Batal' } = {}) {
  return new Promise((res) => {
    const d = $('#dlg'), f = h('form', { method: 'dialog' }, h('p', {}, message),
      input !== undefined && h('input', { name: 'v', value: input, autocomplete: 'off' }),
      h('div', { class: 'actions' }, h('button', { class: 'btn p', value: '1' }, ok), h('button', { class: 'btn', value: '0', formnovalidate: true }, cancel)));
    d.replaceChildren(f);
    d.returnValue = ''; // tanpa ini, Escape mewarisi jawaban "OK" dari dialog sebelumnya
    d.onclose = () => res(d.returnValue === '1' ? (input !== undefined ? f.v.value : true) : null);
    d.showModal();
    if (input !== undefined) f.v.select();
  });
}

// ---------- state & config ----------
const O = 'openai';
const PRESETS = [ // daftar tetap: hanya provider ini yang bisa ditambahkan (logo dikenali otomatis dari nama)
  { name: 'OpenAI', type: O, url: 'https://api.openai.com/v1', note: 'Berbayar per pemakaian.' },
  { name: 'Claude (Anthropic)', type: 'anthropic', url: 'https://api.anthropic.com/v1', note: 'Berbayar per pemakaian.' },
  { name: 'Google Gemini', type: 'gemini', url: 'https://generativelanguage.googleapis.com/v1beta', note: 'Model Flash, Flash-Lite, Live, TTS, dan transkripsi gratis dengan batas per menit dan per hari (Google AI Studio). Model Pro dan model gambar berbayar.' },
  { name: 'DeepSeek', type: O, url: 'https://api.deepseek.com/v1', note: 'Berbayar per pemakaian (harga murah).' },
  { name: 'Qwen (Alibaba)', type: O, url: 'https://dashscope-intl.aliyuncs.com/compatible-mode/v1', note: 'Berbayar per pemakaian. Akun baru bisa mendapat kuota gratis awal.' },
  { name: 'Kimi (Moonshot)', type: O, url: 'https://api.moonshot.ai/v1', note: 'Berbayar per pemakaian.' },
  { name: 'Meta Llama', type: O, url: 'https://api.meta.ai/v1', note: 'Meta Model API (model Muse). Llama API lama ditutup 6 Juli 2026.' },
  { name: 'xAI (Grok)', type: O, url: 'https://api.x.ai/v1', note: 'Berbayar per pemakaian.' },
  { name: 'Mistral', type: O, url: 'https://api.mistral.ai/v1', note: 'Paket gratis (Experiment) dengan batas pemakaian. Paket berbayar untuk batas lebih besar.' },
  { name: 'Perplexity', type: O, url: 'https://api.perplexity.ai', note: 'Berbayar per pemakaian.' },
  { name: 'OpenRouter', type: O, url: 'https://openrouter.ai/api/v1', note: 'Satu key untuk banyak model. Model berakhiran :free gratis dengan batas per menit dan per hari. Harga dibaca dari API.' },
  { name: 'Groq', type: O, url: 'https://api.groq.com/openai/v1', note: 'Paket gratis dengan batas permintaan per hari dan token per menit untuk tiap model.' },
  { name: 'NVIDIA NIM', type: O, url: 'https://integrate.api.nvidia.com/v1', note: 'Gratis untuk pengembang, batas sekitar 40 permintaan per menit untuk semua model. Perlu verifikasi nomor telepon.' },
];
const isPreset = (p) => PRESETS.some((x) => x.url === p.baseUrl); // provider lama buatan sendiri tetap bisa diubah Base URL-nya
const TYPES = [['openai', 'Kompatibel OpenAI (OpenAI, OpenRouter, Groq, Ollama, dll.)'], ['anthropic', 'Anthropic'], ['gemini', 'Google Gemini']];
const DEF = {
  personas: [
    { id: 'default', name: 'Default', prompt: 'Kamu asisten yang membantu. Jawab dalam bahasa yang sama dengan pengguna, ringkas dan jelas, dan gunakan Markdown bila perlu.' },
    { id: 'coder', name: 'Programmer', prompt: 'Kamu programmer senior. Beri solusi paling sederhana yang benar, sertakan kode dalam blok berbahasa, dan jelaskan alasannya singkat.' },
    { id: 'translator', name: 'Penerjemah', prompt: 'Kamu penerjemah. Terjemahkan teks pengguna antara Indonesia dan Inggris tanpa komentar tambahan.' },
  ],
  settings: { provider: '', model: '', persona: 'default', temperature: '', topP: '', maxTokens: '', maxHistory: '', stream: true,
    imageProvider: '', imageModel: '', imageSize: '', ttsProvider: '', ttsModel: '', ttsVoice: '', autoSpeak: false, sttProvider: '', sttModel: '', autoSend: false, denoise: true, sttLang: 'id', voiceProvider: '', voiceModel: '',
    incode: { perms: { read: 'ask', write: 'ask', exec: 'ask', web: 'allow' }, models: [], maxSteps: 40, verify: true, cooldownMin: 5, thinkSec: 300, stepTokens: 32000, quotaGuard: true, quotaSwitchPct: 90, vision: [], format: { provider: '', model: '' } }, webChat: false, dev: { log: true, content: false }, quota: { rules: [], warnPct: 80 } },
  search: { provider: 'duckduckgo', url: '', max: 5 },
  memory: { mode: 'manual', items: [], provider: '', model: '', sum: true },
};
const S = { cfg: null, chats: [], chat: null, busy: false, ctrl: null, files: [], imgMode: false, rec: null, audio: null, nav: '', edit: '', editP: '', man: {} };

async function api(path, method = 'GET', body, signal) {
  const r = await fetch('/api' + path, { method, signal, headers: body ? { 'Content-Type': 'application/json' } : {}, body: body && JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) { devEv('apierr', { path, method, status: r.status, error: String(j.error || '').slice(0, 300) }); throw new Error(j.error || 'HTTP ' + r.status); }
  return j;
}
let saveT;
async function persist() {
  const sent = Object.fromEntries(S.cfg.providers.map((p) => [p.id, p.apiKey])), sentSearch = S.cfg.search.apiKey;
  try {
    const r = await api('/config', 'PUT', S.cfg);
    for (const rp of r.providers) {
      const p = S.cfg.providers.find((x) => x.id === rp.id);
      if (p) { p.keyHint = rp.keyHint; if (p.apiKey === sent[p.id]) delete p.apiKey; }
    }
    if (r.search) { S.cfg.search.keyHint = r.search.keyHint; if (S.cfg.search.apiKey === sentSearch) delete S.cfg.search.apiKey; }
    $('#saved').textContent = 'Tersimpan';
    setTimeout(() => ($('#saved').textContent = ''), 1500);
  } catch (e) { toast('Gagal menyimpan pengaturan: ' + e.message); }
}
function saveCfg() { clearTimeout(saveT); saveT = setTimeout(persist, 350); }
const flushCfg = () => { clearTimeout(saveT); return persist(); };
// Reset pabrik: tiga lapis pengaman (dialog, ketik RESET, tombol). Setelah itu halaman dimuat ulang seperti pemakaian pertama.
async function factoryReset() {
  const p = await api('/reset');
  const pk = h('input', { type: 'checkbox', checked: true }), pj = h('input', { type: 'checkbox' });
  const opt = (box, label, list) => h('label', { class: 'chk' }, box, h('span', {}, h('span', {}, label), h('small', { class: 'raw' }, list)));
  const v = await ask(h('div', {}, h('b', {}, 'Setel ulang Universe AI?'),
    h('p', {}, 'Semua chat, API key, pengaturan, memory, model lokal, suara, dan data lain dihapus permanen. Tidak bisa dibatalkan.'),
    p.packages.length ? opt(pk, 'Copot juga program yang diunduh', p.packages.join(', ')) : '',
    p.projects.length ? opt(pj, 'Hapus juga folder proyek Incode di ~/project', p.projects.join(', ')) : '',
    h('p', {}, 'Ketik RESET untuk melanjutkan.')), { input: '', ok: 'Reset sekarang' });
  if (v == null) return;
  if (v.trim() !== 'RESET') return toast('Kata tidak cocok. Tidak ada yang dihapus.');
  clearTimeout(saveT);
  document.body.append(h('div', { id: 'resetting', role: 'status' }, h('i', { class: 'spin' }), h('span', {}, 'Menyetel ulang Universe AI…')));
  let r;
  try { r = await api('/reset', 'POST', { confirm: 'RESET', packages: p.packages.length > 0 && pk.checked, projects: pj.checked }); }
  catch (e) { $('#resetting').remove(); return toast(e.message); }
  if (r.failed.length) await ask(h('span', {}, 'Program ini gagal dicopot: ', h('span', { class: 'raw' }, r.failed.join(', '))), { ok: 'Lanjutkan' });
  const clear = () => { try { localStorage.clear(); sessionStorage.clear(); } catch {} };
  clear();
  await waitRestart(clear);
}
async function waitRestart(clear = () => {}) {
  for (let i = 0; i < 40; i++) { // tunggu server hidup lagi
    await new Promise((ok) => setTimeout(ok, 750));
    try { if ((await fetch('/api/config', { cache: 'no-store' })).ok) { clear(); return location.replace('/'); } } catch {}
  }
  $('#resetting span').textContent = 'Server belum hidup lagi. Jalankan sh start.sh di Termux, lalu muat ulang halaman ini.';
}
// Cadangan: konfirmasi dulu, lalu zip dialirkan server dan diunduh browser.
async function backupData() {
  await flushCfg();
  const i = await api('/backup?info=1');
  if (!(await ask(h('div', {}, h('b', {}, 'Cadangkan semua data?'),
    h('p', {}, 'Chat, API key, pengaturan, memory, model lokal, suara, dan folder proyek Incode disatukan dalam satu file zip lalu diunduh. Program unduhan tidak ikut.'),
    h('p', {}, `Ukuran sekitar ${fsize(i.size)} (${i.files} file).`),
    h('p', { class: 'mute warn' }, 'File ini berisi API key. Simpan di tempat aman dan jangan dibagikan.')), { ok: 'Cadangkan' }))) return;
  const a = h('a', { href: '/api/backup', download: '' });
  document.body.append(a); a.click(); a.remove();
  toast('Cadangan sedang diunduh. Lihat notifikasi unduhan browser.');
}
// Pulihkan: pilih zip cadangan, konfirmasi, unggah; server memasang datanya lalu memulai ulang.
function restoreData() {
  const f = h('input', { type: 'file', accept: '.zip,application/zip' });
  f.onchange = () => runRestore(f.files[0]).catch((e) => toast(e.message));
  f.click();
}
async function runRestore(file) {
  if (!file || !(await ask(h('div', {}, h('b', {}, 'Pulihkan data dari cadangan?'),
    h('p', { class: 'raw' }, `${file.name} (${fsize(file.size)})`),
    h('p', {}, 'Chat, API key, pengaturan, memory, dan model diganti dengan isi cadangan. Data sekarang disimpan di data/.sebelum-pulih. File proyek yang sudah ada tidak ditimpa.'),
    h('p', {}, 'Program unduhan tidak ikut; unduh lagi dari Pengaturan. Tutup tab Universe AI lain dulu.')), { ok: 'Pulihkan' }))) return;
  clearTimeout(saveT);
  document.body.append(h('div', { id: 'resetting', role: 'status' }, h('i', { class: 'spin' }), h('span', {}, 'Memulihkan data…')));
  try {
    const r = await fetch('/api/restore', { method: 'POST', headers: { 'Content-Type': 'application/zip' }, body: file });
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
  } catch (e) { $('#resetting').remove(); throw e; }
  await waitRestart();
}
const provOf = (id) => S.cfg.providers.find((p) => p.id === id);
// Pilihan yang menunjuk provider terhapus dikosongkan: layar menampilkannya sebagai "bawaan", tetapi permintaannya gagal.
function dropDeadRefs() {
  const st = S.cfg.settings, ic = st.incode;
  for (const [o, pk, mk] of [[S.cfg.memory, 'provider', 'model'], [st, 'imageProvider', 'imageModel'], [st, 'ttsProvider', 'ttsModel'], [st, 'sttProvider', 'sttModel'], [st, 'voiceProvider', 'voiceModel'], [ic.format, 'provider', 'model'], ...[...ic.models, ...ic.vision].map((s) => [s, 'provider', 'model'])])
    if (o[pk] && (!provOf(o[pk]) || (o[pk] === 'local' && o[mk] && !localModel(o[pk], o[mk])))) o[pk] = o[mk] = '';
}
// ---------- aturan model lokal ----------
const localModel = (pid, mid) => (pid === 'local' ? provOf('local')?.models.find((m) => m.id === mid) : null);
const CLS = { kecil: 'Kecil', medium: 'Medium', besar: 'Besar' };
// Incode: wajib deep thinking dan medium/besar (server memeriksa ulang). Pencatat memory: kecil/medium saja.
const localOK = (m, tag) => !m.local || (/^(code\d|vis\d|fmt)$/.test(tag) ? !!m.think && (m.cls === 'medium' || m.cls === 'besar') : tag === 'mem' ? m.cls !== 'besar' : true);
const persona = (id) => S.cfg.personas.find((p) => p.id === id);
// Model disimpan sebagai {id, kind, free, on, vision?, think?}. kind: text/image/audio/embedding/video/other. free: true (gratis, lokal) / 'limited' (gratis dengan batas) / false (berbayar) / null (tidak diketahui).
const KINDS = { text: 'Teks', image: 'Gambar', audio: 'Suara', embedding: 'Embedding', video: 'Video', other: 'Lainnya' };
const ORDER = Object.keys(KINDS);
const kindOf = (m) => (KINDS[m.kind] ? m.kind : 'text');
const reOf = (x) => { try { return x ? new RegExp(x, 'i') : null; } catch { return null; } };
// Label harga dan kemampuan HANYA dari hasil Scan (m.scan, dihitung server), bukan tebakan nama.
const PRICE = (s) => (s.free === true ? ['Gratis', 'free'] : s.free === 'limited' ? ['Terbatas', 'lim'] : s.free === false ? ['Berbayar', 'paid']
  : s.kind === 'unsupported' ? ['Tidak didukung', 'unk'] : s.kind === 'terms' ? ['Perlu persetujuan', 'unk'] : s.kind === 'access' ? ['Terkunci', 'bad'] : ['Belum pasti', 'unk']);
const priceTag = (m) => (m.local ? ['Di perangkat', 'free'] : m.scan ? PRICE(m.scan) : ['Belum discan', 'unk']);
const gone = (m) => !!m.scan && !m.scan.ok && m.scan.kind === 'gone'; // tidak tersedia di provider: tidak diperlihatkan
// hanya model teks (termasuk vision/berpikir) boleh jadi pilihan chat; yang terbukti bukan model chat dikeluarkan. Gambar dan suara diatur di Media
const chatOk = (m) => kindOf(m) === 'text' && !gone(m) && m.scan?.kind !== 'unsupported' && !(m.scan?.ok && !m.scan.caps?.includes('text'));
const isOn = (m) => m.on !== false && !gone(m); // config lama tanpa penanda: semua model dianggap aktif
const firstText = (p) => p?.models?.find((m) => isOn(m) && chatOk(m))?.id || '';
const visionLike = (id) => /vision|(^|[\/_:.-])vl([-_.]|$)|llava|pixtral|molmo|internvl|minicpm-v|gpt-4o|gpt-4\.[15]|gpt-5|gemini|claude(?!-(2|instant))|llama-?3\.2-(11|90)b|llama-?4|gemma-?3(?!n)|grok-[2-9]|mistral-(small-3|medium)/i.test(id);
const has = (m, c) => !!m.scan?.caps?.includes(c), thinkOf = (m) => has(m, 'think'), visionOf = (m) => has(m, 'vision');
const CAPL = { text: 'Teks', think: 'Berpikir', vision: 'Vision', file: 'Dokumen', audio: 'Audio', image: 'Buat gambar', stt: 'Suara → Teks', tts: 'Teks → Suara' };
const scanKind = (m) => { const k = kindOf(m); return k === 'audio' ? (sttLike(m.id) ? 'stt' : 'tts') : ['text', 'image'].includes(k) ? k : ''; }; // jenis yang bisa discan
const canSee = (m) => (m.scan?.ok ? has(m, 'vision') : visionLike(m.id)); // hanya untuk peringatan lampiran bila model belum discan
// Daftar baru dari API: pilihan aktif yang lama dipertahankan, model baru nonaktif; minimal satu model teks aktif supaya chat langsung jalan.
function mergeModels(p, fresh) {
  const old = new Map((p.models || []).map((m) => [m.id, m]));
  const manual = [...old.values()].filter((m) => m.manual && !fresh.some((f) => f.id === m.id)); // diketik sendiri: tidak ikut terhapus
  p.models = fresh.map((m) => ({ ...m, ...(old.get(m.id)?.manual && { manual: true }), on: old.has(m.id) ? isOn(old.get(m.id)) : false, ...(old.get(m.id)?.test && { test: old.get(m.id).test }), ...(old.get(m.id)?.scan && { scan: old.get(m.id).scan }) })).concat(manual);
  const f = p.models.find((m) => kindOf(m) === 'text');
  if (!p.models.some(isOn) && f) f.on = true;
}
const sttLike = (id) => /whisper|transcri|stt|scribe/i.test(id);
const capLabel = (m) => { const k = kindOf(m); if (m.voice) return m.voice === 'stt' ? 'Suara → Teks' : 'Teks → Suara'; return k === 'audio' ? (sttLike(m.id) ? 'Suara → Teks' : 'Teks → Suara') : KINDS[k]; };
// Hanya nama model; providernya sudah terwakili logo di sebelahnya.
const pickLabel = () => (S.imgMode ? S.cfg.settings.imageModel : provOf(S.chat.provider) && S.chat.model) || 'Pilih model';

// Logo resmi tidak disertakan: taruh berkas di logo/<keluarga>.svg|png|webp|jpg (lihat logo/README.txt). Tanpa berkas: monogram.
const LOGOS = {};
const FAM = [[/nvidia|nemotron/, 'nvidia'], [/(^|[-/])gpt|\bo[134]\b|dall-e|whisper|(^|\/)tts-|text-embedding|openai|davinci/, 'openai'], [/claude|anthropic/, 'anthropic'], [/gemini|gemma|imagen|veo|google/, 'google'],
  [/llama|\bmeta\b/, 'meta'], [/mistral|mixtral|codestral|pixtral|ministral/, 'mistral'], [/deepseek/, 'deepseek'], [/grok|\bxai\b|x-ai/, 'xai'],
  [/qwen|qwq/, 'qwen'], [/command-r|cohere/, 'cohere'], [/sonar|perplexity/, 'perplexity'], [/\bphi-|microsoft/, 'microsoft'], [/hugging/, 'huggingface'], [/z\.ai|z-ai|zhipu|glm/, 'zai'], [/kimi|moonshot/, 'moonshot'], [/lm studio/, 'lmstudio']];
// Urutan: pembuat model dari awalan id ("nvidia/...", "google/..."), lalu tipe provider (Gemini = Google, Claude = Anthropic), lalu nama model, lalu nama provider.
const family = (p, id = '') => {
  const x = id.toLowerCase().replace(/^models\//, ''), n = (p?.name || '').toLowerCase(), v = x.includes('/') ? x.split('/')[0] : '';
  const by = (s) => FAM.find(([r]) => r.test(s));
  return ((v && by(v)) || (p?.type === 'gemini' && [0, 'google']) || (p?.type === 'anthropic' && [0, 'anthropic']) || by(x) || by(n) || [0, n.split(/\W+/)[0] || '?'])[1];
};
const ALIAS = { openai: ['chatgpt', 'gpt'], anthropic: ['claude'], google: ['gemini'], meta: ['llama'], xai: ['grok'], microsoft: ['copilot'] };
const badge = (key) => { const f = LOGOS[key] || (ALIAS[key] || []).map((a) => LOGOS[a]).find(Boolean); return f ? h('img', { class: 'logo', src: 'logo/' + enc(f), alt: '' }) : h('span', { class: 'logo mono' }, key[0].toUpperCase()); };
