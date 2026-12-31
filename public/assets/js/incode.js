'use strict';
// Incode: ruang kerja coding (bukan chat). Pilih/buat proyek (~/project/<nama>), lihat pohon berkas, edit dan simpan sendiri,
// dan minta AI mengerjakan proyek itu. AI baru tahu perubahanmu setelah kamu menyimpan (server mencatat berkas yang disimpan).
// Memakai helper global dari app.js: h, svg, IC, $, api, ask, toast, uid, md, paint, fold, chatCall, near, provOf, openSettings, split, ls.
(() => {
Object.assign(IC, {
  folder: '<path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>',
  file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8Z"/><path d="M14 3v5h5"/>',
  save: '<path d="M5 3h11l3 3v15H5Z"/><path d="M8 3v6h8V3M8 21v-7h8v7"/>',
  eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>',
  more: '<circle cx="12" cy="5" r="1.5" fill="currentColor"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/><circle cx="12" cy="19" r="1.5" fill="currentColor"/>',
  play: '<path d="M7 4.5v15l12-7.5Z" fill="currentColor"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  hist: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5M12 7v5l3 2"/>',
  spark: '<path d="m12 3 1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9Z"/><path d="M19 17v4M17 19h4"/>',
});
const W = { pj: null, list: [], tree: [], open: new Set(), tabs: [], cur: '', chat: null, pane: 'files', ref: {}, first: true, pv: 'index.html', files: [] };
const mobile = () => matchMedia('(max-width: 860px)').matches; // ponsel: satu panel per layar + navigasi bawah; desktop: tiga kolom
const WLIVE = new Map(), WCTRL = new Map(); // id chat -> objek chat yang sedang diikuti; id pesan AI -> AbortController koneksi menonton
const dirty = (t) => t.text !== t.orig;
const base = (p) => p.split('/').pop();
async function cp(path, method = 'GET', body) { // API proyek; galatnya membawa isi respons (mis. needConfirm, path)
  const r = await fetch('/api/code' + path, { method, headers: body ? { 'Content-Type': 'application/json' } : {}, body: body && JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(j.error || 'HTTP ' + r.status), j);
  return j;
}
const pf = (p) => `/projects/${W.pj.id}/file?path=${enc(p)}`;

// ---------- masuk / keluar ----------
function openCode() {
  W.keep = 1; leave(); W.keep = 0; // tetap di Incode: tumpukan back jangan dibuang
  document.body.classList.add('incode'); $('#code').hidden = false; window.codeFiles = (l) => W.pj && codeFiles(l); // seret-lepas berkas ke chat proyek
  if (!B.has('incode')) B.push('incode', leaveCode);
  if (W.pj) { if (!B.has('proj')) B.push('proj', backProj); drawWork(); } else home();
}
function leaveCode() { W.keep = 1; closeCode(); W.keep = 0; } // dipanggil dari back: entrinya sudah terpakai
function closeCode() { if (!W.keep) B.drop((b) => /^(incode|proj|pane)$/.test(b.key)); document.body.classList.remove('incode'); $('#code').hidden = true; window.codeFiles = null; }
const head = (title, sub, ...right) => h('header', { class: 'ic-head' },
  h('button', { type: 'button', class: 'icon ic-menu', 'aria-label': 'Menu', html: svg('menu'), onclick: () => $('#menu').click() }),
  W.pj ? h('button', { type: 'button', class: 'ic-ttl', title: 'Ganti proyek', onclick: backHome }, h('b', {}, title), sub && h('small', {}, sub)) : h('div', { class: 'ic-ttl' }, h('b', {}, title), sub && h('small', {}, sub)), ...right);

// ---------- daftar & buat proyek ----------
async function home() {
  B.drop((b) => b.key === 'proj'); // daftar proyek: lapisan proyek tidak ada lagi
  W.pj = null; ls.set('lastProject', '');
  $('#code').replaceChildren(head('Incode', 'Vibe coding di Termux'), h('div', { class: 'ic-home' }, h('p', { class: 'mute pad' }, 'Memuat…')));
  try { W.list = await cp('/projects'); } catch (e) { toast(e.message); W.list = []; }
  if (W.pj || !document.body.classList.contains('incode')) return;
  const noModel = !S.cfg.settings.incode.models.some((m) => provOf(m.provider) && m.model);
  const pop = h('div', { class: 'ic-pop', hidden: true }, h('button', { type: 'button', onclick: newDlg }, 'Proyek baru'), h('button', { type: 'button', onclick: () => openSettings('incode') }, 'Model dan izin'));
  const more = h('div', { class: 'ic-more' }, iconBtn('more', 'Menu', (e) => { e.stopPropagation(); pop.hidden = !pop.hidden; if (!pop.hidden) document.addEventListener('click', () => (pop.hidden = true), { once: true }); }), pop);
  $('#code').replaceChildren(head('Incode', '', more), h('div', { class: 'ic-home' }, h('div', { class: 'ic-homec' },
    noModel && h('div', { class: 'ic-note' }, h('span', {}, 'Pilih 1 sampai 3 model coding dulu. Bila satu model kehabisan kuota atau error, Incode pindah sendiri ke model lain.'), h('button', { class: 'btn sm', onclick: () => openSettings('incode') }, 'Pilih model')),
    W.list.length ? h('div', { class: 'ic-list' }, W.list.map((p) => h('div', { class: 'ic-card' },
      h('button', { type: 'button', class: 'ic-pick', onclick: () => openProject(p) }, h('b', {}, p.name), h('small', { class: 'mute' }, p.path)),
      pmenu(p)))) : h('p', { class: 'ic-empty' }, 'Belum ada proyek.', h('br'), 'Ketuk ⋯ di kanan atas, lalu pilih Proyek baru.'))));
}
function pmenu(p) { // titik tiga tiap proyek
  const pop = h('div', { class: 'ic-pop', hidden: true }, h('button', { type: 'button', onclick: () => insDlg(p) }, 'Instruksi khusus'), h('button', { type: 'button', onclick: () => delProject(p) }, 'Hapus dari daftar'));
  return h('div', { class: 'ic-more' }, iconBtn('more', 'Menu proyek ' + p.name, (e) => { e.stopPropagation(); pop.hidden = !pop.hidden; if (!pop.hidden) document.addEventListener('click', () => (pop.hidden = true), { once: true }); }), pop);
}
function insDlg(p) { // instruksi khusus: berlaku di setiap perintah proyek ini, di samping pengetahuan Termux bawaan
  const ta = h('textarea', { rows: '9', maxlength: '4000', class: 'ic-ins', placeholder: 'Contoh:\n- Pakai HTML, CSS, dan JavaScript biasa tanpa framework.\n- Tampilan gelap, mobile-first.\n- Jangan pasang paket tanpa bertanya dulu.\n- Komentar kode dalam bahasa Indonesia.', 'aria-label': 'Instruksi khusus' });
  ta.value = p.instructions || '';
  const n = h('small', { class: 'mute' }), cnt = () => (n.textContent = `${ta.value.length}/4000`); ta.oninput = cnt; cnt();
  const d = h('dialog', { class: 'ic-dlg', 'aria-label': 'Instruksi khusus' }, h('form', { class: 'ic-new', onsubmit: async (e) => {
    e.preventDefault();
    try { const r = await cp(`/projects/${p.id}/instructions`, 'PUT', { text: ta.value }); if (r.text) p.instructions = r.text; else delete p.instructions; if (W.pj?.id === p.id) W.pj.instructions = p.instructions; d.close(); toast('Instruksi disimpan'); } catch (er) { toast(er.message); }
  } }, h('b', {}, 'Instruksi khusus'), h('small', { class: 'mute' }, `Proyek ${p.name}. AI membacanya di setiap perintah, selain pengetahuan Termux yang sudah bawaan.`), ta, n,
  h('div', { class: 'row' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Batal'), h('button', { class: 'btn p', type: 'submit' }, 'Simpan'))));
  d.addEventListener('close', () => d.remove()); document.body.append(d); d.showModal(); ta.focus();
}
function newDlg() { // nama proyek = nama folder, jadi spasi diganti minus
  const name = h('input', { placeholder: 'nama-proyek', autocapitalize: 'off', spellcheck: 'false', maxlength: '60', required: true, 'aria-label': 'Nama proyek' });
  name.pattern = '\\w[\\w.\\-]*'; name.title = 'Tanpa spasi: huruf, angka, titik, minus, garis bawah';
  const hint = h('small', {}, 'Folder dibuat di ~/project/<nama-project>. Tanpa spasi.');
  name.oninput = () => { name.value = name.value.replace(/\s+/g, '-'); hint.textContent = `Folder dibuat di ~/project/${name.value || '<nama-project>'}. Tanpa spasi.`; };
  const d = h('dialog', { class: 'ic-dlg', 'aria-label': 'Proyek baru' }, h('form', { class: 'ic-new', onsubmit: async (e) => {
    e.preventDefault();
    try { const p = await newProject(name.value); if (p) { d.close(); openProject(p); } } catch (er) { toast(er.message); }
  } }, h('b', {}, 'Proyek baru'), name, hint, h('div', { class: 'row' }, h('button', { class: 'btn', type: 'button', onclick: () => d.close() }, 'Batal'), h('button', { class: 'btn p', type: 'submit' }, 'Buat'))));
  d.addEventListener('close', () => d.remove()); document.body.append(d); d.showModal();
}
async function newProject(name) {
  const body = { name: name.trim() };
  try { return await cp('/projects', 'POST', body); } catch (e) {
    if (!e.needConfirm) throw e;
    if (!(await ask(`Folder ${e.path} belum ada. Izinkan Incode membuat folder ini?`, { ok: 'Buat folder' }))) return null; // izin Menulis = Tanyakan
    return cp('/projects', 'POST', { ...body, confirm: true });
  }
}
async function delProject(p) {
  if (!(await ask(`Hapus proyek "${p.name}" dari daftar? Berkas di ${p.path} tidak dihapus.`, { ok: 'Hapus dari daftar' }))) return;
  await cp('/projects/' + p.id, 'DELETE').catch((e) => toast(e.message));
  for (const c of await api('/chats?project=' + p.id).catch(() => [])) { await api('/chats/' + c.id, 'DELETE').catch(() => {}); WLIVE.delete(c.id); }
  ls.set('pjChat-' + p.id, '');
  home();
}
async function backHome() {
  if (W.tabs.some(dirty) && !(await ask('Ada berkas yang belum disimpan. Pindah proyek tanpa menyimpan?', { ok: 'Pindah' }))) return;
  W.pj = null; home();
}
async function backProj() { // dari tombol back: entri riwayat sudah terpakai, pasang lagi bila pengguna membatalkan
  if (W.tabs.some(dirty) && !(await ask('Ada berkas yang belum disimpan. Pindah proyek tanpa menyimpan?', { ok: 'Pindah' }))) return void B.push('proj', backProj);
  W.pj = null; home();
}

// ---------- ruang kerja ----------
async function openProject(pj) {
  W.pj = pj; W.tabs = []; W.cur = ''; W.tree = []; W.open = new Set(); W.first = true; W.pane = mobile() ? 'ai' : 'files'; W.pv = 'index.html';
  ls.set('lastProject', pj.id);
  if (!B.has('incode')) B.push('incode', leaveCode);
  if (!B.has('proj')) B.push('proj', backProj);
  const cid = ls.get('pjChat-' + pj.id) || 'pj-' + pj.id;
  W.chat = await loadChat(cid);
  drawWork();
  await refresh();
  resumeAll(W.chat);
}
const loadChat = async (cid) => WLIVE.get(cid) || await api('/chats/' + cid).catch(() => ({ id: cid, title: '', created: Date.now(), updated: Date.now(), messages: [] }));
const ofPj = (c) => W.pj && (c.id === 'pj-' + W.pj.id || c.id.startsWith('pj-' + W.pj.id + '-')); // sesi milik proyek yang sedang dibuka
async function useChat(chat) { // ganti sesi: riwayat lain tampil, sesi yang sedang berjalan tetap berjalan di latar
  W.chat = chat; ls.set('pjChat-' + W.pj.id, chat.id);
  drawMsgs(); setBusyAI(); resumeAll(chat);
}
async function newSession() { // cabang baru = sesi kosong di proyek yang sama (berkas proyek tetap sama), supaya riwayat panjang tidak membebani
  if (W.chat.messages.length) await useChat({ id: `pj-${W.pj.id}-${uid()}`, title: '', created: Date.now(), updated: Date.now(), messages: [] });
  W.ref.in.focus();
}
async function sessDlg() {
  const pj = W.pj; let list = [];
  try { list = await api('/chats?project=' + pj.id); } catch (e) { return toast(e.message); }
  if (!list.some((c) => c.id === W.chat.id) && W.chat.messages.length) list.unshift({ id: W.chat.id, title: W.chat.title, updated: W.chat.updated });
  const d = h('dialog', { id: 'icsess', 'aria-label': 'Riwayat chat proyek' }), body = h('div', { class: 'db' });
  const draw = () => body.replaceChildren(...(list.length ? list.map((c) => h('div', { class: 'ic-sess' + (c.id === W.chat.id ? ' on' : '') },
    h('button', { type: 'button', class: 'ic-sessb', onclick: async () => { d.close(); if (c.id !== W.chat.id) await useChat(await loadChat(c.id)); } }, h('b', {}, c.title && c.title !== pj.name ? c.title : c.id === 'pj-' + pj.id ? 'Sesi utama' : 'Sesi'), h('small', { class: 'mute' }, new Date(c.updated).toLocaleString(), c.running ? ' · berjalan' : '')),
    iconBtn('trash', 'Hapus sesi', async () => {
      if (!(await ask('Hapus sesi ini? Berkas proyek tidak berubah.', { ok: 'Hapus' }))) return;
      const was = c.id === W.chat.id; if (was && wbusy(W.chat)) return toast('Hentikan AI dulu');
      await api('/chats/' + c.id, 'DELETE').catch(() => {}); WLIVE.delete(c.id); list = list.filter((x) => x.id !== c.id);
      if (was) await useChat(list[0] ? await loadChat(list[0].id) : { id: `pj-${pj.id}-${uid()}`, title: '', created: Date.now(), updated: Date.now(), messages: [] });
      draw();
    }))) : [h('p', { class: 'mute pad' }, 'Belum ada riwayat.')]));
  d.append(h('div', { class: 'dh' }, h('strong', {}, 'Riwayat chat'), h('span', { class: 'mute' }, pj.name), h('span', { class: 'grow' }), iconBtn('x', 'Tutup', () => d.close())), body,
    h('div', { class: 'row pad' }, h('button', { class: 'btn p', type: 'button', onclick: async () => { d.close(); await newSession(); } }, 'Sesi baru')));
  d.addEventListener('close', () => d.remove()); draw(); document.body.append(d); d.showModal();
}
function drawWork() {
  const pj = W.pj, R = W.ref = { files: h('aside', { class: 'ic-files' }), ed: h('section', { class: 'ic-ed' }), pv: h('section', { class: 'ic-pv' }), ai: h('section', { class: 'ic-ai' }) };
  const btn = (k, l, ic) => h('button', { type: 'button', 'data-k': k, onclick: () => { B.remove((b) => b.key === 'pane'); setPane(k); } }, ic && h('i', { html: svg(ic) }), h('span', {}, l));
  R.cs = h('div', { class: 'seg ic-cs' }, btn('files', 'Berkas'), btn('edit', 'Kode')); // desktop: ganti isi panel samping
  R.nav = h('nav', { class: 'ic-nav', 'aria-label': 'Panel' }, btn('files', 'Berkas', 'folder'), btn('edit', 'Kode', 'code'), btn('ai', 'AI', 'spark')); // ponsel: navigasi bawah
  R.pill = h('button', { type: 'button', class: 'pick ic-pill', title: 'Pilih model Incode', onclick: () => openSettings('incode') });
  R.saveAll = h('button', { type: 'button', class: 'btn sm p', onclick: () => saveAll().catch((e) => toast(e.message)) }, 'Simpan semua');
  $('#code').replaceChildren(head(pj.name, pj.path, R.cs, R.saveAll, iconBtn('note', 'Memory proyek', memDlg), iconBtn('edit', 'Instruksi khusus', () => insDlg(pj)), R.pill), h('div', { class: 'ic-body' }, R.ai, R.files, R.ed, R.pv), R.nav);
  setPane(W.pane); drawFiles(); drawEd(); drawPv(); drawAI(); updPill();
}
function memDlg() { // memory proyek: terpisah dari chat biasa; pilih hanya proyek ini atau ikut memory umum
  const pj = W.pj, M = pj.memory ||= { scope: 'project', items: [] }, gm = S.cfg.memory;
  const save = () => cp(`/projects/${pj.id}/memory`, 'PUT', M).then((r) => Object.assign(M, r)).catch((e) => toast(e.message));
  const d = h('dialog', { id: 'icmem', 'aria-label': 'Memory proyek' }), body = h('div', { class: 'db' });
  const draw = () => {
    const add = h('input', { placeholder: 'Tulis catatan untuk proyek ini, lalu Enter', 'aria-label': 'Catatan baru' });
    const put = () => { if (add.value.trim()) { M.items.push({ id: uid(), text: add.value.trim(), ts: Date.now() }); save(); draw(); } };
    add.onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); put(); } };
    body.replaceChildren(
      h('div', { class: 'seg', role: 'group', 'aria-label': 'Cakupan memory' }, [['project', 'Hanya proyek ini'], ['all', 'Proyek + memory umum']].map(([v, l]) => h('button', { type: 'button', class: M.scope === v ? 'on' : '', 'aria-pressed': String(M.scope === v), onclick: () => { M.scope = v; save(); draw(); } }, l))),
      h('p', { class: 'mute' }, gm.mode === 'off' ? 'Memory sedang Mati di Pengaturan > Memory, jadi AI tidak memakai catatan di sini.' : M.scope === 'all' ? `AI memakai catatan proyek ini dan ${gm.items.length} catatan memory umum.` : 'AI hanya memakai catatan proyek ini. Memory chat biasa tidak ikut.' + (gm.mode === 'auto' ? ' Mode Auto menambah catatan di sini setelah tiap balasan AI.' : '')),
      ...M.items.map((it, i) => h('div', { class: 'mem' }, h('input', { value: it.text, 'aria-label': 'Catatan ' + (i + 1), onchange: (e) => { it.text = e.target.value; save(); } }), iconBtn('trash', 'Hapus catatan', () => { M.items.splice(i, 1); save(); draw(); }))),
      h('div', { class: 'mem' }, add, h('button', { class: 'btn', type: 'button', onclick: put }, 'Tambah')));
  };
  d.append(h('div', { class: 'dh' }, h('strong', {}, 'Memory proyek'), h('span', { class: 'mute' }, pj.name), h('span', { class: 'grow' }), iconBtn('x', 'Tutup', () => d.close())), body);
  d.addEventListener('close', () => d.remove()); draw(); document.body.append(d); d.showModal();
}
function setPane(k) {
  W.pane = k; $('#code').dataset.pane = k;
  const R = W.ref, center = k === 'ai' ? 'files' : k;
  for (const b of R.nav?.children || []) b.classList.toggle('on', b.dataset.k === (k === 'preview' ? 'edit' : k));
  for (const b of R.cs?.children || []) b.classList.toggle('on', b.dataset.k === (center === 'preview' ? 'edit' : center));
  if (k === 'preview') reloadPv();
}
// ---- pratinjau (iframe tersandbox; disajikan server dengan CSP sandbox) ----
const pvUrl = () => `/api/code/preview/${W.pj.id}/${W.pv.split('/').map(encodeURIComponent).join('/')}`;
function drawPv() {
  const R = W.ref, v = R.pv; if (!v) return;
  R.pvIn = h('input', { value: W.pv, 'aria-label': 'Berkas pratinjau', spellcheck: 'false', autocapitalize: 'off', class: 'ic-pvin' });
  R.pvIn.onchange = () => { W.pv = R.pvIn.value.trim().replace(/^\/+/, '') || 'index.html'; R.pvIn.value = W.pv; reloadPv(true); };
  R.pvOpen = h('a', { class: 'icon', target: '_blank', rel: 'noopener', 'aria-label': 'Buka di tab baru', title: 'Buka di tab baru', html: svg('next') });
  R.frame = h('iframe', { class: 'ic-frame', title: 'Pratinjau proyek', sandbox: 'allow-scripts allow-forms allow-modals allow-popups' });
  v.replaceChildren(h('div', { class: 'ic-fh' }, iconBtn('code', 'Kembali ke kode', () => setPane('edit')), h('b', {}, 'Pratinjau'), R.pvIn, iconBtn('refresh', 'Muat ulang pratinjau', () => reloadPv(true)), R.pvOpen), R.frame);
}
async function runExt() { // Run: simpan lalu buka halaman proyek di tab browser perangkat (CSP sandbox dari server tetap berlaku)
  try { await saveAll(); } catch (e) { return toast('Gagal menyimpan: ' + e.message); }
  if (/\.html?$/i.test(W.cur || '')) W.pv = W.cur;
  const w = window.open(pvUrl() + '?t=' + Date.now(), '_blank');
  if (w) w.opener = null; else toast('Browser memblokir tab baru. Izinkan pop-up untuk halaman ini.');
}
function reloadPv(force) { // hanya memuat saat terlihat; menyimpan atau perubahan AI memuat ulang otomatis
  const R = W.ref; if (!R.frame || !W.pj || (!force && W.pane !== 'preview')) return;
  R.pvOpen.href = pvUrl(); R.frame.src = pvUrl() + '?t=' + Date.now();
}
function updPill() {
  const R = W.ref; if (!R.pill) return;
  const ms = S.cfg.settings.incode.models.filter((m) => provOf(m.provider) && m.model);
  R.pill.replaceChildren(h('i', { html: svg('code') }), h('span', { class: 'pl' }, ms.length ? ms.map((m) => m.model).join(' → ') : 'Pilih model'));
  R.saveAll.hidden = !W.tabs.some(dirty);
}

// ---- pohon berkas ----
const allDirs = (t, pre = '') => t.flatMap((n) => (n.dir ? [pre + n.name, ...allDirs(n.kids, pre + n.name + '/')] : []));
const count = (t) => t.reduce((n, x) => n + 1 + (x.kids ? count(x.kids) : 0), 0);
async function refresh() {
  const pj = W.pj; if (!pj) return;
  try { const r = await cp(`/projects/${pj.id}/tree`); if (W.pj !== pj) return; W.tree = r.tree; } catch (e) { return toast(e.message); }
  if (W.first) { W.first = false; if (count(W.tree) <= 40) W.open = new Set(allDirs(W.tree)); }
  let gone = false;
  for (const t of W.tabs.slice()) { // berkas yang dibuka mungkin diubah AI di disk
    if (t.binary || t.big) continue;
    try {
      const r = await cp(pf(t.path)); if (W.pj !== pj) return;
      if (r.mtime === t.mtime) continue;
      if (dirty(t)) t.conflict = true;
      else { t.text = t.orig = r.content; t.mtime = r.mtime; t.conflict = false; if (W.cur === t.path && W.ref.ta) W.ref.ta.value = r.content; }
    } catch { if (dirty(t)) t.gone = true; else { W.tabs = W.tabs.filter((x) => x !== t); gone ||= W.cur === t.path; } }
  }
  if (gone) W.cur = W.tabs.at(-1)?.path || '';
  drawFiles(); gone ? drawEd() : drawBits(); reloadPv();
}
function drawFiles() {
  const f = W.ref.files; if (!f) return;
  f.replaceChildren(h('div', { class: 'ic-fh' }, h('b', {}, 'Berkas'), h('span', { class: 'grow' }), iconBtn('file', 'Berkas baru', newFile), iconBtn('folder', 'Folder baru', newDir), iconBtn('refresh', 'Segarkan', refresh)),
    h('div', { class: 'ic-tree', role: 'tree' }, W.tree.length ? nodes(W.tree, '') : h('p', { class: 'mute pad' }, 'Folder proyek masih kosong. Buat berkas sendiri, atau minta AI di panel AI.')));
}
function nodes(list, pre) {
  return list.map((n) => {
    const p = pre + n.name;
    if (n.dir) {
      const open = W.open.has(p);
      return h('div', { class: 'ic-n' }, h('div', { class: 'ic-row' }, h('button', { type: 'button', class: 'ic-nm', onclick: () => { open ? W.open.delete(p) : W.open.add(p); drawFiles(); } }, h('i', { html: svg(open ? 'chev' : 'next') }), h('i', { html: svg('folder') }), n.name), iconBtn('trash', 'Hapus folder', () => del(p, true))),
        open && h('div', { class: 'ic-kids' }, nodes(n.kids, p + '/')));
    }
    const t = W.tabs.find((x) => x.path === p);
    return h('div', { class: 'ic-row' + (W.cur === p ? ' on' : '') }, h('button', { type: 'button', class: 'ic-nm', onclick: () => openFile(p) }, h('i', { html: svg('file') }), n.name, t && dirty(t) && h('i', { class: 'dot', title: 'Belum disimpan' })), iconBtn('trash', 'Hapus berkas', () => del(p, false)));
  });
}
async function newFile() {
  const v = (await ask('Nama berkas baru (boleh dengan folder, mis. src/app.js)', { input: '', ok: 'Buat' }))?.trim().replace(/^\/+/, '');
  if (!v) return;
  try { await cp(`/projects/${W.pj.id}/file`, 'PUT', { path: v, content: '' }); await refresh(); openFile(v); } catch (e) { toast(e.message); }
}
async function newDir() {
  const v = (await ask('Nama folder baru', { input: '', ok: 'Buat' }))?.trim().replace(/^\/+/, '');
  if (!v) return;
  try { await cp(`/projects/${W.pj.id}/mkdir`, 'POST', { path: v }); W.open.add(v); await refresh(); } catch (e) { toast(e.message); }
}
async function del(p, isDir) {
  if (!(await ask(`Hapus ${isDir ? 'folder' : 'berkas'} ${p}${isDir ? ' beserta isinya' : ''}? Tindakan ini tidak bisa dibatalkan.`, { ok: 'Hapus' }))) return;
  try { await cp(pf(p), 'DELETE'); } catch (e) { return toast(e.message); }
  W.tabs = W.tabs.filter((t) => t.path !== p && !t.path.startsWith(p + '/'));
  if (!W.tabs.some((t) => t.path === W.cur)) W.cur = W.tabs.at(-1)?.path || '';
  await refresh(); drawEd();
}

// ---- editor ----
async function openFile(p, quiet) {
  let t = W.tabs.find((x) => x.path === p);
  if (!t) {
    try {
      const r = await cp(pf(p));
      t = { path: p, text: r.content ?? '', orig: r.content ?? '', mtime: r.mtime, binary: r.binary, big: r.tooBig, size: r.size };
    } catch (e) { return toast(e.message); }
    W.tabs.push(t);
  }
  if (!quiet && mobile() && W.pane === 'files' && !B.has('pane')) B.push('pane', () => setPane('files'));
  W.cur = p; if (!quiet) setPane('edit'); drawFiles(); drawEd();
}
function closeTab(t) {
  const go = () => { W.tabs = W.tabs.filter((x) => x !== t); if (W.cur === t.path) W.cur = W.tabs.at(-1)?.path || ''; drawFiles(); drawEd(); };
  if (!dirty(t)) return go();
  ask(`${base(t.path)} punya perubahan yang belum disimpan. Tutup tanpa menyimpan?`, { ok: 'Tutup tanpa simpan' }).then((y) => y && go());
}
async function saveTab(t) {
  // AI sudah mengubah berkas ini di disk sementara versi di editor juga berubah: menyimpan diam-diam akan menghapus hasil kerja AI.
  if (t.conflict && !(await ask(`${base(t.path)} diubah AI di disk sejak kamu mengeditnya. Timpa hasil AI dengan versi di editor?`, { ok: 'Timpa hasil AI' }))) throw new Error('Simpan dibatalkan (berkas diubah AI di disk)');
  const r = await cp(`/projects/${W.pj.id}/file`, 'PUT', { path: t.path, content: t.text });
  t.orig = t.text; t.mtime = r.mtime; t.conflict = false; t.gone = false;
  drawBits(); drawFiles(); reloadPv();
}
const saveAll = async () => { const l = W.tabs.filter(dirty); for (const t of l) await saveTab(t); if (l.length) toast(`Tersimpan: ${l.length} berkas. AI akan tahu perubahannya di prompt berikutnya.`); };
function drawBits() { // tab dan bilah atas editor; tidak menyentuh textarea supaya kursor tidak hilang saat mengetik
  const R = W.ref; if (!R.strip) return updPill();
  const t = W.tabs.find((x) => x.path === W.cur);
  R.strip.replaceChildren(...W.tabs.map((x) => h('div', { class: 'ic-tab' + (x.path === W.cur ? ' on' : '') }, h('button', { type: 'button', onclick: () => { W.cur = x.path; drawFiles(); drawEd(); } }, base(x.path), dirty(x) && h('i', { class: 'dot', title: 'Belum disimpan' })),
    h('button', { type: 'button', class: 'x', 'aria-label': 'Tutup ' + base(x.path), html: svg('x'), onclick: () => closeTab(x) }))));
  R.bar.replaceChildren(...(t ? [h('code', { class: 'ic-path' }, t.path),
    t.conflict && h('span', { class: 'ic-warn' }, 'AI mengubah berkas ini di disk. ', h('button', { type: 'button', class: 'lnk', onclick: async () => { const r = await cp(pf(t.path)).catch((e) => toast(e.message)); if (r) { t.text = t.orig = r.content; t.mtime = r.mtime; t.conflict = false; R.ta.value = t.text; R.color(); drawBits(); drawFiles(); } } }, 'Muat dari disk')),
    t.gone && h('span', { class: 'ic-warn' }, 'Berkas ini dihapus di disk. Simpan untuk membuatnya lagi.'),
    h('span', { class: 'grow' }), !t.binary && !t.big && h('button', { type: 'button', class: 'btn sm' + (dirty(t) ? ' p' : ''), disabled: !dirty(t), onclick: () => saveTab(t).catch((e) => toast(e.message)) }, h('i', { html: svg('save') }), 'Simpan')] : []).filter(Boolean));
  updPill();
}
const langFile = (path) => { const b = path.split('/').pop().toLowerCase(); return b.includes('.') ? b.split('.').pop() : b; }; // ekstensi (atau nama berkas seperti Dockerfile) -> bahasa lewat langOf
function drawEd() {
  const R = W.ref, e = R.ed; if (!e) return;
  const t = W.tabs.find((x) => x.path === W.cur);
  R.strip = h('div', { class: 'ic-tabs' }); R.bar = h('div', { class: 'ic-bar' });
  R.top = h('div', { class: 'ic-top' }, R.strip, iconBtn('play', 'Jalankan: buka di browser', runExt, 'ic-run'));
  let body;
  if (!t) body = h('div', { class: 'ic-none' }, h('p', {}, 'Belum ada berkas yang dibuka.'), h('p', { class: 'mute' }, 'Pilih berkas di daftar untuk membaca, mengedit, dan menyimpan. AI baru melihat perubahanmu setelah kamu menyimpan.'));
  else if (t.binary || t.big) body = h('div', { class: 'ic-none' }, h('p', { class: 'mute' }, t.binary ? 'Berkas biner tidak bisa diedit di sini.' : `Berkas terlalu besar untuk editor (${(t.size / 1e6).toFixed(1)} MB, batas 1 MB).`));
  else {
    const ta = R.ta = h('textarea', { class: 'ic-ta', wrap: 'off', spellcheck: 'false', autocapitalize: 'off', autocomplete: 'off', 'aria-label': 'Isi ' + t.path });
    const code = h('code'), pre = h('pre', { class: 'ic-hl', 'aria-hidden': 'true' }, code), lang = langFile(t.path); let q = 0;
    const color = R.color = () => { q = 0; code.innerHTML = (t.text.length > 2e5 ? esc(t.text) : hl(t.text, lang)) + '\n'; }; // shortcut: berkas > 200 KB tanpa warna agar mengetik tidak berat, naikkan bila perlu
    body = h('div', { class: 'ic-codewrap' }, pre, ta);
    ta.value = t.text; color();
    ta.onscroll = () => { pre.scrollTop = ta.scrollTop; pre.scrollLeft = ta.scrollLeft; };
    ta.oninput = () => { const was = dirty(t); t.text = ta.value; q ||= requestAnimationFrame(color); if (was !== dirty(t)) { drawBits(); drawFiles(); } };
    ta.onkeydown = (ev) => {
      if ((ev.ctrlKey || ev.metaKey) && ev.key === 's') { ev.preventDefault(); if (dirty(t)) saveTab(t).catch((er) => toast(er.message)); }
      else if (ev.key === 'Tab' && !ev.shiftKey) { ev.preventDefault(); const { selectionStart: a, selectionEnd: b } = ta; ta.setRangeText('  ', a, b, 'end'); ta.oninput(); }
    };
  }
  e.replaceChildren(R.top, R.bar, body);
  drawBits();
}
addEventListener('beforeunload', (ev) => { if (W.tabs.some(dirty)) { ev.preventDefault(); ev.returnValue = ''; } });

// ---------- panel AI ----------
const wbusy = (c) => c.messages.some((m) => m.streaming);
function wMsgEl(m) {
  const user = m.role === 'user', el = h('div', { class: 'msg ' + (user ? 'user' : 'ai') });
  el.innerHTML = user ? '<div class="body"></div>' : '<div class="meta"></div><details class="proc"><summary></summary><div class="pbody"><ul class="steps"></ul><div class="md pthink"></div><div class="md live"></div></div></details><div class="tl" hidden></div><div class="md ans"></div><div class="imgs"></div><div class="err"></div>';
  if (!user) $('.proc', el).addEventListener('toggle', () => paint(m, el));
  paint(m, el);
  if (!m.streaming) addActs(m, el);
  return el;
}
function addActs(m, el) { // tombol muncul setelah AI selesai: pesan pengguna = Salin + Ubah; jawaban AI = Salin + Ulangi
  if (el.querySelector('.acts')) return;
  const user = m.role === 'user', txt = () => (user ? m.content : split(m)[1]);
  el.append(h('div', { class: 'acts' }, iconBtn('copy', 'Salin', () => copy(txt())),
    user ? iconBtn('edit', 'Ubah prompt', () => editAI(m)) : iconBtn('refresh', 'Proses ulang', () => regenAI(m)),
    !user && iconBtn('volume', 'Bacakan', () => speak(split(m)[1])),
    !user && iconBtn('flag', 'Laporkan respons', () => reportDlg(W.chat, m))));
}
function editAI(m) { // prompt kembali ke kotak perintah untuk diubah; pesan ini dan sesudahnya dihapus
  const chat = W.chat; if (wbusy(chat)) return;
  W.ref.in.value = m.content; W.ref.in.oninput(); W.files = [...(m.files || [])]; wchips();
  chat.messages.length = chat.messages.indexOf(m);
  drawMsgs(); wsave(chat); W.ref.in.focus();
}
function regenAI(m) {
  const chat = W.chat; if (wbusy(chat)) return;
  chat.messages.length = chat.messages.indexOf(m);
  drawMsgs();
  if (chat.messages.at(-1)?.role === 'user') sendAI(true);
}
function drawAI() {
  const R = W.ref, a = R.ai; if (!a) return;
  R.msgs = h('div', { class: 'col ic-msgs' }); R.scroll = h('div', { class: 'ic-scroll' }, R.msgs);
  R.empty = h('div', { class: 'ic-none' }, h('p', {}, 'Minta AI mengerjakan proyek ini.'), h('p', { class: 'mute' }, 'Contoh: "buat halaman login dengan HTML dan CSS", "perbaiki error di app.js", atau "cek paket apa saja yang terpasang". Berkas yang AI buat langsung muncul di daftar berkas.'));
  R.in = h('textarea', { rows: '1', placeholder: 'Perintahkan AI untuk proyek ini', 'aria-label': 'Perintah untuk AI', class: 'ic-in' });
  R.send = h('button', { type: 'submit', class: 'send', 'aria-label': 'Kirim' });
  R.in.oninput = () => { R.in.style.height = 'auto'; R.in.style.height = Math.min(R.in.scrollHeight, 160) + 'px'; };
  R.chips = h('div', { class: 'ic-chips' }); R.file = h('input', { type: 'file', multiple: true, hidden: true, onchange: (e) => { codeFiles([...e.target.files]); e.target.value = ''; } });
  R.in.onpaste = (ev) => { if (ev.clipboardData.files.length) { ev.preventDefault(); codeFiles([...ev.clipboardData.files]); } };
  R.in.onkeydown = (ev) => { if (ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing && matchMedia('(pointer: fine)').matches) { ev.preventDefault(); wbusy(W.chat) || sendAI(); } };
  const form = h('form', { class: 'ic-form', autocomplete: 'off', onsubmit: (ev) => { ev.preventDefault(); wbusy(W.chat) ? stopAI() : sendAI(); } }, R.chips, h('div', { class: 'box' }, R.in, h('div', { class: 'ic-fb' }, h('span', { class: 'mute ic-hint' }, 'Enter kirim · Shift+Enter baris baru'), R.file, iconBtn('clip', 'Lampirkan gambar atau berkas', () => R.file.click()), iconBtn('mic', 'Bicara (suara ke teks)', (e) => mic(R.in, e.currentTarget), 'ic-mic'), R.send)));
  a.replaceChildren(h('div', { class: 'ic-fh' }, h('b', {}, 'AI'), h('span', { class: 'grow' }), iconBtn('hist', 'Riwayat chat proyek', sessDlg), iconBtn('plus', 'Sesi baru (cabang)', newSession)), R.scroll, form);
  drawMsgs(); setBusyAI(); wchips();
}
function drawMsgs() {
  const R = W.ref, ms = W.chat.messages;
  R.msgs.replaceChildren(...ms.map(wMsgEl)); R.empty.hidden = !!ms.length;
  pinned(R.scroll).on = true; R.scroll.prepend(R.empty); R.scroll.scrollTop = R.scroll.scrollHeight; requestAnimationFrame(() => { R.scroll.scrollTop = R.scroll.scrollHeight; }); // dua kali: tinggi pesan di luar layar masih perkiraan
}
function setBusyAI() {
  const R = W.ref, b = wbusy(W.chat);
  if (!R.send) return;
  R.send.innerHTML = svg(b ? 'stop' : 'send'); R.send.setAttribute('aria-label', b ? 'Hentikan' : 'Kirim');
}
function saveChoice(tabs) { // berkas belum disimpan: tawarkan simpan supaya AI tahu proyek yang sebenarnya
  return new Promise((res) => {
    const d = $('#dlg');
    const f = h('form', { method: 'dialog' }, h('p', {}, `Ada ${tabs.length} berkas yang belum disimpan: ${tabs.map((t) => t.path).join(', ')}. AI hanya melihat versi yang sudah tersimpan. Simpan dulu supaya AI tahu perubahanmu?`),
      h('div', { class: 'actions' }, h('button', { class: 'btn p', value: 'save' }, 'Simpan lalu kirim'), h('button', { class: 'btn', value: 'skip' }, 'Kirim tanpa simpan'), h('button', { class: 'btn', value: 'cancel', formnovalidate: true }, 'Batal')));
    d.replaceChildren(f); d.returnValue = '';
    d.onclose = () => res(d.returnValue || 'cancel');
    d.showModal();
  });
}
const codeFiles = (l) => addFiles(l, W.files, wchips);
function wchips() {
  W.ref.chips?.replaceChildren(...W.files.map((f, i) => h('span', { class: 'chip' }, f.mime.startsWith('image/') ? h('img', { src: dataUrl(f), alt: '' }) : h('span', { html: svg('clip') }), f.name,
    h('button', { type: 'button', 'aria-label': 'Buang ' + f.name, html: svg('x'), onclick: () => { W.files.splice(i, 1); wchips(); } }))));
}
const wbody = (m) => { // teks dilampirkan di dalam pesan; gambar/PDF/audio dikirim sebagai berkas biner untuk model yang mendukung
  const txt = (m.files || []).filter((f) => f.text != null).map((f) => `\n\n<berkas nama="${f.name}">\n${f.text}\n</berkas>`).join(''), fs = (m.files || []).filter((f) => f.data).map(({ name, mime, data }) => ({ name, mime, data }));
  return { role: 'user', content: m.content + txt, ...(fs.length && { files: fs }) };
};
const lacks = (m, fs) => { // kemampuan yang belum terbukti dimiliki model (hasil Scan; belum discan = belum terbukti)
  const d = fs.filter((f) => f.data), img = d.some((f) => f.mime.startsWith('image/')), doc = d.some((f) => !f.mime.startsWith('image/'));
  return [img && !canSee(m) && 'gambar', doc && !has(m, 'file') && 'dokumen'].filter(Boolean);
};
async function sendAI(regen) { // regen: ulangi prompt terakhir yang sudah ada di riwayat
  const R = W.ref, chat = W.chat, st = S.cfg.settings, text = regen ? chat.messages.at(-1).content : R.in.value.trim(), files = regen ? chat.messages.at(-1).files || [] : [...W.files];
  if ((!text && !files.length) || wbusy(chat) || S.rec) return;
  const first = st.incode.models.find((m) => provOf(m.provider) && m.model);
  if (!first) { toast('Pilih 1 sampai 3 model untuk Incode dulu.'); return openSettings('incode'); }
  const fm = provOf(first.provider).models?.find((m) => m.id === first.model) || { id: first.model }, lack = st.incode.vision?.some((v) => v.provider && v.model && provOf(v.provider)) ? [] : lacks(fm, files); // ada Vision: lampiran dibaca olehnya, Pekerja tidak perlu bisa melihat gambar // model yang diketik sendiri (tidak ada di daftar) dianggap belum discan
  if (lack.length && !(await ask(`${first.model} ${fm.scan ? 'tidak' : 'belum terbukti'} bisa membaca ${lack.join(' dan ')}. Scan model di Pengaturan > Provider untuk memastikan. Tetap kirim?`, { ok: 'Tetap kirim' }))) return;
  const dt = W.tabs.filter(dirty);
  let unsaved = [];
  if (dt.length) {
    const c = await saveChoice(dt);
    if (c === 'cancel') return;
    if (c === 'save') { try { for (const t of dt) await saveTab(t); } catch (e) { return toast('Gagal menyimpan: ' + e.message); } } else unsaved = dt.map((t) => t.path);
  }
  const u = regen ? null : { id: uid(), role: 'user', content: text, ts: Date.now(), ...(files.length && { files }) };
  const a = { id: uid(), role: 'assistant', content: '', ts: Date.now(), streaming: true, provider: first.provider, model: first.model };
  const msgs = (regen ? chat.messages.slice(0, -1) : chat.messages).filter((m) => !m.error && !m.streaming && (m.role === 'user' ? m.content : split(m)[1])).map((m) => ({ role: m.role, content: m.role === 'user' ? m.content : split(m)[1] })).slice(-20);
  while (msgs.length && msgs[0].role !== 'user') msgs.shift();
  msgs.push(wbody(regen ? chat.messages.at(-1) : u)); // berkas hanya menyertai pesan terakhir; riwayat lama hanya teks agar hemat token
  chat.messages.push(...(regen ? [a] : [u, a]));
  if (!regen) { R.in.value = ''; R.in.style.height = 'auto'; W.files = []; wchips(); }
  drawMsgs(); setBusyAI(); if (mobile()) setPane('ai');
  await wsave(chat); // server mengisi hasil ke pesan ini di berkas chat, jadi harus tersimpan sebelum proses mulai
  await wfollow(chat, a, { job: a.id, chatId: chat.id, agent: true, project: W.pj.id, unsaved, system: '', messages: msgs, stream: true, params: { temperature: st.temperature, topP: st.topP, maxTokens: st.maxTokens } });
}
async function wsave(chat) {
  if (!chat.messages.length) return api('/chats/' + chat.id, 'DELETE').catch(() => {}); // riwayat dikosongkan (mis. prompt diubah)
  chat.updated = Date.now(); chat.title ||= (chat.messages.find((m) => m.role === 'user')?.content || W.pj?.name || 'Incode').replace(/\s+/g, ' ').trim().slice(0, 48);
  try { await api('/chats/' + chat.id, 'PUT', chat); } catch (e) { toast('Gagal menyimpan percakapan: ' + e.message); }
}
function stopAI() {
  const a = W.chat.messages.find((m) => m.streaming); if (!a) return;
  a.stopped = true;
  fetch(`/api/jobs/${a.id}/stop`, { method: 'POST' }).catch(() => {}).finally(() => WCTRL.get(a.id)?.abort());
}
let rt;
const later = () => { clearTimeout(rt); rt = setTimeout(refresh, 700); }; // AI baru mengubah berkas: segarkan pohon dan berkas yang terbuka
async function wfollow(chat, a, body) {
  const elOf = () => W.chat === chat && W.ref.msgs?.children[chat.messages.indexOf(a)];
  const ctrl = new AbortController(); WCTRL.set(a.id, ctrl); WLIVE.set(chat.id, chat);
  let raf = 0;
  const draw = () => { raf = 0; const el = elOf(); if (!el) return; const s = W.ref.scroll, stick = pinned(s).on; paint(a, el); if (stick) s.scrollTop = s.scrollHeight; };
  const tick = setInterval(() => { if (!raf) raf = requestAnimationFrame(draw); }, 1000);
  try {
    await chatCall(body, (e) => { fold(a, e); if (e.t === 'tool' && e.v.status === 'ask' && mobile() && W.pane !== 'ai') toast('AI menunggu izinmu. Buka tab AI lalu tekan Izinkan atau Tolak.'); if (e.t === 'tool' && e.v.status === 'ok' && /write_file|edit_file|run_command/.test(e.v.name)) { later(); if (/write_file|edit_file/.test(e.v.name) && e.v.args?.path) a.lastFile = e.v.args.path; } if (!raf) raf = requestAnimationFrame(draw); }, ctrl.signal);
  } catch (e) { if (e.name === 'AbortError') a.stopped = true; else { a.error = e.message; a.lost = !!e.lost; } }
  cancelAnimationFrame(raf); clearInterval(tick); WCTRL.delete(a.id);
  a.streaming = false; a.ms ??= Date.now() - a.ts;
  if (!wbusy(chat)) WLIVE.delete(chat.id);
  const el = elOf(); if (el) { paint(a, el); addActs(a, el); }
  if (W.chat === chat) setBusyAI();
  if (!a.lost) wsave(chat);
  const pj = W.pj, u = chat.messages[chat.messages.indexOf(a) - 1];
  if (pj && ofPj(chat) && !a.error && !a.stopped && u?.role === 'user') autoMemory(u, a, { store: pj.memory ||= { scope: 'project', items: [] }, extra: pj.memory.scope === 'all' ? S.cfg.memory.items : [], fb: a, save: () => cp(`/projects/${pj.id}/memory`, 'PUT', pj.memory).catch((e) => toast(e.message)) });
  if (W.pj && ofPj(chat)) {
    await refresh();
    const f = a.lastFile?.replace(W.pj.path + '/', ''); // berkas terakhir yang ditulis AI dibuka di tab Kode, tanpa memindahkan layar
    if (f && !/^[/~]/.test(f) && !W.tabs.some((t) => t.path === f)) openFile(f, true);
  }
}
function resumeAll(chat) { // pesan yang masih "menulis" (halaman dimuat ulang): sambung ke prosesnya di server
  for (const a of chat.messages) {
    if (!a.streaming || WCTRL.has(a.id)) continue;
    for (const k of ['content', 'think', 'files', 'usage', 'error', 'tk', 'tx', 'ms', 'steps', 'report', 'raw']) delete a[k];
    wfollow(chat, a, { job: a.id, attach: true });
  }
}
$('#settings').addEventListener('close', updPill);
window.openCode = openCode; window.closeCode = closeCode;
})();
