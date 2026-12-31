// ---------- pemilih model ----------
S.pk = { busy: {}, err: {} };
// Kesimpulan harga, hanya dari bukti uji.
const priceWhy = (s) => (s.free === true ? 'Gratis: uji berhasil tanpa biaya.'
  : s.free === 'limited' ? (s.ok && s.listPaid ? 'Gratis tapi terbatas: di daftar harga tertulis berbayar, tetapi uji berhasil (kuota gratis atau paket langganan Anda).' : s.ok ? 'Terbatas: bisa dipakai, tetapi ada batas pemakaian.' : 'Terbatas: batas pemakaian sedang habis. Uji lagi nanti.')
    : s.free === false ? (s.ok ? 'Berbayar: bisa dipakai, biaya terpotong dari akun Anda.' : 'Berbayar: provider menolak karena saldo atau paket.')
      : s.kind === 'terms' ? 'Perlu persetujuan ketentuan model di situs provider, lalu uji lagi. Ini bukan soal bayar.'
        : s.kind === 'access' ? 'Terkunci: akun atau API key Anda tidak punya akses ke model ini.'
          : s.kind === 'unsupported' ? 'Tidak didukung: model ini butuh cara panggil yang belum ada di Universe AI (mis. Live atau klasifikasi), jadi tidak masuk pilihan chat.'
          : s.kind === 'gone' ? 'Model ini tidak tersedia di provider, jadi disembunyikan dari daftar.' : 'Belum pasti: uji gagal karena sebab lain, bukan bukti soal harga.');
// Kesimpulan lengkap satu hasil scan: harga, lalu kemampuan yang terbukti, ditolak, dan belum sempat diuji.
const conclusion = (s) => {
  const group = (label, list) => !!list?.length && h('div', { class: 'cgrp' }, h('span', { class: 'mute' }, label), ...list.map((c) => h('span', { class: 'tag' }, CAPL[c] || c)));
  const textOnly = s.ok && s.caps?.filter((c) => c !== 'think').join() === 'text' && !s.unknown?.length;
  return h('div', { class: 'concl' }, h('p', {}, priceWhy(s)), textOnly && h('p', {}, h('strong', {}, 'Kemampuan: model bahasa/teks.')),
    s.ok && group('Bisa', s.caps), group('Tidak bisa', s.no), group('Belum pasti', s.unknown));
};
const testRows = (s) => !!s.tests?.length && h('ul', { class: 'tests' }, ...s.tests.map((x) => h('li', { class: x.r }, h('b', {}, CAPL[x.cap] || x.cap), h('span', { class: 'mute' }, x.n), x.say && h('small', { class: 'raw' }, x.say))));
const tags = (p, m) => {
  const [txt, cls] = priceTag(m), t = (x) => h('span', { class: 'tag' }, x), s = m.scan;
  const tip = !s ? 'Tekan Scan model di Pengaturan > Provider.' : priceWhy(s);
  return h('span', { class: 'tags' }, m.cls && t(CLS[m.cls]), m.local && m.think && t(CAPL.think), scanKind(m) && h('span', { class: 'tag ' + cls, title: tip }, txt), s?.ok ? (s.caps || []).map((c) => t(CAPL[c] || c)) : (!s || kindOf(m) !== 'text') && t(capLabel(m))); // yang gagal diuji tidak diberi label kemampuan
};
const inUse = (p, m) => S.chat.provider === p.id && S.chat.model === m.id && !S.imgMode;
// Satu klik = pakai untuk chat. Model gambar dan suara tidak muncul di sini; keduanya dipilih di Pengaturan > Media.
function useModel(p, m) {
  const c = S.chat, st = S.cfg.settings;
  c.provider = st.provider = p.id; c.model = st.model = m.id; setImgMode(false);
  saveCfg(); saveChat(); renderBar(); renderMsgs(); $('#picker').close();
}
async function refreshModels(p) {
  S.pk.busy[p.id] = true; delete S.pk.err[p.id]; drawPicker();
  try {
    mergeModels(p, (await api('/models', 'POST', { id: p.id })).models);
    if (S.chat.provider === p.id && !S.chat.model && firstText(p)) S.chat.model = S.cfg.settings.model = firstText(p);
    saveCfg(); renderBar(); renderMsgs();
  } catch (e) { S.pk.err[p.id] = e.message; }
  S.pk.busy[p.id] = false; drawPicker();
}
function drawPicker() {
  const q = $('#pq').value.trim().toLowerCase(), ps = S.cfg.providers, out = [];
  for (const p of ps) {
    const all = (p.models || []).filter((m) => isOn(m) && chatOk(m));
    const ms = all.filter((m) => (!q || `${p.name} ${m.id}`.toLowerCase().includes(q))).sort((a, b) => a.id.localeCompare(b.id));
    const head = h('div', { class: 'pg' }, badge(family(p)), h('strong', {}, p.name || p.id), h('span', { class: 'mute' }, S.pk.busy[p.id] ? 'mengambil daftar…' : `${ms.length} dari ${all.length} aktif`), h('span', { class: 'grow' }),
      iconBtn('gear', 'Pilih model yang dipakai', () => { S.edit = p.id; $('#picker').close(); openSettings('provider'); }), p.id !== 'local' && iconBtn('refresh', 'Ambil ulang daftar model', () => refreshModels(p)));
    const g = [];
    if (S.pk.err[p.id]) g.push(h('p', { class: 'err' }, 'Gagal mengambil daftar model: ' + S.pk.err[p.id]));
    else if (!all.length && !S.pk.busy[p.id]) g.push(h('p', { class: 'mute pad' }, (p.models || []).some(chatOk) ? 'Belum ada model aktif. Tekan ikon pengaturan di atas untuk memilih model yang dipakai.' : 'Belum ada daftar model. Tekan ikon segarkan, atau ketik nama model di kolom cari.'));
    for (const m of ms) {
      g.push(h('button', { type: 'button', class: 'mrow' + (inUse(p, m) ? ' on' : ''), onclick: () => useModel(p, m) },
        badge(family(p, m.id)), h('span', { class: 'id' }, m.id), tags(p, m), inUse(p, m) ? h('i', { class: 'use', html: svg('check') }) : ''));
    }
    out.push(h('section', { class: 'pgrp' }, head, h('div', { class: 'pm' }, g)));
  }
  const raw = $('#pq').value.trim(), cur = provOf(S.chat.provider) || ps[0];
  if (raw && cur && !ps.some((p) => (p.models || []).some((m) => m.id === raw))) {
    out.push(h('button', { type: 'button', class: 'mrow', onclick: async () => { const m = await addChatModel(cur, raw); if (m) useModel(cur, m); } }, h('span', { class: 'id' }, `Pakai "${raw}" di ${cur.name || cur.id}`)));
  }
  $('#plist').replaceChildren(...out);
}
// Nama model yang diketik sendiri: hanya model teks yang boleh masuk pilihan chat.
async function addChatModel(p, raw, extra = {}) {
  let m;
  try { m = (await api('/models', 'POST', { ids: [raw] })).models[0]; } catch (e) { return void toast(e.message); }
  if (['image', 'audio', 'embedding', 'video'].includes(m.kind)) return void toast(`${raw} adalah model ${KINDS[m.kind].toLowerCase()}. Model gambar dan suara dipilih di Pengaturan > Media.`);
  m = { ...m, ...extra, kind: 'text', on: true, manual: true }; // diketik sendiri = dipakai untuk chat
  (p.models ||= []).push(m); saveCfg();
  return m;
}
function placePicker() { // kotak kecil di atas tombol model, bukan layar penuh
  const d = $('#picker'), r = $('#pick').getBoundingClientRect(), w = Math.min(440, innerWidth - 24);
  Object.assign(d.style, { width: w + 'px', left: Math.max(12, Math.min(r.left, innerWidth - w - 12)) + 'px', top: 'auto', bottom: Math.max(12, innerHeight - r.top + 8) + 'px', maxHeight: Math.max(240, Math.min(560, r.top - 20)) + 'px' });
}
function openPicker() {
  if (!S.cfg.providers.length) return openSettings('providers');
  $('#pq').value = ''; drawPicker(); $('#picker').showModal(); placePicker();
  if (matchMedia('(pointer: coarse)').matches) $('#picker').focus(); // di ponsel jangan langsung membuka keyboard
  S.cfg.providers.filter((p) => !p.models?.length).forEach(refreshModels); // provider tanpa daftar: ambil otomatis
}

// ---------- playground: uji model sebelum masuk pilihan chat ----------
// Alasan gagal dibuat ramah dari pesan error provider. Ini bukti dari satu panggilan, bukan tagihan: biaya sebenarnya tetap dicek di dashboard provider.
function diagnose(err) {
  const has = (r) => r.test(err);
  if (has(/location is not supported|not available in your (country|region)|unsupported (country|region)/i)) return 'Wilayah Anda tidak didukung provider ini. Coba VPN atau provider lain.';
  if (has(/insufficient_quota|exceeded your current quota|check your plan and billing|out of credits|credits? (have been )?(exhausted|depleted)|no credits|negative balance/i)) return 'Kuota atau saldo akun habis. Isi saldo atau tunggu kuota di-reset.';
  if (has(/terms[ _]acceptance|accept the terms|requires terms/i)) return 'Perlu persetujuan ketentuan model di situs provider (oleh admin akun). Bukan masalah pembayaran.';
  if (has(/per day|daily|\bRPD\b|\bTPD\b|requests per day|tokens per day/i) && has(/HTTP 429|rate|limit|quota/i)) return 'Batas pemakaian harian habis. Biasanya di-reset besok.';
  if (has(/context.{0,20}(length|window)|maximum.{0,20}tokens|too long|too many tokens|reduce the length/i)) return 'Input melebihi batas token (konteks) model ini. Persingkat pesan atau pakai model dengan konteks lebih besar.';
  if (has(/overloaded|HTTP 529/i)) return 'Server model sedang penuh. Coba lagi beberapa saat.';
  if (has(/limit:\s*0\b/i)) return 'Tidak ada kuota gratis untuk model ini di akun Anda. Kemungkinan model berbayar.';
  if (has(/HTTP 429|rate.?limit/i) && !has(/insufficient/i)) return 'Batas pemakaian tercapai (per menit atau per hari). Tunggu lalu coba lagi. Model gratis terbatas memang punya batas.'; // pesan limit sering menyebut "billing"
  if (has(/HTTP 402|insufficient|credit|balance|payment|billing/i)) return 'Perlu saldo atau paket berbayar. Model ini tidak gratis untuk akun Anda.';
  if (has(/HTTP 40[13]|unauthori[sz]ed|invalid.*key|api key|permission/i)) return 'API key salah, atau akun Anda tidak punya akses ke model ini.';
  if (has(/HTTP 429|rate.?limit|too many|quota|exhausted/i)) return 'Batas pemakaian tercapai (per menit atau per hari). Tunggu lalu coba lagi. Model gratis terbatas memang punya batas.';
  if (has(/HTTP 404|not found|does not exist|no such model|model_not_found/i)) return 'Model tidak ditemukan di provider ini. Periksa nama modelnya.';
  if (has(/HTTP 400|not a chat|not support|unsupported|only support|modalit/i)) return 'Model ini kemungkinan bukan model chat teks, atau tidak menerima permintaan chat biasa.';
  if (has(/HTTP 5\d\d/)) return 'Provider sedang bermasalah. Coba lagi nanti.';
  if (has(/fetch failed|ECONN|ENOTFOUND|EAI_AGAIN|timeout|network/i)) return 'Tidak bisa menghubungi provider. Periksa Base URL dan koneksi internet.';
  return 'Gagal. Lihat pesan dari provider di bawah.';
}
const fmtN = (n) => (n >= 1e6 ? +(n / 1e6).toFixed(1) + 'M' : n >= 1e3 ? +(n / 1e3).toFixed(n >= 1e4 ? 0 : 1) + 'k' : String(n));
const shortMsg = (err) => { const j = err.match(/"message"\s*:\s*"((?:[^"\\]|\\.)*)"/), s = (j ? j[1].replace(/\\n/g, ' ').replace(/\\"/g, '"') : err.replace(/^HTTP \d+[^—]*—\s*/, '')).replace(/\s+/g, ' ').trim(); return s.length > 150 ? s.slice(0, 147) + '…' : s; };
// Batas token: ukuran konteks dan output dari daftar model, serta batas dan sisa pemakaian dari header provider saat scan. Yang tidak dilaporkan provider tidak ditampilkan.
const limInfo = (m) => {
  const l = m.scan?.lim || {}, a = [];
  if (m.ctx) a.push('Konteks ' + fmtN(m.ctx)); if (m.out) a.push('Output maks ' + fmtN(m.out));
  if (l.rpm) a.push('Batas ' + fmtN(l.rpm) + ' permintaan'); if (l.tpm) a.push(fmtN(l.tpm) + ' token');
  if (l.tpmLeft != null) a.push('sisa ' + fmtN(l.tpmLeft) + ' token'); else if (l.rpmLeft != null) a.push('sisa ' + fmtN(l.rpmLeft) + ' permintaan');
  return a.length ? h('small', { class: 'lim', title: 'Menurut data provider. Periode batas (per menit atau per hari) mengikuti aturan provider.' }, a.join(' · ')) : '';
};
const whyInfo = (m) => (m.scan && !m.scan.ok && m.scan.err ? h('small', { class: 'why' }, diagnose(m.scan.err) + (m.scan.lim?.retry ? ` Coba lagi sekitar ${m.scan.lim.retry} detik.` : ''), h('span', { class: 'raw' }, 'Provider: ' + shortMsg(m.scan.err))) : '');
function openPlay(p, id0 = '', onDone = () => {}) {
  const d = h('dialog', { id: 'play', 'aria-label': 'Uji model', tabindex: '-1' }), st = { ac: null, busy: false, stopped: false };
  const mid = h('input', { value: id0, placeholder: 'nama model', autocapitalize: 'off', spellcheck: 'false', 'aria-label': 'Nama model' });
  const prompt = h('textarea', { rows: '2', 'aria-label': 'Prompt uji' }); prompt.value = 'Halo! Jawab dengan satu kalimat singkat.';
  const out = h('div', { class: 'pout', 'aria-live': 'polite' }), verdict = h('div', { class: 'verdict', role: 'status' }), res = h('div'), raw = h('details', { class: 'adv', hidden: true }), acts = h('div', { class: 'row' });
  const go = h('button', { type: 'button', class: 'btn p', onclick: () => (st.busy ? ((st.stopped = true), st.ac.abort()) : run()) }, 'Uji');
  const find = () => (p.models || []).find((x) => x.id === mid.value.trim());
  const kindNow = () => scanKind(find() || { kind: 'text' }) || 'text';
  const msgBox = field('Pesan uji', prompt, 'Pesan Anda dikirim dulu, lalu model diuji dengan bahan di folder scan/. Beberapa panggilan kecil; memakai kuota atau saldo sesuai paket Anda.');
  const shape = () => { msgBox.hidden = out.hidden = kindNow() !== 'text'; }; // model gambar dan suara tidak menerima pesan teks
  mid.onchange = shape;
  async function run() {
    const id = mid.value.trim();
    if (!id) return mid.focus();
    const kind = kindNow(); shape();
    st.busy = true; st.stopped = false; st.ac = new AbortController(); go.textContent = 'Hentikan';
    out.textContent = ''; verdict.className = 'verdict'; verdict.textContent = 'Menguji…'; res.replaceChildren(); raw.hidden = true; acts.replaceChildren();
    const done = () => { st.busy = false; go.textContent = 'Uji lagi'; };
    await flushCfg(); // provider memakai pengaturan yang baru saja diubah (mis. API key)
    const t0 = performance.now(); let text = '', think = false, err = '', first = 0;
    if (kind === 'text') {
      try {
        await chatCall({ provider: p.id, model: id, system: '', stream: true, params: {}, messages: [{ role: 'user', content: prompt.value.trim() || 'Halo' }] }, (e) => {
          if (e.t === 'text' || e.t === 'think') first ||= performance.now() - t0;
          if (e.t === 'text') text += e.v; else if (e.t === 'think') think = true; else if (e.t === 'error') err = e.v;
          out.textContent = text || (think ? 'Berpikir…' : '');
          if (text.length > 600) st.ac.abort(); // cukup sebagai bukti; hemat kuota
        }, st.ac.signal);
      } catch (e) { if (e.name !== 'AbortError') err = e.message; }
      if (st.stopped) { done(); verdict.textContent = 'Dihentikan.'; return; }
    }
    verdict.textContent = 'Menguji dengan bahan di folder scan/…';
    st.ac = new AbortController();
    let r;
    try { // shortcut: Hentikan hanya berhenti menunggu; panggilan yang sudah jalan di server selesai sendiri
      r = await Promise.race([api('/scan', 'POST', { provider: p.id, model: id, kind }), new Promise((_, no) => st.ac.signal.addEventListener('abort', () => no(new Error('Dihentikan.'))))]);
    } catch (e) { done(); verdict.textContent = e.message; return; }
    done();
    if (r.skipped) { verdict.textContent = 'Tidak diuji: ' + (r.missing || []).join('; '); return; }
    const m = find();
    verdict.className = 'verdict ' + (r.ok ? 'ok' : 'bad');
    verdict.textContent = !r.ok ? diagnose(r.err || '') : first ? `Berfungsi · balasan pertama ${(first / 1000).toFixed(1)} dtk` : 'Berfungsi';
    res.replaceChildren(conclusion(r), testRows(r) || '');
    if (r.err || err) { raw.replaceChildren(h('summary', {}, 'Pesan dari provider'), h('pre', { class: 'code' }, r.err || err)); raw.hidden = false; }
    if (m) { m.scan = r; m.test = { ok: r.ok, at: Date.now() }; saveCfg(); renderBar(); onDone(); }
    if (r.ok && kind === 'text' && r.caps?.includes('text')) {
      const have = find();
      acts.replaceChildren(have && isOn(have) ? h('span', { class: 'mute' }, 'Sudah ada di pilihan chat.') : h('button', { type: 'button', class: 'btn', onclick: async (e) => {
        e.target.disabled = true;
        if (have) have.on = true, saveCfg(); else if (!(await addChatModel(p, id, { test: { ok: true, at: Date.now() }, scan: r }))) return (e.target.disabled = false);
        saveCfg(); renderBar(); onDone(); acts.replaceChildren(h('span', { class: 'mute' }, 'Ditambahkan ke pilihan chat.'));
      } }, 'Tambahkan ke pilihan chat'));
    }
  }
  d.append(h('div', { class: 'dh' }, h('strong', {}, 'Uji model'), h('span', { class: 'mute' }, p.name || p.id), h('span', { class: 'grow' }), iconBtn('x', 'Tutup', () => d.close())),
    h('div', { class: 'db' }, field('Model', mid), msgBox, go, out, verdict, res, raw, acts));
  d.addEventListener('close', () => { st.ac?.abort(); d.remove(); });
  shape(); document.body.append(d); d.showModal();
  if (id0) run();
}
