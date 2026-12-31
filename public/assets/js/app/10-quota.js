// ---------- Kuota ----------
// Tiga sumber, selalu diberi label: header/saldo dari provider (nyata), atau batas yang diisi pengguna (dihitung dari pemakaian lewat Universe AI).
const QUO = { d: null, busy: false, draft: null, err: '', model: {}, tried: {}, probing: '' }, QW = {};
const QMET = { request: 'Permintaan', token: 'Token', input: 'Token masukan', output: 'Token keluaran', project: 'Token proyek', free: 'Permintaan model :free' };
const QWIN = { second: 'per detik', minute: 'per menit', hour: 'per jam', day: 'per hari', dayutc: 'per hari (UTC)', month: 'per bulan' };
const QPER = [['min', 'Per menit'], ['hour', 'Per jam'], ['24h', '24 jam terakhir (bergulir)'], ['day', 'Per hari, reset tengah malam (jam perangkat)'], ['dayutc', 'Per hari, reset 00.00 UTC'], ['7d', '7 hari terakhir (bergulir)'], ['30d', '30 hari terakhir (bergulir)'], ['month', 'Per bulan kalender']];
const QSCOPE = [['provider', 'Satu batas untuk semua model'], ['model', 'Satu model saja'], ['each', 'Tiap model punya batas sendiri']];
const QUNIT = [['token', 'Token'], ['request', 'Permintaan']];
const QPRE = [['1 jt token / 7 hari', { unit: 'token', limit: 1000000, period: '7d' }], ['100 rb token / hari', { unit: 'token', limit: 100000, period: 'day' }], ['1000 permintaan / hari (UTC)', { unit: 'request', limit: 1000, period: 'dayutc' }]];
const qT = (ms) => { if (!ms) return ''; const d = new Date(ms), t = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); return d.toDateString() === new Date().toDateString() ? t : d.toLocaleDateString([], { day: 'numeric', month: 'short' }) + ' ' + t; };
const qD = (min) => (min >= 1440 ? `${Math.round(min / 1440)} hari` : min >= 60 ? `${Math.floor(min / 60)} jam ${Math.round(min % 60)} menit` : `${Math.max(1, Math.round(min))} menit`);
const qCls = (p, warn) => (p >= 100 ? 'bad' : p >= warn ? 'warn' : '');
const qPer = (v) => QPER.find((x) => x[0] === v)?.[1] || v;
const qRedraw = () => { if (!QUO.draft && ['quota', 'providers'].includes(S.nav) && $('#settings').open) redraw(); };
async function quotaLoad(deep) {
  if (QUO.busy) return;
  QUO.busy = true;
  try { QUO.d = await api('/quota'); QUO.err = ''; } catch (e) { QUO.err = e.message; }
  QUO.busy = false; qRedraw();
  if (deep && QUO.d) for (const p of QUO.d.providers) if (p.canBalance) api('/quota/refresh', 'POST', { provider: p.id }).then((r) => { const i = QUO.d.providers.findIndex((x) => x.id === p.id); if (i >= 0) QUO.d.providers[i] = r; qRedraw(); }).catch(() => {});
}
function quotaWarn(pid) { // peringatan sebelum kirim; tidak memblokir, sekali per 10 menit per provider
  const q = QUO.d?.providers.find((x) => x.id === pid), warn = +S.cfg.settings.quota?.warnPct || 80;
  if (!q || Date.now() - (QW[pid] || 0) < 600000) return;
  const m = q.meters.filter((x) => x.scope === 'provider' || x.scope === 'each' || x.model === S.chat.model).sort((a, b) => b.pct - a.pct)[0];
  if (q.balance?.avail === false) { QW[pid] = Date.now(); toast('Saldo habis menurut API provider. Pesan tetap dikirim.'); }
  else if (m && m.pct >= warn) { QW[pid] = Date.now(); toast(`Kuota ${q.name} terpakai ${Math.round(m.pct)}%. Pesan tetap dikirim.`); }
}
const qLn = (...a) => h('div', { class: 'ql' }, ...a);
const qSrc = (title, ...kids) => h('div', { class: 'qs' }, h('h4', {}, title), ...kids);
function qMeter(m, warn) {
  const un = m.unit === 'request' ? 'permintaan' : 'token', lab = m.scope === 'provider' ? 'Semua model' : m.scope === 'each' ? m.model || 'Tiap model' : m.model;
  return h('div', { class: 'qm' }, h('div', { class: 'qt' }, h('span', {}, lab), h('b', {}, Math.round(m.pct) + '%')),
    h('div', { class: 'prog ' + qCls(m.pct, warn) }, h('i', { style: `width:${Math.min(100, m.pct)}%` })),
    h('small', {}, fmtN(Math.round(m.used)), ' / ', fmtN(m.limit), ' ', un, ' · ', qPer(m.period)),
    m.reset && h('small', {}, m.rolling ? 'Mulai longgar' : 'Reset', ' ', qT(m.reset)),
    m.etaMin != null && h('small', {}, 'Habis sekitar ', qD(m.etaMin), ' lagi (perkiraan dari laju 30 menit terakhir)'),
    m.unknown ? h('small', {}, m.unknown, ' panggilan tanpa data token tidak ikut dihitung') : '');
}
function qRow(r) {
  const n = (v) => Math.round(v).toLocaleString(uiGet().lang === 'en' ? 'en-US' : 'id-ID'); // angka penuh, tidak dibulatkan
  const win = { second: 1e3, minute: 6e4, hour: 36e5, day: 864e5, dayutc: 864e5 - ((r.at || 0) % 864e5), month: 30 * 864e5 }[r.period];
  const old = r.reset ? r.reset < Date.now() : !!(r.at && win && Date.now() - r.at > win); // sisa sudah basi: jendelanya lewat
  const val = r.left != null && !old ? ['sisa', ' ', n(r.left), ...(r.limit != null ? [' ', 'dari', ' ', n(r.limit)] : [])] : ['batas', ' ', r.limit != null ? n(r.limit) : '?'];
  return qLn(h('b', {}, QMET[r.metric] || r.metric), ...(r.period ? [' ', QWIN[r.period]] : []), ': ', ...val,
    ...(old ? [' · ', 'sudah reset'] : r.reset ? [' · ', 'reset', ' ', qT(r.reset)] : []));
}
const qPut = (o) => { const i = QUO.d.providers.findIndex((x) => x.id === o.id); if (i >= 0) QUO.d.providers[i] = o; };
async function quotaProbe(pid, model) {
  const k = pid + '|' + model;
  if (QUO.probing) return;
  QUO.probing = QUO.tried[k] = k; qRedraw();
  try { const o = await api('/quota/probe', 'POST', { provider: pid, model }); qPut(o); QUO.tried[k] = o.probeErr || k; } catch (e) { QUO.tried[k] = e.message; }
  QUO.probing = ''; qRedraw();
}
function qDetect(q, Q) { // batas yang terdeteksi untuk satu model
  const ids = [...new Set([...(provOf(q.id)?.models || []).filter(chatOk).map((m) => m.id), ...Object.keys(q.limits || {}).filter(Boolean)])];
  const cur = QUO.model[q.id] || (S.chat?.provider === q.id && S.chat.model) || Object.keys(q.limits || {})[0] || ids[0] || '';
  const L = q.limits?.[cur], k = q.id + '|' + cur, err = QUO.tried[k] && QUO.tried[k] !== k ? QUO.tried[k] : '';
  if (q.probe && cur && !QUO.tried[k] && !QUO.probing && !(L?.rows?.length && Date.now() - L.at < 3600000)) setTimeout(() => quotaProbe(q.id, cur));
  const out = [q.note && h('small', {}, q.note)];
  if (q.kind === 'qwen') out.push(field('Workspace ID (opsional)', h('input', { value: Q.workspace?.[q.id] || '', autocomplete: 'off', onchange: (e) => { (Q.workspace ||= {})[q.id] = e.target.value.trim(); delete QUO.tried[k]; saveCfg(); flushCfg().then(() => quotaProbe(q.id, cur)); } }), 'Isi bila batas tidak terbaca. Ada di konsol Model Studio (region Singapura).'));
  if (ids.length > 1) out.push(field('Model', sel(ids.map((i) => [i, i]), cur, (v) => { QUO.model[q.id] = v; redraw(); }, 'Model')));
  if (!cur) out.push(qLn('Belum ada model. Ambil daftar model di halaman provider.'));
  for (const r of L?.rows || []) out.push(qRow(r));
  if (L?.retryAt > Date.now()) out.push(h('p', { class: 'mute warn' }, 'Kena batas. Bisa dicoba lagi pukul', ' ', qT(L.retryAt)));
  else if (L?.hit) out.push(h('small', {}, 'Terakhir kena batas', ' ', qT(L.hit)));
  if (L?.rows?.length) out.push(h('small', {}, 'Dibaca ', qT(L.at)));
  if (err) out.push(h('p', { class: 'mute warn' }, 'Batas tidak terbaca:', ' ', err));
  if (QUO.probing === k) out.push(h('p', { class: 'mute' }, 'Mendeteksi…'));
  else if (q.probe && cur) out.push(h('button', { type: 'button', class: 'btn sm', onclick: () => quotaProbe(q.id, cur) }, 'Cek ulang'), q.probe === 'call' && h('small', {}, 'Deteksi memakai satu permintaan sangat kecil, otomatis paling sering sekali per jam.'));
  return qSrc('Batas terdeteksi', ...out);
}
function qForm(q, Q) {
  const D = QUO.draft, ms = (provOf(q.id)?.models || []).filter(chatOk).map((m) => [m.id, m.id]);
  if (D.scope === 'model' && !D.model) D.model = ms[0]?.[0] || '';
  const save = () => {
    if (!(+D.limit > 0)) return toast('Isi batas lebih dari 0.');
    if (D.scope === 'model' && !D.model) return toast('Pilih model dulu.');
    const r = { id: D.id || uid(), provider: D.pid, scope: D.scope, model: D.scope === 'model' ? D.model : '', unit: D.unit, limit: +D.limit, period: D.period }, i = Q.rules.findIndex((x) => x.id === r.id);
    if (i >= 0) Q.rules[i] = r; else Q.rules.push(r);
    QUO.draft = null; saveCfg(); redraw(); flushCfg().then(() => quotaLoad());
  };
  return h('div', { class: 'qf' }, h('div', { class: 'chips' }, ...QPRE.map(([t, v]) => h('button', { type: 'button', class: 'chip', onclick: () => { Object.assign(D, v); redraw(); } }, t))),
    field('Berlaku untuk', sel(QSCOPE, D.scope, (v) => { D.scope = v; redraw(); }, 'Berlaku untuk')),
    D.scope === 'model' && field('Model', ms.length ? sel(ms, D.model, (v) => { D.model = v; }, 'Model') : h('p', { class: 'mute' }, 'Belum ada model. Ambil daftar model di halaman provider.')),
    field('Satuan', sel(QUNIT, D.unit, (v) => { D.unit = v; }, 'Satuan')),
    field('Batas', h('input', { type: 'number', min: '1', inputmode: 'numeric', value: D.limit || '', placeholder: 'mis. 1000000', oninput: (e) => { D.limit = e.target.value; } }), 'Angka penuh tanpa titik, mis. 1000000 untuk 1 juta.'),
    field('Periode', sel(QPER, D.period, (v) => { D.period = v; }, 'Periode'), 'Bergulir = dihitung mundur dari sekarang. Pilih periode yang sama dengan aturan di paket provider Anda.'),
    h('div', { class: 'actions' }, h('button', { type: 'button', class: 'btn p', onclick: save }, 'Simpan'), h('button', { type: 'button', class: 'btn', onclick: () => { QUO.draft = null; redraw(); } }, 'Batal')));
}
function qCard(q, Q) {
  const p = provOf(q.id) || { name: q.name }, warn = +Q.warnPct || 80, B = q.balance, rules = Q.rules.filter((r) => r.provider === q.id);
  const box = h('section', { class: 'qc' }, h('div', { class: 'qh' }, badge(family(p)), h('b', {}, p.name || q.name), q.meters.length ? h('span', { class: 'qp ' + qCls(q.maxPct, warn) }, Math.round(q.maxPct) + '%') : ''));
  if (q.kind) box.append(qDetect(q, Q));
  if (B) box.append(qSrc('Dari API provider', ...(B.rows || []).map(qRow), ...(B.lines || []).map((t) => qLn(t)), B.err && qLn('Saldo tidak terbaca: ', B.err), B.avail === false && h('p', { class: 'mute warn' }, 'Saldo habis'), B.verified === false && h('small', {}, 'Format tanggapan provider ini belum diverifikasi dengan akun nyata.'), h('small', {}, 'Dibaca ', qT(B.at))));
  else if (q.canBalance) box.append(qSrc('Dari API provider', h('button', { type: 'button', class: 'btn sm', onclick: (e) => { e.target.disabled = true; api('/quota/refresh', 'POST', { provider: q.id }).then((r) => { const i = QUO.d.providers.findIndex((x) => x.id === q.id); if (i >= 0) QUO.d.providers[i] = r; qRedraw(); }).catch((er) => { e.target.disabled = false; toast(er.message); }); } }, 'Baca saldo')));
  if (q.meters.length) box.append(qSrc('Batas yang Anda isi (dihitung dari pemakaian lewat Universe AI)', ...q.meters.map((m) => qMeter(m, warn))));
  if (!q.kind && !B && !q.meters.length) box.append(h('p', { class: 'mute' }, q.canBalance ? 'Saldo belum terbaca. Tekan Baca saldo, atau isi batas dari paket Anda supaya Universe AI bisa menghitung dan memperingatkan.' : 'Belum diatur. Provider ini tidak melaporkan sisa kuota, jadi isi batas dari paket Anda supaya Universe AI bisa menghitung dan memperingatkan.'));
  for (const r of rules) box.append(h('div', { class: 'qr' }, h('span', {}, r.scope === 'model' ? r.model : r.scope === 'each' ? 'Tiap model' : 'Semua model', ' · ', fmtN(+r.limit), ' ', r.unit === 'request' ? 'permintaan' : 'token', ' · ', qPer(r.period)),
    h('div', {}, h('button', { type: 'button', class: 'btn sm', onclick: () => { QUO.draft = { ...r, pid: q.id }; redraw(); } }, 'Ubah'),
      h('button', { type: 'button', class: 'btn sm', onclick: async () => { if (!(await ask('Hapus batas ini?', { ok: 'Hapus' }))) return; Q.rules.splice(Q.rules.indexOf(r), 1); saveCfg(); redraw(); flushCfg().then(() => quotaLoad()); } }, 'Hapus'))));
  if (QUO.draft?.pid === q.id) box.append(qForm(q, Q));
  else box.append(h('button', { type: 'button', class: 'btn sm', onclick: () => { QUO.draft = { pid: q.id, scope: 'provider', model: '', unit: 'token', limit: '', period: 'day' }; redraw(); } }, 'Tambah batas'));
  const u = q.usage, tk = (x) => fmtN(x.in + x.out);
  box.append(qSrc('Pemakaian lewat Universe AI', qLn('Hari ini: ', tk(u.today), ' token, ', u.today.req, ' permintaan'), qLn('7 hari: ', tk(u.d7), ' token, ', u.d7.req, ' permintaan'), qLn('30 hari: ', tk(u.d30), ' token, ', u.d30.req, ' permintaan'),
    u.d30.nu ? h('small', {}, u.d30.nu, ' panggilan tanpa data token dari provider (30 hari)') : '', q.models.length ? h('small', {}, 'Terbanyak (7 hari): ', q.models.slice(0, 3).map((m) => `${m.model} ${fmtN(m.in + m.out)}`).join(', ')) : ''));
  return box;
}
function pageQuota() {
  const Q = (S.cfg.settings.quota ||= { rules: [], warnPct: 80 });
  Q.rules ||= [];
  if (!QUO.d && !QUO.busy) quotaLoad(true);
  const out = [about('Sisa kuota dibaca langsung dari provider bila provider menyediakannya. Bila tidak, isi batas dari paket Anda; Universe AI menghitung pemakaiannya dari panggilan yang lewat Universe AI. Pemakaian di luar Universe AI (aplikasi lain, situs provider) tidak terlihat, jadi hitungan bisa lebih kecil dari yang sebenarnya.'),
    h('section', { class: 'sec' }, field('Peringatan di (%)', bind(Q, 'warnPct', { type: 'number', min: '10', max: '100', inputmode: 'numeric' }), 'Bar kuota berubah kuning di angka ini. Berlaku untuk semua provider. Bawaan 80.'),
      h('button', { type: 'button', class: 'btn wide', onclick: () => quotaLoad(true) }, 'Segarkan'))];
  if (QUO.err) out.push(h('p', { class: 'mute warn' }, 'Gagal memuat kuota: ', QUO.err));
  if (!QUO.d) return [...out, h('p', { class: 'mute' }, 'Memuat…')];
  const mine = QUO.d.providers.filter((q) => q.id === S.edit);
  if (!mine.length) out.push(h('p', { class: 'mute' }, 'Belum ada data kuota untuk provider ini. Tekan Segarkan.'));
  for (const q of mine) out.push(qCard(q, Q));
  return out;
}
function tabDev() {
  const d = (S.cfg.settings.dev ||= { log: true, content: false }), info = h('p', { class: 'mute' }, 'Memuat…');
  const load = () => api('/dev/info').then((r) => { info.textContent = `Versi ${r.version}. Log: ${r.files.length} berkas, ${(r.total / 1024).toFixed(0)} KB (disimpan 14 hari di data/dev/).`; }).catch((e) => { info.textContent = 'Gagal memuat info: ' + e.message; });
  load();
  const dl = (label, href, ic) => h('a', { class: 'btn', href, download: '' }, label);
  return [about('Semua yang Anda lakukan di Universe AI dicatat di perangkat ini saja (halaman, tombol, permintaan ke server, panggilan model, alat Incode, galat). Tidak ada yang dikirim ke mana pun. Kunci API selalu disamarkan. Untuk melaporkan masalah pada satu jawaban, pakai ikon bendera di bawah jawaban itu.'),
    card('Pencatatan', null, info, check(d, 'log', 'Catat aktivitas', 'Matikan bila tidak ingin ada log.'),
      check(d, 'content', 'Sertakan isi pesan dan berkas di log', 'Mati: log hanya memuat cuplikan pendek (maks. 160 karakter). Nyalakan hanya saat mencari bug yang butuh isi lengkap.')),
    card('Laporan', null, h('div', { class: 'stack' }, dl('Unduh log (zip)', '/api/dev/export'), dl('Unduh log + riwayat chat', '/api/dev/export?chats=1'),
      h('button', { class: 'btn danger', type: 'button', onclick: async () => { if (!(await ask('Hapus semua log pengembang?', { ok: 'Hapus' }))) return; await api('/dev/log', 'DELETE').catch((e) => toast(e.message)); load(); } }, 'Hapus log')))];
}
