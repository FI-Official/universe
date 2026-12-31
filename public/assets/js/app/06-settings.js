// ---------- pengaturan ----------
// Penjelasan panjang disembunyikan di balik tombol (i) supaya halaman tidak penuh teks. Peringatan tetap tampil.
const tip = (text) => {
  const p = h('p', { class: 'tip', hidden: true }, text);
  return [h('button', { type: 'button', class: 'tipb', title: 'Penjelasan', 'aria-label': 'Penjelasan', 'aria-expanded': 'false', html: svg('info'), onclick: (e) => { p.hidden = !p.hidden; e.currentTarget.setAttribute('aria-expanded', String(!p.hidden)); } }), p];
};
const long = (t) => typeof t === 'string' && t.length > 44;
const field = (label, input, hint) => h('div', { class: 'f' }, h('label', {}, h('span', {}, label), input, hint && !long(hint) && h('small', {}, hint)), long(hint) && tip(hint));
const bind = (obj, key, attrs = {}, after) => h(attrs.tag || 'input', { ...attrs, value: obj[key] ?? '', onchange: (e) => { obj[key] = e.target.value; saveCfg(); after?.(); } });
const check = (obj, key, label, hint) => {
  const el = h('label', { class: 'chk' }, h('input', { type: 'checkbox', checked: !!obj[key], onchange: (e) => { obj[key] = e.target.checked; saveCfg(); } }), h('span', {}, label, hint && !long(hint) && h('small', {}, hint)));
  return long(hint) ? h('div', { class: 'tiprow' }, el, tip(hint)) : el;
};
// Kartu satu kelompok isian: judul, penjelasan opsional, lalu isinya.
const card = (title, help, ...kids) => h('section', { class: 'sec' }, h('h3', {}, title), help && tip(help), ...kids);
// Kartu yang bisa dilipat. Yang sedang terbuka diingat supaya tidak menutup saat halaman digambar ulang.
const FOLDS = new Set();
const foldCard = (id, title, sub, help, ...kids) => h('details', { class: 'psec cn fold', open: FOLDS.has(id), ontoggle: (e) => FOLDS[e.target.open ? 'add' : 'delete'](id) },
  h('summary', {}, h('span', {}, title, sub && h('small', {}, sub))), h('div', { class: 'fold-body' }, help && h('div', { class: 'fold-help' }, h('span', {}, 'Penjelasan'), tip(help)), ...kids));
const about = (text) => h('details', { class: 'about' }, h('summary', {}, h('i', { html: svg('info') }), 'Tentang halaman ini'), h('p', {}, text));
const redraw = () => drawSettings();
const nav = (page, byBack) => {
  if (!byBack && page !== S.nav) { // maju = lapisan baru; kembali ke halaman sebelumnya = buang lapisan teratas
    const t = backs.at(-1), prev = S.nav;
    if (t?.key === 'nav' && t.prev === page) B.drop((b) => b === t); else B.push('nav', () => nav(prev, true)).prev = prev;
  }
  devEv('settings', { page });
  S.nav = page; drawSettings(); const b = $('#tabbody'); b.classList.remove('pgin'); void b.offsetWidth; b.classList.add('pgin'); setTimeout(() => b.classList.remove('pgin'), 500); };
const row = (ic, t, sub, on) => h('button', { type: 'button', class: 'srow', onclick: on }, h('span', { class: 'ic' }, ic), h('span', { class: 'tx' }, h('b', {}, t), sub && h('small', {}, sub)), h('i', { class: 'nx', html: svg('next') }));
const ico = (n) => h('i', { html: svg(n) });
const MODES = [['off', 'Mati', 'Memory tidak dipakai.'], ['manual', 'Manual', 'Hanya catatan di bawah, yang Anda tulis sendiri, yang dikirim ke AI.'], ['auto', 'Auto', 'AI mencatat fakta baru tentang Anda dan menghapus catatan yang sudah usang. Memakai 1 panggilan API tambahan per balasan (dilewati untuk pesan sangat pendek). Catatan tetap bisa Anda edit dan hapus. Memory Incode diatur per proyek, lewat ikon catatan di ruang kerja Incode.']];

function pageMenu() {
  const m = S.cfg.memory, group = (...rows) => h('div', { class: 'grp' }, rows);
  return [
    group(
      row(ico('palette'), 'Tampilan', 'Warna, ukuran teks, animasi', () => nav('ui')),
      row(ico('db'), 'Data', 'Riwayat dan cadangan', () => nav('data')),
      row(ico('bug'), 'Developer', 'Log, laporan, dan data untuk pengembangan', () => nav('dev'))),
    group(
      row(ico('server'), 'Provider', `${S.cfg.providers.length} terhubung`, () => nav('providers')),
      row(ico('cpu'), 'Model lokal', 'Jalankan model di HP, tanpa internet', () => { LOC.d = null; nav('local'); }),
      row(ico('gear'), 'Parameter', 'Temperature, token, streaming', () => nav('params'))),
    group(
      row(ico('user'), 'Kepribadian', `${S.cfg.personas.length} tersedia`, () => nav('personas')),
      row(ico('note'), 'Memory', `${MODES.find((x) => x[0] === m.mode)[1]} · ${m.items.length} catatan`, () => nav('memory')),
      row(ico('globe'), 'Pencarian web', SEARCH[S.cfg.search.provider][0], () => nav('search'))),
    group(
      row(ico('voice'), 'Obrolan suara', 'Model suara, teks, dan pembaca', () => nav('voice')),
      row(ico('volume'), 'Media', 'Gambar, suara ke teks, teks ke suara', () => nav('media'))),
    group(
      row(ico('code'), 'Incode', `${S.cfg.settings.incode.models.filter((x) => x.provider && x.model).length} model · terminal: ${PERM.find((x) => x[0] === S.cfg.settings.incode.perms.exec)[1]}`, () => nav('incode')),
      row(ico('folder'), 'File', 'Kelola dan lihat file di HP', () => { FM.data = null; FM.err = ''; FM.pick = null; FM.q = ''; PAGES.files[2] = ''; nav('files'); }),
      row(ico('wrench'), 'Tools Termux', 'Paket dan program terpasang', () => nav('tools'))),
    group(row(ico('info'), 'Tentang', 'Versi, pengembang, dan lisensi', () => nav('about')))];
}
const REPO = 'https://github.com/FI-Official';
function pageAbout() {
  const p = (t) => h('p', { class: 'mute' }, t);
  const link = (label, href) => h('a', { class: 'btn wide', href, target: '_blank', rel: 'noopener noreferrer' }, label);
  const ver = h('p', { class: 'mute raw' });
  api('/boot').then((b) => { ver.textContent = b.version; }).catch(() => {});
  return [
    card('Universe AI', null, ver, p('Ruang kerja AI lokal untuk Termux di Android. Berjalan di HP Anda, dibuka lewat browser.')),
    card('Fitur', null, h('ul', { class: 'mute ablist' }, ['Chat dengan banyak provider AI', 'Incode: agen coding di Termux', 'Model lokal dan suara di HP', 'Obrolan suara', 'Scan kemampuan model dan pantau kuota', 'Memory, kepribadian, dan pencarian web', 'File manajer, backup, dan pulihkan data'].map((t) => h('li', {}, t)))),
    card('Privasi', null, p('Chat, API key, dan pengaturan disimpan di perangkat ini. Pesan dan lampiran dikirim ke provider AI atau mesin pencari yang Anda pilih.')),
    card('Pengembang', null, h('p', { class: 'raw' }, 'FI-Official'), link('Buka GitHub', REPO)),
    card('Komponen pihak ketiga', null, h('ul', { class: 'mute ablist raw' }, ['marked (MIT)', 'llama.cpp (MIT)', 'sherpa-onnx (Apache-2.0)', 'Cactus (Apache-2.0)'].map((t) => h('li', {}, t)))),
    card('Lisensi', null, p('Hak cipta (c) 2026 FI-Official. Seluruh hak dilindungi. Bukan open source. Nama dan logo provider AI milik pemiliknya masing-masing.'))];
}
function pageProviders() {
  const ps = S.cfg.providers;
  if (!QUO.d && !QUO.busy) quotaLoad();
  const qp = (p) => { const q = QUO.d?.providers.find((x) => x.id === p.id); return q?.meters.length ? ` · kuota ${Math.round(q.maxPct)}%` : ''; };
  return [ps.length ? h('div', { class: 'grp' }, ps.map((p) => row(badge(family(p)), p.name || p.id, `${(p.models || []).filter((m) => !gone(m)).length} model · ${(p.models || []).filter((m) => m.scan && !gone(m)).length} discan${p.keyHint ? ' · key tersimpan' : ''}${qp(p)}`, () => { if (p.id === 'local') { LOC.d = null; return nav('local'); } S.edit = p.id; nav('provider'); })))
    : h('p', { class: 'mute' }, 'Belum ada provider. Tambahkan satu, lalu tempel API key-nya.'),
  h('button', { class: 'btn wide', onclick: () => nav('addprovider') }, h('i', { html: svg('plus') }), 'Tambah provider')];
}
function pageAddProvider() {
  const add = (x) => {
    const n = { id: uid(), name: x.name, type: x.type, baseUrl: x.url, models: [], headers: '', body: '' };
    S.cfg.providers.push(n); S.edit = n.id;
    if (!S.cfg.settings.provider) S.cfg.settings.provider = n.id;
    if (S.chat && !S.chat.messages.length && !S.chat.provider) S.chat.provider = n.id;
    saveCfg(); nav('provider');
  };
  return [h('div', { class: 'grp' }, PRESETS.map((x) => row(badge(family(x)), x.name, x.note, () => add(x))))];
}
const lines = (s) => s.split(/[\s,]+/).filter(Boolean);

// ---- Scan: berjalan di server (tetap lanjut walau browser ditutup); browser hanya memantau dan menarik hasilnya ----
const SC = { st: null, timer: 0, draw: null };
async function scanPull() { // salin hasil scan terbaru dari server ke salinan lokal (hanya m.scan), hanya provider yang sedang discan
  const pid = SC.st?.provider, p = pid && provOf(pid); if (!p) return;
  const res = await api('/scan/results?provider=' + enc(pid));
  for (const m of p.models || []) { const r = res[m.id]; if (r && r.at > (m.scan?.at || 0)) m.scan = r; }
}
async function scanSync() {
  clearTimeout(SC.timer);
  let st; try { st = await api('/scan/status'); } catch { return; }
  const was = SC.st?.running;
  const moved = st.done !== SC.st?.done || (was && !st.running);
  SC.st = st;
  if (moved) await scanPull().catch(() => {});
  SC.draw?.();
  if (was && !st.running && st.error) toast(st.error);
  else if (was && !st.running) toast(`Scan selesai: ${st.ok} dari ${st.done} model bisa dipakai, ${st.free} gratis atau terbatas.${st.missing.length ? ' Tidak diuji: ' + st.missing.join('; ') + '.' : ''}`);
  if (st.running) SC.timer = setTimeout(scanSync, 1500);
}
// Daftar model diambil ulang dari provider: yang baru masuk, yang sudah tidak disediakan keluar.
async function syncModels(p) {
  if (p.id === 'local') return;
  try {
    const r = await api('/models', 'POST', { id: p.id, type: p.type, baseUrl: p.baseUrl, apiKey: p.apiKey, headers: p.headers });
    if (!r.models.length) return;
    const had = new Set((p.models || []).map((m) => m.id)), now = new Set(r.models.map((m) => m.id));
    const added = r.models.filter((m) => !had.has(m.id)).length, removed = (p.models || []).filter((m) => !now.has(m.id) && !m.manual).length;
    mergeModels(p, r.models); saveCfg(); renderBar();
    if (added || removed) toast(`Daftar model diperbarui: ${added} baru, ${removed} sudah tidak disediakan.`);
  } catch (e) { toast('Daftar model tidak bisa diperbarui: ' + e.message); } // scan tetap jalan dengan daftar lama
}
async function startScan(p) {
  if (SC.fetching) return;
  SC.fetching = true; SC.draw?.();
  await syncModels(p);
  SC.fetching = false; SC.draw?.();
  const can = (p.models || []).filter(scanKind);
  if (!can.length) return toast('Belum ada model. Tekan "Ambil daftar model" dulu.');
  let q = can.filter((m) => !m.scan || (!m.scan.ok && ['busy', 'net'].includes(m.scan.kind)));
  if (!q.length) { if (!(await ask(`Semua ${can.filter((m) => !gone(m)).length} model sudah discan. Scan ulang semuanya?`, { ok: 'Scan ulang' }))) return; q = can; }
  await flushCfg(); // server memakai daftar model terbaru
  try { await api('/scan/start', 'POST', { provider: p.id, models: q.map((m) => ({ id: m.id, kind: scanKind(m) })) }); } catch (e) { return toast(e.message); }
  scanSync();
}

const CAP_CHIPS = [['', 'Semua'], ['text', 'Teks'], ['think', 'Berpikir'], ['vision', 'Vision'], ['file', 'Dokumen'], ['audio', 'Audio'], ['image', 'Buat gambar'], ['stt', 'Suara → Teks'], ['tts', 'Teks → Suara']];
const PRICE_CHIPS = [['', 'Semua'], ['free', 'Gratis'], ['lim', 'Terbatas'], ['paid', 'Berbayar'], ['none', 'Belum discan']];
function modelPicker(p) {
  const st = { q: '', cap: '', price: '' }, list = h('div', { class: 'ml' }), bar = h('div', { class: 'scanbar' }), capRow = h('div', { class: 'chips' }), priceRow = h('div', { class: 'chips' });
  const all = () => (p.models || []).filter((m) => !gone(m));
  const capOk = (m, c) => !c || (c === 'text' ? chatOk(m) && !(m.scan && !m.scan.ok) : ['image', 'stt', 'tts'].includes(c) ? scanKind(m) === c || has(m, c) : has(m, c));
  const priceKey = (m) => (!scanKind(m) ? '' : !m.scan ? 'none' : { true: 'free', limited: 'lim', false: 'paid' }[m.scan.free] || 'bad');
  const match = (m, o = {}) => (o.cap ?? st.cap) === '' || capOk(m, o.cap ?? st.cap) ? ((o.price ?? st.price) === '' || priceKey(m) === (o.price ?? st.price)) && (!st.q || m.id.toLowerCase().includes(st.q)) : false;
  const drawChips = () => { // jumlah di tiap chip mengikuti filter lainnya; chip kosong disembunyikan
    const mk = (row, items, key, lbl) => row.replaceChildren(h('span', { class: 'cl' }, lbl), ...items.map(([v, t]) => ({ v, t, n: all().filter((m) => match(m, { [key]: v })).length })).filter((x) => x.v === '' || x.n || st[key] === x.v)
      .map((x) => h('button', { type: 'button', class: 'chip' + (st[key] === x.v ? ' on' : ''), onclick: () => { st[key] = x.v; draw(); } }, x.t, h('b', {}, String(x.n)))));
    mk(capRow, CAP_CHIPS, 'cap', 'Kemampuan'); mk(priceRow, PRICE_CHIPS, 'price', 'Harga');
  };
  const drawScan = () => {
    const s = SC.st, run = s?.running, mine = s?.provider === p.id;
    const n = all().filter((m) => scanKind(m) && !m.scan).length;
    bar.replaceChildren(run
      ? h('div', {}, h('div', { class: 'prog' }, h('i', { style: `width:${mine && s.total ? Math.round((s.done / s.total) * 100) : 0}%` })),
        h('p', { class: 'mute' }, mine ? `Memindai ${Math.min(s.done + 1, s.total)} dari ${s.total} · ${s.current}` : 'Scan provider lain sedang berjalan…'),
        h('button', { type: 'button', class: 'btn sm', onclick: () => api('/scan/stop', 'POST').then(scanSync) }, 'Hentikan'),
        h('p', { class: 'mute' }, 'Berjalan di server. Boleh menutup halaman atau browser.'))
      : h('div', {}, h('div', { class: 'scan-go' }, h('button', { type: 'button', class: 'btn pri', disabled: !!SC.fetching, onclick: () => startScan(p) }, SC.fetching ? 'Memperbarui daftar model…' : n ? `Scan ${n} model` : 'Scan ulang semua'),
        tip('Daftar model diperbarui dari provider, lalu tiap model diuji dengan bahan di folder scan/: Gratis, Terbatas, atau Berbayar, plus kemampuannya.')),
        mine && s?.missing?.length ? h('p', { class: 'mute' }, 'Tidak diuji: ' + s.missing.join('; ') + '.') : ''));
  };
  const menu = () => {
    const d = h('dialog', { class: 'mnu' }), go = (fn) => () => { d.close(); fn(); };
    const setOn = (fn) => go(() => { all().filter(chatOk).forEach((m) => { m.on = fn(m); }); saveCfg(); draw(); });
    d.append(h('button', { type: 'button', onclick: setOn(() => true) }, 'Aktifkan semua model teks di chat'),
      h('button', { type: 'button', onclick: setOn((m) => !!m.scan?.ok && m.scan.free !== false) }, 'Aktifkan hanya yang Gratis atau Terbatas'),
      h('button', { type: 'button', onclick: setOn(() => false) }, 'Nonaktifkan semua di chat'),
      h('button', { type: 'button', onclick: go(() => openPlay(p, '', draw)) }, 'Uji satu model dengan prompt sendiri'));
    d.onclick = (e) => { if (e.target === d) d.close(); };
    d.addEventListener('close', () => d.remove());
    document.body.append(d); d.showModal();
  };
  const draw = () => {
    drawChips();
    const ms = all(), v = ms.filter((m) => match(m));
    list.replaceChildren(...v.map((m) => h('label', { class: 'mrow2' }, chatOk(m) ? h('input', { type: 'checkbox', checked: isOn(m), title: 'Tampilkan di pilihan model chat', onchange: (e) => { m.on = e.target.checked; saveCfg(); } }) : h('span', { class: 'ck' }),
      badge(family(p, m.id)), h('span', { class: 'mb' }, h('span', { class: 'id' }, m.id), tags(p, m), limInfo(m), whyInfo(m)),
      iconBtn('play', 'Uji model ' + m.id, (e) => { e.preventDefault(); e.stopPropagation(); openPlay(p, m.id, draw); }))));
    if (!v.length) list.append(h('p', { class: 'mute pad' }, ms.length ? 'Tidak ada model yang cocok.' : 'Belum ada model. Tekan "Ambil daftar model".'));
    cnt.textContent = ms.length ? `${v.length} dari ${ms.length} model · centang = tampil di chat` : '';
  };
  const cnt = h('span', { class: 'mute grow' });
  const el = h('div', { class: 'mpick' }, bar,
    h('div', { class: 'mtools' },
      h('div', { class: 'srch' }, h('input', { type: 'search', class: 'msearch', placeholder: 'Cari model', 'aria-label': 'Cari model', autocomplete: 'off', oninput: (e) => { st.q = e.target.value.trim().toLowerCase(); draw(); } }), iconBtn('dots', 'Menu model', menu)),
      capRow, priceRow),
    h('div', { class: 'ctl' }, cnt), list);
  el.draw = draw; draw(); drawScan();
  let lastList = 0; // daftar model (ratusan baris) digambar ulang paling cepat tiap 4 detik selama scan; progres tiap tarikan
  SC.draw = () => { if (!el.isConnected) { SC.draw = null; return; } drawScan(); if (!SC.st?.running || Date.now() - lastList > 4000) { lastList = Date.now(); draw(); } };
  scanSync();
  return el;
}
function tabProviders() {
  const ps = S.cfg.providers, p = provOf(S.edit), out = [];
  if (!p) { S.nav = 'providers'; return pageProviders(); }
  if (p.id === 'local') { S.nav = 'local'; LOC.d = null; return pageLocal(); }
  const status = h('span', { class: 'status' }), box = modelPicker(p);
  const keyIn = h('input', { type: 'password', autocomplete: 'new-password', placeholder: p.keyHint ? `Tersimpan (${p.keyHint}). Ketik untuk mengganti.` : 'Tempel API key (kosongkan untuk provider lokal)', onchange: (e) => { p.apiKey = e.target.value; saveCfg(); } });
  const modelsBox = bind({ m: (p.models || []).map((m) => m.id).join('\n') }, 'm', { tag: 'textarea', placeholder: 'gpt-4o-mini\nclaude-sonnet-4-5\n…' });
  modelsBox.onchange = async () => { // model yang sudah dikenal mempertahankan jenis dan hasil scan; yang baru diklasifikasi server dari namanya
    const ids = lines(modelsBox.value), have = new Map((p.models || []).map((m) => [m.id, m]));
    const fresh = ids.filter((i) => !have.has(i));
    for (const m of fresh.length ? (await api('/models', 'POST', { ids: fresh })).models : []) have.set(m.id, { ...m, on: true, manual: true }); // diketik sendiri = dipakai
    p.models = ids.map((i) => have.get(i)); saveCfg(); renderBar(); box.draw();
  };
  out.push(h('details', { class: 'psec cn', open: !p.keyHint || !(p.models || []).length }, h('summary', {}, 'Koneksi', h('small', {}, p.keyHint ? 'key tersimpan' : 'belum ada key')),
    !isPreset(p) && field('Nama', bind(p, 'name', { placeholder: 'Nama bebas' }, redraw)),
    field('API key', keyIn, 'Disimpan hanya di server lokal (data/config.json) dan tidak pernah dikirim balik ke browser.'),
    p.keyHint && h('button', { class: 'btn sm', style: 'margin:-6px 0 16px', onclick: () => { p.apiKey = ''; saveCfg(); p.keyHint = ''; redraw(); } }, 'Hapus API key'),
    h('details', { class: 'adv', open: !p.baseUrl && !isPreset(p) }, h('summary', {}, 'Koneksi lanjutan'),
      !isPreset(p) && field('Tipe', sel(TYPES, p.type, (v) => { p.type = v; saveCfg(); }, 'Tipe provider')),
      !isPreset(p) && field('Base URL', bind(p, 'baseUrl', { placeholder: 'https://api.example.com/v1', autocapitalize: 'off', spellcheck: 'false' })),
      field('Daftar model manual', modelsBox, 'Satu per baris. Biasanya tidak perlu: tombol Ambil daftar model mengisinya otomatis.'),
      field('Header tambahan (JSON)', bind(p, 'headers', { tag: 'textarea', class: 'code', placeholder: '{"HTTP-Referer": "http://localhost"}', spellcheck: 'false' })),
      field('Body tambahan (JSON)', bind(p, 'body', { tag: 'textarea', class: 'code', placeholder: '{"reasoning_effort": "high"}', spellcheck: 'false' }),
        'Digabung ke setiap permintaan chat. Isi null untuk membuang field bawaan, mis. {"stream_options": null}.')),
    h('div', { class: 'row' }, h('button', { class: 'btn', onclick: async (e) => {
      e.target.disabled = true; status.textContent = 'Menghubungi provider…';
      try {
        const r = await api('/models', 'POST', { id: p.id, type: p.type, baseUrl: p.baseUrl, apiKey: p.apiKey, headers: p.headers });
        mergeModels(p, r.models); modelsBox.value = p.models.map((m) => m.id).join('\n'); box.draw();
        if (S.chat.provider === p.id && !S.chat.model && firstText(p)) S.chat.model = S.cfg.settings.model = firstText(p);
        saveCfg(); renderBar();
        status.textContent = `Terhubung. ${r.models.length} model ditemukan.`;
      } catch (err) { status.textContent = 'Gagal: ' + err.message; }
      e.target.disabled = false;
    } }, 'Ambil daftar model'), status)),
    h('div', { class: 'grp' }, row(ico('gauge'), 'Kuota & batas', 'Sisa kuota, saldo, dan batas pemakaian provider ini', () => nav('quota'))),
    h('section', { class: 'psec' }, h('h3', {}, 'Model'), box),
    h('button', { class: 'btn wide danger', onclick: async () => {
      if (!(await ask(`Hapus provider "${p.name}"?`, { ok: 'Hapus' }))) return;
      ps.splice(ps.indexOf(p), 1); S.edit = ''; dropDeadRefs(); saveCfg(); nav('providers');
    } }, 'Hapus provider'));
  return out;
}
function pagePersonas() {
  const ps = S.cfg.personas;
  return [h('div', { class: 'grp' }, ps.map((p) => row(ico('user'), p.name, (p.prompt || '').slice(0, 60), () => { S.editP = p.id; nav('persona'); }))),
    h('button', { class: 'btn wide', onclick: () => { const n = { id: uid(), name: 'Kepribadian baru', prompt: '' }; ps.push(n); S.editP = n.id; saveCfg(); nav('persona'); } }, 'Tambah kepribadian')];
}
function tabPersonas() {
  const ps = S.cfg.personas, p = ps.find((x) => x.id === S.editP);
  if (!p) { S.nav = 'personas'; return pagePersonas(); }
  return [field('Nama', bind(p, 'name', {}, renderBar)),
    field('Instruksi sistem', bind(p, 'prompt', { tag: 'textarea', class: 'big', placeholder: 'Siapa AI ini, cara bicaranya, aturan yang harus dipatuhi…' }), 'Dikirim sebagai prompt sistem di awal setiap chat yang memakai kepribadian ini.'),
    ps.length > 1 && h('button', { class: 'btn wide', onclick: async () => {
      if (!(await ask(`Hapus kepribadian "${p.name}"?`, { ok: 'Hapus' }))) return;
      ps.splice(ps.indexOf(p), 1); if (S.chat.persona === p.id) S.chat.persona = ps[0].id; saveCfg(); renderBar(); nav('personas');
    } }, 'Hapus kepribadian')];
}
function tabMemory() {
  const m = S.cfg.memory;
  const out = [card('Mode', MODES.find((x) => x[0] === m.mode)[2], h('div', { class: 'seg', role: 'group', 'aria-label': 'Mode memory' }, MODES.map(([v, l]) => h('button', { type: 'button', class: m.mode === v ? 'on' : '', 'aria-pressed': String(m.mode === v), onclick: () => { m.mode = v; saveCfg(); redraw(); } }, l))),
    check(m, 'sum', 'Ringkas chat panjang otomatis', 'Bagian lama chat yang panjang diringkas, lalu hanya ringkasan + pesan terakhir yang dikirim ke AI. Hemat token. Memakai model pencatat di bawah, hanya sesekali.'))];
  if (m.mode === 'auto' || m.sum) {
    const p = provOf(m.provider);
    if (p && !p.models?.length && !S.man['mem' + p.id]) { S.man['mem' + p.id] = true; refreshModels(p).then(redraw); } // daftar model diambil otomatis, tidak perlu mengetik
    out.push(card('Model pencatat (memory dan ringkasan)', 'Pilih model murah atau gratis agar hemat.', ...mediaPick('text', 'provider', 'model', 'Sama dengan chat', m, 'mem')));
  }
  out.push(h('div', { class: 'sec-h' }, h('h3', {}, 'Yang diingat tentang Anda'), tip('Dipakai di chat biasa. Ketuk topik untuk membaca, mengubah, atau menghapus.')));
  const rows = Object.entries(MEMTOPIC).map(([k, label]) => {
    const its = m.items.filter((i) => topicOf(i) === k);
    return its.length && h('button', { type: 'button', class: 'srow mem-topic', onclick: () => { S.memTopic = k; S.memEdit = ''; nav('memtopic'); } },
      h('span', { class: 'tx' }, h('b', {}, label), h('small', { class: 'raw' }, its.slice(-3).reverse().map((i) => i.text).join(' · ')), h('small', {}, `${its.length} catatan`)), h('i', { class: 'nx', html: svg('next') }));
  }).filter(Boolean);
  out.push(rows.length ? h('div', { class: 'grp' }, rows) : h('p', { class: 'mem-empty' }, 'Belum ada yang diingat.'));
  const add = h('textarea', { rows: 2, placeholder: 'Beritahu yang perlu diingat atau dilupakan', 'aria-label': 'Catatan baru' });
  out.push(h('div', { class: 'mem-tell' }, add, h('button', { type: 'button', class: 'btn p', onclick: (e) => memTell(add.value.trim(), e.target) }, 'Kirim')));
  if (m.items.length) out.push(h('button', { class: 'btn sm', onclick: async () => { if (await ask('Hapus semua catatan memory?', { ok: 'Hapus semua' })) { m.items = []; saveCfg(); redraw(); } } }, 'Hapus semua catatan'));
  return out;
}
const MEMTOPIC = { profil: 'Tentang Anda', preferensi: 'Preferensi', proyek: 'Proyek dan teknis', lain: 'Lainnya' };
// Catatan lama atau tulisan sendiri belum punya topik: ditebak dari kata kuncinya, bisa dipindah lewat Ubah.
function topicOf(i) {
  if (MEMTOPIC[i.topic]) return i.topic;
  const t = i.text.toLowerCase();
  if (/suka|lebih (suka|memilih)|preferensi|prefer|gaya|jawab|balas|selalu|jangan/.test(t)) return 'preferensi';
  if (/proyek|project|aplikasi|\bapp\b|kode|coding|termux|server|model|api\b|bangun/.test(t)) return 'proyek';
  return /nama|tinggal|\bkerja|umur|sekolah|kuliah|keluarga|saya (adalah|seorang)/.test(t) ? 'profil' : 'lain';
}
const EDITMEM = 'You edit the long-term memory about a user. Known facts are numbered. Apply the user instruction and output ONLY a JSON object {"add":[{"text":"...","topic":"profil|preferensi|proyek|lain"}],"drop":[numbers]}. To change a fact, drop its number and add the new version. Drop only what the instruction asks. Never store secrets or API keys.';
async function memTell(text, btn) {
  const m = S.cfg.memory;
  if (!text) return;
  const w = noteTaker(S.chat), usable = w && !w.tiny && provOf(w.provider) && w.model; // model kecil tidak cukup andal untuk menghapus catatan
  let plan;
  if (usable) {
    btn.disabled = true;
    try { plan = memPlan(await noteJSON(w, EDITMEM, `Known facts:\n${memList(m.items)}\n\nInstruction:\n${text.slice(0, 1500)}`), m.items, [], 20); }
    catch (e) { toast('Gagal memakai model pencatat: ' + e.message); }
    btn.disabled = false;
    if (!plan) return;
    if (!plan.add.length && !plan.drop.size) return toast('Tidak ada yang perlu diubah.');
    const lines = [...plan.add.map((i) => '+ ' + i.text), ...[...plan.drop].map((n) => '− ' + m.items[n].text)];
    if (!(await ask('Terapkan perubahan ini?\n' + lines.join('\n'), { ok: 'Terapkan' }))) return;
  } else {
    if (/^\s*(lupakan|hapus|forget|delete)\b/i.test(text)) return toast('Tanpa model pencatat, hapus lewat tombol pada catatannya.');
    plan = memPlan({ add: [text] }, m.items, [], 0);
  }
  memApply(m, plan); saveCfg(); redraw();
}
function tabMemTopic() {
  const m = S.cfg.memory, k = MEMTOPIC[S.memTopic] ? S.memTopic : 'lain', its = m.items.filter((i) => topicOf(i) === k);
  PAGES.memtopic[0] = MEMTOPIC[k];
  if (!its.length) return [h('p', { class: 'mem-empty' }, 'Topik ini sudah kosong.')];
  return its.slice().reverse().map((it) => {
    if (S.memEdit !== it.id) return h('div', { class: 'mem-doc' }, h('p', { class: 'raw' }, it.text), h('div', { class: 'mem-meta' }, h('small', { class: 'mute' }, it.ts ? new Date(it.ts).toLocaleDateString(uiGet().lang === 'en' ? 'en' : 'id', { day: 'numeric', month: 'short', year: 'numeric' }) : ''), h('span', { class: 'grow' }),
      iconBtn('edit', 'Ubah', () => { S.memEdit = it.id; redraw(); }), iconBtn('trash', 'Hapus catatan', () => { m.items.splice(m.items.indexOf(it), 1); saveCfg(); redraw(); })));
    const ta = h('textarea', { rows: 4, value: it.text, 'aria-label': 'Ubah catatan' });
    let topic = k;
    return h('div', { class: 'mem-doc' }, ta, h('select', { 'aria-label': 'Topik', onchange: (e) => { topic = e.target.value; } }, Object.entries(MEMTOPIC).map(([v, l]) => h('option', { value: v, selected: v === k }, l))),
      h('div', { class: 'actions' }, h('button', { type: 'button', class: 'btn sm p', onclick: () => { if (ta.value.trim()) { it.text = ta.value.trim().slice(0, 300); it.topic = topic; it.ts = Date.now(); saveCfg(); } S.memEdit = ''; redraw(); } }, 'Simpan'),
        h('button', { type: 'button', class: 'btn sm', onclick: () => { S.memEdit = ''; redraw(); } }, 'Batal')));
  });
}
// Tampilan disimpan per perangkat (ui.js), bukan di config server.
const UIOPT = { lang: ['Bahasa', [['id', 'Indonesia'], ['en', 'English']]], theme: ['Warna', [['black', 'Hitam'], ['dark', 'Gelap'], ['light', 'Terang'], ['system', 'Ikuti sistem']]], accent: ['Aksen', [['mono', 'Netral'], ['blue', 'Biru'], ['green', 'Hijau'], ['purple', 'Ungu'], ['orange', 'Oranye']]],
  size: ['Ukuran teks', [['s', 'Kecil'], ['m', 'Sedang'], ['l', 'Besar']]], density: ['Kerapatan', [['comfy', 'Lega'], ['compact', 'Rapat']]], width: ['Lebar chat', [['normal', 'Normal'], ['wide', 'Lebar'], ['full', 'Penuh']]],
  motion: ['Animasi', [['auto', 'Otomatis'], ['on', 'Hidup'], ['off', 'Mati']]] };
function tabUI() {
  const u = uiGet();
  const opt = (k) => {
    const [label, opts] = UIOPT[k];
    return h('div', { class: 'f' }, h('span', {}, label), h('div', { class: 'seg wrap', role: 'group', 'aria-label': label }, opts.map(([v, l]) => h('button', { type: 'button', class: u[k] === v ? 'on' : '', 'aria-pressed': String(u[k] === v), onclick: () => { uiSet(k, v); k === 'lang' ? location.reload() : redraw(); } }, l))),
      k === 'motion' && tip(`Otomatis memilih sendiri sesuai perangkat: animasi mati bila perangkat meminta gerakan dikurangi, mode hemat data aktif, atau memorinya kecil. Sekarang: ${document.documentElement.dataset.motion === 'on' ? 'hidup' : 'mati'}.`));
  };
  return [about('Pilihan ini disimpan di perangkat ini saja, jadi ponsel dan komputer bisa berbeda.'),
    card('Bahasa dan warna', null, ...['lang', 'theme', 'accent'].map(opt)),
    card('Ukuran dan gerak', null, ...['size', 'density', 'width', 'motion'].map(opt))];
}
function tabParams() {
  const st = S.cfg.settings;
  return [about('Kosongkan kolom untuk memakai nilai bawaan model. Nilai yang tidak diterima model tertentu (mis. temperature pada model penalaran) cukup dikosongkan.'),
    card('Gaya jawaban', null, h('div', { class: 'two' },
      field('Temperature', bind(st, 'temperature', { type: 'number', step: '0.1', min: '0', inputmode: 'decimal', placeholder: 'bawaan' })),
      field('Top P', bind(st, 'topP', { type: 'number', step: '0.05', min: '0', max: '1', inputmode: 'decimal', placeholder: 'bawaan' })))),
    card('Batas', null, field('Maks token jawaban', bind(st, 'maxTokens', { type: 'number', min: '1', inputmode: 'numeric', placeholder: 'bawaan (Anthropic: 8192)' })),
      field('Batasi riwayat', bind(st, 'maxHistory', { type: 'number', min: '0', inputmode: 'numeric', placeholder: 'semua pesan' }), 'Hanya kirim N pesan terakhir ke AI. Berguna untuk menghemat token.'),
      check(st, 'stream', 'Streaming jawaban', 'Matikan bila provider tidak mendukung stream.'))];
}
// Model yang cocok untuk tiap keperluan media, diambil dari daftar model provider (Pengaturan > Provider > Ambil daftar model).
const TRUSTED = /gemini|gpt-?[345]|chatgpt|(^|[-_/])o[134](-|$)|claude|deepseek|qwen|grok|llama-?[34]|mistral-(large|medium)|kimi|glm/i;
// Tiap keperluan hanya menampilkan model yang mampu. Hasil Scan yang lolos jadi bukti; yang belum discan dinilai dari jenisnya.
const usable = (m) => !gone(m) && !(m.scan && !m.scan.ok && m.scan.kind === 'unsupported');
const fits = (m, cap, guessed) => (m.scan?.ok ? has(m, cap) : guessed);
const MEDIA = {
  image: (m) => fits(m, 'image', kindOf(m) === 'image'),
  stt: (m) => (m.voice ? m.voice === 'stt' : fits(m, 'stt', kindOf(m) === 'audio' && sttLike(m.id))),
  tts: (m) => (m.voice ? m.voice === 'tts' : fits(m, 'tts', kindOf(m) === 'audio' && !sttLike(m.id))),
  text: chatOk,
  code: chatOk,
  vision: (m) => chatOk(m) && canSee(m), // hanya model yang bisa melihat gambar
  format: (m) => chatOk(m) && TRUSTED.test(m.id) && !/:free\b|\bfree\b|nano|lite|embed|tts|whisper|image|(^|[-_/:])[1-8]b\b/i.test(m.id), // pemformat: hanya keluarga model populer dan andal
};
// Daftar model satu provider untuk satu keperluan, plus keterangan bila saringannya perlu dijelaskan.
function pickList(what, p, tag) {
  const all = (p.models || []).filter((m) => usable(m) && localOK(m, tag));
  let ms = all.filter((m) => MEDIA[what](m, p)), note = '';
  if (what === 'stt' && !ms.length && p.type === 'gemini') { // Gemini juga bisa mentranskripsi lewat model yang mendengar audio
    ms = all.filter((m) => chatOk(m) && fits(m, 'audio', true));
    if (ms.length) note = 'Provider ini tidak punya model khusus suara ke teks, jadi yang tampil model yang bisa mendengar audio.';
  }
  if (what === 'code' && !p.local && ms.length) { // Pekerja Incode butuh deep thinking
    const t = ms.filter(thinkOf);
    note = t.length ? 'Hanya model yang terbukti bisa berpikir dalam. Model lain muncul setelah lolos Scan.' : 'Belum ada model yang terbukti bisa berpikir dalam, jadi semua model teks tampil. Jalankan Scan untuk menyaringnya.';
    if (t.length) ms = t;
  }
  return [ms.sort((a, b) => a.id.localeCompare(b.id)), note];
}
function mediaPick(what, pk, mk, noneLabel, st = S.cfg.settings, tag = mk) { // st: objek penyimpan pilihan; tag: kunci status "ketik sendiri"
  const p = provOf(st[pk]), [ms, note] = p ? pickList(what, p, tag) : [[], ''];
  const cur = st[mk], manual = !!p && !p.local && (S.man[tag] || !ms.length); // model lokal tidak bisa diketik: harus yang terpasang
  const change = (v) => { st[pk] = v; st[mk] = ''; S.man[tag] = false; saveCfg(); redraw(); };
  const rk = (m) => (m.scan?.ok ? 0 : m.scan ? 2 : 1); // yang lolos scan di atas, yang gagal di bawah
  const opts = [['', 'Pilih model'], ...[...ms].sort((a, b) => rk(a) - rk(b) || a.id.localeCompare(b.id)).map((m) => [m.id, m.id, tags(p, m)]), ...(cur && !manual && !ms.some((m) => m.id === cur) ? [[cur, cur]] : []), ...(p?.local ? [] : [['__manual', 'Ketik nama sendiri…']])];
  return [field('Provider', sel([['', noneLabel], ...S.cfg.providers.filter((x) => ['text', 'code', 'vision', 'format'].includes(what) || x.type !== 'anthropic').map((x) => [x.id, x.name, h('small', { class: 'mute' }, `${pickList(what, x, tag)[0].length} model`)])], st[pk], change, 'Pilih provider')),
    p?.local && /^(code\d|vis\d|fmt)$/.test(tag) && h('p', { class: 'mute warn' }, 'Syarat model lokal untuk Incode: punya deep thinking dan berukuran medium (2–6 miliar parameter) atau besar. Model lain tidak ditampilkan.'),
    p?.local && tag === 'mem' && h('p', { class: 'mute' }, 'Model lokal besar tidak ditampilkan. Model kecil berjalan terpisah, jadi model chat tidak digusur.'),
    note && h('p', { class: 'mute' }, note),
    p && cur && !manual && !ms.some((m) => m.id === cur) && h('p', { class: 'mute warn' }, 'Model yang tersimpan tidak memenuhi syarat di sini. Pilih yang lain.'),
    p && field('Model', sel(opts, manual ? '__manual' : cur, (v) => { S.man[tag] = v === '__manual'; if (v !== '__manual') st[mk] = v; saveCfg(); redraw(); }, 'Pilih model'),
      p.local ? (ms.length ? `${ms.length} model lokal memenuhi syarat.` : 'Belum ada model lokal yang memenuhi syarat.') : ms.length ? `${ms.length} model cocok dari ${p.name}. Label Gratis/Berbayar dan kemampuan sama dengan hasil Scan.` : undefined),
    p && !p.local && !ms.length && h('p', { class: 'mute warn' }, 'Belum ada model jenis ini. Ambil daftar model di halaman provider, atau ketik namanya.'),
    manual && field('Nama model', bind(st, mk, { placeholder: 'ketik nama model', autocapitalize: 'off', spellcheck: 'false' }))];
}
function tabMedia() {
  const st = S.cfg.settings;
  return [about('Pilih provider, lalu pilih model dari daftarnya. Model gambar dan suara hanya diatur di sini, tidak muncul di pemilih model chat. Anthropic belum punya API gambar atau suara.'),
    card('Buat gambar', 'Aktifkan tombol gambar di kotak pesan untuk membuat gambar dari deskripsi.', ...mediaPick('image', 'imageProvider', 'imageModel', 'Belum dipilih'),
      st.imageProvider && field('Ukuran', bind(st, 'imageSize', { placeholder: 'mis. 1024x1024 (kosong = bawaan)' }))),
    card('Teks ke suara', null, ...mediaPick('tts', 'ttsProvider', 'ttsModel', 'Suara bawaan browser (gratis)'),
      st.ttsProvider && field('Suara', bind(st, 'ttsVoice', { placeholder: 'mis. alloy, Kore (kosong = bawaan)' })),
      check(st, 'autoSpeak', 'Bacakan jawaban otomatis')),
    card('Suara ke teks', null, ...mediaPick('stt', 'sttProvider', 'sttModel', 'Belum dipilih'),
      st.sttProvider && st.sttProvider !== 'local' && field('Bahasa suara', sel([['', 'Otomatis'], ...[['id', 'Indonesia'], ['en', 'Inggris'], ['ms', 'Melayu'], ['zh', 'Mandarin'], ['ja', 'Jepang'], ['ko', 'Korea'], ['ar', 'Arab']]], st.sttLang || '', (v) => { st.sttLang = v; saveCfg(); }, 'Bahasa suara')),
      st.sttProvider === 'local' && h('p', { class: 'mute' }, 'Bahasa dan ketelitian model lokal diatur di Pengaturan > Model lokal, pada kartu modelnya.'),
      check(st, 'denoise', 'Peredam bising', 'Membersihkan suara latar dari rekaman. Matikan bila hasil transkripsi malah lebih buruk.'),
      check(st, 'autoSend', 'Kirim otomatis setelah transkripsi', 'Tombol mikrofon merekam, lalu hasil transkripsi masuk ke kotak pesan.'))];
}
function tabVoice() {
  const st = S.cfg.settings;
  return [about('Obrolan suara memakai tiga model. Suara ke teks dan teks ke suara sama dengan yang di Pengaturan > Media.'),
    card('1. Suara ke teks', null, ...mediaPick('stt', 'sttProvider', 'sttModel', 'Belum dipilih')),
    card('2. Model teks', null, ...mediaPick('text', 'voiceProvider', 'voiceModel', 'Sama dengan chat')),
    card('3. Teks ke suara', null, ...mediaPick('tts', 'ttsProvider', 'ttsModel', 'Suara bawaan browser (gratis)'),
      st.ttsProvider && field('Suara', bind(st, 'ttsVoice', { placeholder: 'mis. alloy, Kore (kosong = bawaan)' }))),
    h('button', { type: 'button', class: 'btn p wide', onclick: () => { $('#settings').close(); openVoice(); } }, 'Mulai obrolan suara')];
}
const SEARCH = { duckduckgo: ['DuckDuckGo (tanpa key)', ''], tavily: ['Tavily', 'Daftar gratis di tavily.com, salin API key.'], brave: ['Brave Search', 'Buat key di brave.com/search/api (ada paket gratis).'], serper: ['Serper (Google)', 'Daftar di serper.dev (ada kuota gratis).'], searxng: ['SearXNG (server sendiri)', 'Isi alamat SearXNG milikmu; format JSON harus aktif di servernya.'] };
// Pencarian web: dipakai tombol globe di chat dan alat web_search / web_fetch milik Incode. API key hanya disimpan di server.
function searchSettings() {
  const sc = S.cfg.search, need = sc.provider !== 'duckduckgo', out = h('small', { class: 'mute' });
  const engine = sel(Object.entries(SEARCH).map(([k, v]) => [k, v[0]]), sc.provider, (v) => { sc.provider = v; saveCfg(); redraw(); }, 'Penyedia pencarian');
  const keyIn = h('input', { type: 'password', autocomplete: 'new-password', placeholder: sc.keyHint ? `Tersimpan (${sc.keyHint}). Ketik untuk mengganti.` : 'Tempel API key', onchange: (e) => { sc.apiKey = e.target.value; saveCfg(); } });
  return [about('Dipakai tombol globe di kotak pesan chat dan oleh Incode. DuckDuckGo jalan tanpa key tetapi kadang diblokir; bila gagal pakai Tavily, Brave, Serper, atau SearXNG.'),
    card('Mesin pencari', null, field('Penyedia', engine, SEARCH[sc.provider][1] || undefined),
    sc.provider !== 'duckduckgo' && sc.provider !== 'searxng' && field('API key', keyIn),
    sc.provider === 'searxng' && field('Alamat SearXNG', bind(sc, 'url', { placeholder: 'https://searx.contoh.org', autocapitalize: 'off', spellcheck: 'false' })),
    sc.provider !== 'searxng' && sc.keyHint && need && h('button', { class: 'btn sm', style: 'margin:-6px 0 16px', onclick: () => { sc.apiKey = ''; sc.keyHint = ''; saveCfg(); redraw(); } }, 'Hapus API key'),
    field('Jumlah hasil', bind(sc, 'max', { type: 'number', min: '1', max: '10', inputmode: 'numeric' })),
    h('button', { class: 'btn', type: 'button', onclick: async () => {
      out.textContent = 'Menguji…'; try { await flushCfg(); const r = await api('/search', 'POST', { q: 'termux' }); out.textContent = `Berhasil: ${r.results.length} hasil. Contoh: ${r.results[0]?.title || '-'}`; } catch (e) { out.textContent = 'Gagal: ' + e.message; }
    } }, 'Uji pencarian'), out)];
}
const PERM = [['ask', 'Tanyakan'], ['allow', 'Izinkan'], ['off', 'Mati']];
const PERM_ROWS = [['read', 'Membaca', 'Melihat folder, membaca berkas, mencari teks, memeriksa paket dan alat Termux.'], ['write', 'Menulis', 'Membuat dan mengubah berkas.'], ['exec', 'Terminal', 'Menjalankan perintah (npm, pip, git, python, dan lain-lain).'], ['web', 'Web', 'Mencari di internet dan membaca halaman web (penyedia diatur di Pengaturan > Pencarian web). Tanpa key memakai DuckDuckGo.']];
function tabIncode() {
  const I = S.cfg.settings.incode;
  I.models.length = Math.min(I.models.length, 2); // server hanya memakai 2 slot; entri ke-3 lama dibuang saat disimpan
  while (I.models.length < 2) I.models.push({ provider: '', model: '' });
  while (I.vision.length < 2) I.vision.push({ provider: '', model: '' });
  if (S.browser === undefined) { S.browser = null; api('/browser').then((r) => { S.browser = r.path || ''; redraw(); }).catch(() => { S.browser = ''; }); }
  const used = (x) => (x.provider && x.model ? h('span', { class: 'raw' }, x.model) : 'Belum dipilih');
  const slot = (what, x, i, tag) => [h('h4', {}, i ? 'Slot 2 (cadangan)' : 'Slot 1 (utama)'), ...mediaPick(what, 'provider', 'model', i ? 'Tidak dipakai' : 'Belum dipilih', x, tag)];
  const num = (k, label, max, hint) => field(label, bind(I, k, { type: 'number', min: '0', max, inputmode: 'numeric' }), hint);
  return [about('Incode membuat AI bisa membaca, menulis, dan menjalankan perintah di perangkat ini, jadi Anda bisa langsung vibe coding. Buka Incode dari sidebar, lalu buat atau pilih proyek (bawaan ~/project/<nama-project>). Tanyakan: tiap aksi menunggu tombol Izinkan di chat. Mati: AI tidak boleh sama sekali. Folder data/ milik Universe AI (berisi API key) selalu terlarang.'),
    card('Izin AI', null, ...PERM_ROWS.map(([k, t, sub]) => h('div', { class: 'f' }, h('span', {}, t), h('div', { class: 'seg', role: 'group', 'aria-label': 'Izin ' + t.toLowerCase() }, PERM.map(([v, l]) => h('button', { type: 'button', class: I.perms[k] === v ? 'on' : '', 'aria-pressed': String(I.perms[k] === v), onclick: () => { I.perms[k] = v; saveCfg(); redraw(); } }, l))), tip(sub)))),
    foldCard('inc-code', '1. Coding (Pekerja)', used(I.models[0]), 'Yang mengerjakan tugas: menganalisis, membaca dan menulis kode, menjalankan perintah, memperbaiki bug. Pilih model yang kuat berpikir dalam (deep thinking) dan teks. Slot 2 adalah cadangan: dipakai otomatis (beserta ringkasan pekerjaan) bila slot 1 error, kuota atau saldo habis, atau tidak merespons.',
      ...I.models.flatMap((x, i) => slot('code', x, i, 'code' + i))),
    foldCard('inc-vis', '2. Vision (Pembaca)', used(I.vision[0]), 'Dipakai otomatis saat kamu melampirkan gambar atau dokumen di Incode: Vision membaca dan meringkasnya, lalu Pekerja mengerjakan berdasarkan ringkasan itu. Vision juga menilai tangkapan layar halaman web yang dibuat Pekerja (alat view_page), jadi AI bisa mengevaluasi tampilannya. Pilih model yang bisa melihat gambar. Slot 2 adalah cadangan.',
      h('p', { class: S.browser === '' ? 'mute warn' : 'mute' }, S.browser === null ? 'Memeriksa browser headless…' : S.browser ? `Browser headless terdeteksi (${S.browser}): tangkapan layar halaman web bisa dibuat.` : 'Browser headless belum terpasang, jadi AI hanya bisa memeriksa struktur halaman, belum melihat tampilannya.'),
      S.browser === '' && browserBox(),
      ...I.vision.slice(0, 2).flatMap((x, i) => slot('vision', x, i, 'vis' + i))),
    foldCard('inc-fmt', '3. Pemformat', used(I.format), 'Setelah Pekerja dan Pembaca selesai, Pemformat merangkum dan merapikan semua jawaban dan hasil kerja supaya mudah dibaca. Bila ada perubahan berkas, daftar perubahannya tampil di paling atas, lalu jawaban yang sudah dirapikan di bawahnya. Hanya model populer dan andal (Gemini, GPT, Claude, DeepSeek, Qwen, dan sejenisnya) yang ditampilkan. Kosong = jawaban Pekerja ditampilkan apa adanya. Bila Pemformat gagal, jawaban asli tetap tampil.',
      ...mediaPick('format', 'provider', 'model', 'Tidak dipakai', I.format, 'fmt')),
    foldCard('inc-lim', 'Batas dan jeda', 'Langkah, waktu, token', null,
      field('Batas langkah', bind(I, 'maxSteps', { type: 'number', min: '1', max: '100', inputmode: 'numeric' }), 'Berapa kali AI boleh memakai alat untuk satu perintah. Naikkan untuk tugas besar.'),
      num('thinkSec', 'Batas waktu berpikir (detik)', '3600', 'Bila model hanya berpikir tanpa menjawab selama ini, langkah dihentikan dan Incode pindah ke model cadangan. Bawaan 300, 0 = tanpa batas.'),
      num('stepTokens', 'Maks token per langkah', '200000', 'Batas token keluaran (termasuk pikiran) tiap balasan model, supaya tidak boros. Bawaan 32000, 0 = ikut bawaan model. Nilai Maks token di Parameter yang lebih kecil tetap dipakai.'),
      num('cooldownMin', 'Jeda model bermasalah (menit)', '120', 'Model yang error, kehabisan kuota atau token, atau tidak merespons tidak dicoba lagi selama jeda ini; Incode langsung memakai model berikutnya. Bawaan 5 menit, 0 = tanpa jeda.')),
    foldCard('inc-guard', 'Kuota dan pemeriksaan', null, null,
      check(I, 'quotaGuard', 'Pindah ke model cadangan sebelum kuota habis', 'Sebelum tiap langkah, Incode memeriksa kuota model yang sedang dipakai. Sumbernya: batas yang Anda isi di halaman provider (Kuota & batas), sisa kuota dari header provider, dan saldo (DeepSeek, OpenRouter, Moonshot). Provider tanpa satu pun sumber itu tidak bisa dijaga.'),
      field('Pindah saat terpakai (%)', bind(I, 'quotaSwitchPct', { type: 'number', min: '10', max: '100', inputmode: 'numeric' }), 'Bawaan 90. Model dicoret sampai kuotanya pulih (maksimal 12 jam), lalu dipakai lagi otomatis.'),
      check(I, 'verify', 'Periksa hasil dan perbaiki bug otomatis', 'Sebelum menyatakan selesai, AI wajib menjalankan atau menguji perubahannya, lalu memperbaiki error atau bug yang ketemu (maksimal 2 putaran pemeriksaan).'))];
}
function tabData() {
  return [card('Penyimpanan data', 'Semua data (chat, pengaturan, API key) tersimpan di folder data/ pada perangkat ini. Salin folder itu untuk mencadangkan.',
    h('p', { class: 'mute' }, 'Tersimpan di perangkat ini, folder data/.')),
    card('Cadangan', 'Unduh semua data sebagai satu file zip, atau pulihkan dari file itu.',
      h('div', { class: 'stack' }, h('button', { type: 'button', class: 'btn p wide', onclick: () => backupData().catch((e) => toast(e.message)) }, 'Backup semua data'),
        h('button', { type: 'button', class: 'btn wide', onclick: restoreData }, 'Pulihkan data'))),
    card('Riwayat chat', null, h('button', { type: 'button', class: 'btn wide danger', onclick: async () => {
      if (!(await ask('Hapus SEMUA riwayat chat? Tindakan ini tidak bisa dibatalkan.', { ok: 'Hapus semua' }))) return;
      for (const ch of LIVE.values()) ch.deleted = true;
      await api('/chats', 'DELETE').catch((e) => toast(e.message));
      $('#settings').close(); newChat(); loadList();
    } }, 'Hapus semua riwayat chat')),
    card('Setel ulang pabrik', 'Mengembalikan Universe AI seperti baru pertama kali dipakai. Program unduhan harus diunduh lagi.',
      h('button', { type: 'button', class: 'btn wide danger', onclick: () => factoryReset().catch((e) => toast(e.message)) }, 'Reset Universe AI'))];
}
