'use strict';
// Halaman "File" (file manajer bawaan) dan "Model lokal". Memakai helper dari app.js; dimuat sebelum app.js.

const fsize = (n) => (n >= 1 << 30 ? (n / (1 << 30)).toFixed(1) + ' GB' : n >= 1 << 20 ? (n / (1 << 20)).toFixed(1) + ' MB' : n >= 1024 ? Math.round(n / 1024) + ' KB' : n + ' B');
const extOf = (n) => (/\.([^./]+)$/.exec(n)?.[1] || '').toLowerCase();
const rawUrl = (p) => '/api/files/raw?path=' + enc(p);

// ---------- File ----------
const FM = { data: null, err: '', busy: false, clip: null, pick: null, q: '' }; // pick = { ext, fn }: hanya lihat dan cari format itu

// Pindah folder tidak menambah riwayat: tombol back selalu keluar dari File, naik folder lewat jalur di atas daftar.
async function fmLoad(path, q = '') {
  FM.busy = true; FM.err = ''; FM.q = q;
  try { FM.data = await api(`/files?path=${enc(path || '')}&ext=${FM.pick?.ext || ''}&q=${enc(q)}`); }
  catch (e) { FM.err = e.message; }
  FM.busy = false;
  if (S.nav === 'files') redraw();
}
async function fmOp(op, src, dst, name) {
  try { await api('/files/op', 'POST', { op, src, dst, name }); } catch (e) { toast(e.message); return false; }
  await fmLoad(FM.data?.path);
  return true;
}
async function fmPaste() {
  const c = FM.clip;
  if (!c) return;
  FM.clip = null;
  toast(c.op === 'move' ? 'Memindahkan…' : 'Menyalin…');
  if (await fmOp(c.op, c.src, FM.data.path)) toast(c.op === 'move' ? 'Dipindahkan' : 'Disalin'); else { FM.clip = c; redraw(); }
}
function fmPreview(it) {
  const e = extOf(it.name), url = rawUrl(it.path), box = h('div', { class: 'fm-view' });
  const d = h('dialog', { class: 'fm-dlg', 'aria-label': 'Pratinjau' }, h('div', { class: 'fm-head' }, h('b', { class: 'raw' }, it.name), iconBtn('x', 'Tutup', () => d.close())),
    h('p', { class: 'mute' }, fsize(it.size)), box);
  d.addEventListener('close', () => d.remove());
  const fail = (t) => box.replaceChildren(h('p', { class: 'mute' }, t));
  if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'svg'].includes(e)) box.append(h('img', { src: url, alt: it.name, onerror: () => fail('Gambar tidak bisa ditampilkan.') }));
  else if (['mp3', 'wav', 'ogg', 'm4a', 'opus'].includes(e)) box.append(h('audio', { src: url, controls: true }));
  else if (['mp4', 'webm', 'mkv'].includes(e)) box.append(h('video', { src: url, controls: true, playsinline: true }));
  else if (e === 'pdf') box.append(h('a', { class: 'btn wide', href: url, target: '_blank', rel: 'noopener' }, 'Buka PDF'));
  else {
    fail('Memuat…');
    fetch(url).then(async (r) => {
      if (!r.ok) return fail(r.status === 415 ? 'Tidak ada pratinjau untuk jenis file ini.' : (await r.json().catch(() => ({}))).error || 'Gagal memuat.');
      const t = await r.text();
      box.replaceChildren(h('pre', {}, t), it.size > 200 << 10 ? h('p', { class: 'mute' }, 'Hanya 200 KB pertama yang ditampilkan.') : '');
    }).catch((x) => fail(x.message));
  }
  document.body.append(d); d.showModal();
}
function fmMenu(it) {
  const acts = [!it.dir && ['view', 'Pratinjau'], ['move', 'Pindahkan'], ['copy', 'Salin'], ['rename', 'Ubah nama'], ['delete', 'Hapus']].filter(Boolean);
  sheet(it.name, acts, '', async (v) => {
    if (v === 'view') return fmPreview(it);
    if (v === 'move' || v === 'copy') { FM.clip = { op: v, src: it.path, name: it.name }; return redraw(); }
    if (v === 'rename') { const n = await ask('Nama baru', { input: it.name }); if (n && n !== it.name) await fmOp('rename', it.path, '', n); return; }
    if (await ask(`Hapus ${it.name}? Tidak bisa dikembalikan.`, { ok: 'Hapus' })) await fmOp('delete', it.path);
  });
}
const FM_TYPES = { image: 'png jpg jpeg gif webp bmp svg', volume: 'mp3 wav ogg m4a opus', video: 'mp4 webm mkv', code: 'js ts go py sh json html css md yml yaml toml xml c cpp h java rs', db: 'zip tar gz bz2 xz 7z rar apk', cpu: 'gguf onnx ort cact weights tflite' };
const fmIcon = (it) => (it.dir ? 'folder' : Object.keys(FM_TYPES).find((k) => FM_TYPES[k].split(' ').includes(extOf(it.name))) || 'file');
const fmDate = (ms) => new Date(ms).toLocaleDateString(uiGet().lang === 'en' ? 'en' : 'id', { day: 'numeric', month: 'short', year: 'numeric' });
// Jalur yang bisa diketuk: tiap bagian langsung ke folder itu. Awalnya Home atau Penyimpanan HP.
function fmCrumbs(d) {
  const home = d.shortcuts[0].path, sd = '/storage/emulated/0';
  const [base, label] = [[home, 'Home'], [sd, 'Penyimpanan HP']].find(([p]) => d.path === p || d.path.startsWith(p + '/')) || ['', ''];
  const parts = d.path.slice(base.length).split('/').filter(Boolean);
  const list = [...(base ? [[label, base]] : []), ...parts.map((n, i) => [n, `${base}/${parts.slice(0, i + 1).join('/')}`])];
  const nav = h('nav', { class: 'fx-path', 'aria-label': 'Lokasi' }, list.flatMap(([n, p], i) => [i ? h('i', { html: svg('next') }) : '',
    h('button', { type: 'button', class: (i === list.length - 1 ? 'on ' : '') + (base && !i ? '' : 'raw'), onclick: () => fmLoad(p) }, n)]));
  setTimeout(() => { nav.scrollLeft = nav.scrollWidth; });
  return nav;
}
function pageFiles() {
  const d = FM.data;
  if (!d) {
    if (!FM.busy && !FM.err) fmLoad();
    return [h('p', { class: 'mute' }, FM.err || 'Memuat…'), FM.err && h('button', { class: 'btn', type: 'button', onclick: () => fmLoad() }, 'Coba lagi')];
  }
  const open = (it) => {
    if (it.dir) return fmLoad(it.path);
    if (FM.pick) { const f = FM.pick.fn; FM.pick = null; nav('local'); return f(it.path); }
    fmPreview(it);
  };
  const info = (it) => [it.dir ? h('span', {}, 'Folder') : h('span', { class: 'raw' }, fsize(it.size)), ' · ', h('span', { class: 'raw' }, it.rel && it.rel !== it.name ? it.rel : fmDate(it.mtime))];
  const body = (it) => [h('span', { class: 'fx-ic' + (it.dir ? ' dir' : '') }, ico(fmIcon(it))), h('span', { class: 'tx' }, h('b', { class: 'raw' }, it.name), h('small', {}, ...info(it)))];
  const item = (it) => FM.pick?.multi && !it.dir ? h('label', { class: 'fm-row fm-main' }, body(it),
    h('input', { type: 'checkbox', checked: FM.pick.sel.has(it.path), onchange: (e) => pickToggle(it.path, e.target.checked) })) : h('div', { class: 'fm-row' },
    h('button', { type: 'button', class: 'fm-main', onclick: () => open(it) }, body(it), it.dir && h('i', { class: 'nx', html: svg('next') })),
    !FM.pick && iconBtn('dots', 'Tindakan', () => fmMenu(it)));
  const rows = d.items.map(item), none = h('p', { class: 'fx-empty', hidden: true }, 'Tidak ada nama yang cocok.');
  // Mode jelajah: saring daftar saat mengetik. Mode pilih: Enter = cari sampai ke subfolder.
  const find = h('input', { type: 'search', value: FM.pick ? FM.q : '', placeholder: FM.pick ? 'Cari nama file' : 'Cari di folder ini', 'aria-label': 'Cari nama file', oninput: () => {
    if (FM.pick) return;
    const k = find.value.trim().toLowerCase();
    d.items.forEach((it, i) => { rows[i].hidden = !it.name.toLowerCase().includes(k); });
    none.hidden = !d.items.length || rows.some((r) => !r.hidden);
  } });
  return [
    fmCrumbs(d),
    h('form', { class: 'fx-bar', onsubmit: (e) => { e.preventDefault(); if (FM.pick) fmLoad(d.path, find.value.trim()); else find.blur(); } },
      find,
      !FM.pick && iconBtn('plus', 'Folder baru', async () => { const n = await ask('Nama folder baru', { input: '' }); if (n) await fmOp('mkdir', '', d.path, n); }),
      iconBtn('refresh', 'Segarkan', () => fmLoad(d.path))),
    d.shortcuts.length > 1 && h('div', { class: 'chips fx-short' }, d.shortcuts.map((s) => h('button', { type: 'button', class: 'chip' + (s.path === d.path ? ' on' : ''), onclick: () => fmLoad(s.path) }, s.name))),
    FM.pick && !FM.pick.multi && h('p', { class: 'fm-note' }, `Hanya file ${extText()} yang ditampilkan. ${FM.pick.note}`),
    FM.pick?.multi && h('details', { class: 'fm-note' }, h('summary', {}, 'Syarat file'), NEEDS[FM.pick.note].map((t) => h('p', {}, t))),
    !d.storage && h('p', { class: 'fm-note' }, 'Penyimpanan HP belum tersambung. Jalankan termux-setup-storage di Termux, izinkan, lalu buka lagi halaman ini.'),
    FM.err && h('p', { class: 'mute warn' }, FM.err),
    FM.q && h('p', { class: 'mute' }, `${d.items.length} hasil untuk "${FM.q}" di folder ini dan subfoldernya.${d.cut ? ' Pencarian dibatasi; masuk ke folder yang lebih spesifik.' : ''}`),
    d.items.length ? h('div', { class: 'grp fx-list' }, rows) : h('p', { class: 'fx-empty' }, FM.pick?.multi ? 'Tidak ada file model di sini.' : FM.pick ? `Tidak ada file ${extText()} di sini.` : 'Folder kosong.'),
    none,
    !FM.pick && FM.clip && h('div', { class: 'fm-clip' }, h('span', { class: 'raw' }, `${FM.clip.op === 'move' ? '→' : '⧉'} ${FM.clip.name}`),
      h('button', { type: 'button', class: 'btn p sm', onclick: fmPaste }, 'Tempel di sini'), h('button', { type: 'button', class: 'btn sm', onclick: () => { FM.clip = null; redraw(); } }, 'Batal')),
    FM.pick?.multi && pickBar(),
  ];
}

// ---------- unduh browser headless (Pengaturan > Incode) ----------
// Memperbarui dirinya sendiri, bukan lewat redraw, supaya isian lain di halaman tidak terganggu.
function browserBox() {
  const box = h('div', {});
  const draw = (d) => {
    const i = d.install.what === 'browser' ? d.install : {};
    box.replaceChildren(
      i.err ? h('p', { class: 'fm-note' }, i.err) : '',
      i.running ? spinLine('Mengunduh browser headless…') : h('button', { type: 'button', class: 'btn p wide', disabled: !d.canInstall, onclick: async () => {
        if (!(await ask('Unduh dan pasang browser headless (x11-repo, lalu chromium)? Perlu internet; ukurannya ratusan MB.', { ok: 'Unduh' }))) return;
        try { draw(await api('/local/install', 'POST', { what: 'browser' })); } catch (e) { toast(e.message); }
      } }, 'Unduh browser headless'),
      d.canInstall ? '' : h('p', { class: 'mute' }, 'Perintah pkg tidak ada di perangkat ini. Unduhan hanya jalan di Termux.'));
    if (i.running) setTimeout(async () => {
      if (!box.isConnected) return;
      const n = await api('/local').catch(() => d);
      if (!n.install.running && !n.install.err) { S.browser = undefined; return redraw(); }
      draw(n);
    }, 2000);
  };
  api('/local').then(draw).catch(() => {});
  return box;
}

// ---------- Model lokal ----------
const LOC = { d: null, err: '', busy: false, timer: 0, work: '', open: '' };

// Proses panjang: cukup animasi dan satu kalimat; rinciannya masuk log pengembang.
const spinLine = (text) => h('div', { class: 'loading', role: 'status' }, h('i', { class: 'spin', 'aria-hidden': 'true' }), h('span', {}, text));
async function locLoad() {
  clearTimeout(LOC.timer);
  LOC.busy = true;
  try { LOC.d = await api('/local'); LOC.err = ''; } catch (e) { LOC.err = e.message; }
  LOC.busy = false;
  if (S.nav !== 'local' || !$('#settings').open) return;
  redraw();
  if (LOC.d?.install.running) LOC.timer = setTimeout(locLoad, 2000);
}
function setLocalProvider(p) {
  S.cfg.providers = S.cfg.providers.filter((x) => x.id !== 'local');
  if (p) S.cfg.providers.push(p);
  dropDeadRefs();
}
async function locDo(label, fn) {
  LOC.work = label; if (S.nav === 'local') redraw();
  try { await fn(); } catch (e) { await ask(e.message, { ok: 'Mengerti' }); }
  LOC.work = '';
  await locLoad();
}
async function locAdd(path) {
  let i;
  toast('Memeriksa model…');
  try { i = await api('/local/check', 'POST', { path }); } catch (e) { return ask(e.message, { ok: 'Mengerti' }); }
  const head = `${i.name || i.file}\n${fsize(i.size)} · ${i.arch}\n${i.why}`;
  if (i.verdict === 'tidak') return ask(head + '\nModel ini tidak ditambahkan.', { ok: 'Mengerti' });
  if (!(await ask(head + '\nPindahkan file ke Universe AI dan tambahkan?', { ok: 'Tambahkan' }))) return;
  await locDo('Memindahkan dan mencoba model…', async () => {
    const r = await api('/local/add', 'POST', { path: i.path });
    setLocalProvider(r.provider);
    FM.data = null;
    await api('/local/load', 'POST', { id: r.model.id }); // uji nyata: baru disebut siap bila benar-benar jalan
    toast('Model siap dipakai. Pilih di tombol model pada kolom chat.');
  });
}
const extText = () => (FM.pick?.ext || '').split(',').map((e) => '.' + e).join(' / ');
function locPick(ext, note, fn, multi) { FM.pick = { ext, note, fn, multi, sel: new Set(), check: null, n: 0 }; FM.q = ''; FM.data = null; FM.err = ''; PAGES.files[2] = 'local'; nav('files'); }
function locPurpose() {
  sheet('Untuk apa modelnya?', [['chat', 'Chat (.gguf)'], ['stt', 'Suara → Teks'], ['tts', 'Teks → Suara']], '', async (v) => {
    if (v === 'chat') return LOC.d.installed ? locPick('gguf', 'File yang dipilih dipindahkan (mv) ke folder data Universe AI.', locAdd) : toast('Unduh runtime chat dulu.');
    locPick(v === 'stt' ? 'onnx,ort,cact,tar.bz2,txt,data,weights' : 'onnx,tar.bz2,json', v, null, true);
  });
}
// Syarat tiap jenis model, ditampilkan di layar pilih file.
const NEEDS = {
  stt: ['.cact atau .tar.bz2: cukup 1 file', 'Model satu file: model.onnx + tokens.txt', 'Whisper: encoder + decoder + tokens.txt', 'Transducer: encoder + decoder + joiner + tokens.txt', 'Moonshine: semua file modelnya + tokens.txt', 'File .onnx harus ekspor sherpa-onnx.'],
  tts: ['.tar.bz2: cukup 1 file', 'Piper: model.onnx + model.onnx.json (satu folder)'],
};
const RUNTIME_ASK = {
  voice: 'Unduh runtime suara (sherpa-onnx dan data espeak) dari GitHub resmi? Perlu internet, puluhan MB.',
  cactus: 'Unduh mesin Cactus (sekitar 1,3 MB) dari GitHub? Node.js ikut dipasang bila belum ada. Perlu internet.',
};
// Bilah bawah layar pilih: hasil pemeriksaan file yang dicentang dan tombol tambah.
function pickBar() {
  const p = FM.pick, bar = h('div', { class: 'fm-bar' });
  p.paint = () => {
    const c = p.check;
    bar.replaceChildren(...[
      h('p', { class: c && !c.ok ? 'fm-note' : 'mute', role: 'status' }, !p.sel.size ? 'Centang file modelnya, lalu ketuk Tambahkan.' : c ? c.msg : 'Memeriksa pilihan…'),
      p.sel.size > 0 && c?.ok && c.need && h('button', { type: 'button', class: 'btn p wide', onclick: () => { FM.pick = null; nav('local'); locRuntime(c.need, RUNTIME_ASK[c.need]); } }, 'Unduh mesin yang dibutuhkan'),
      p.sel.size > 0 && !(c?.ok && c.need) && h('button', { type: 'button', class: 'btn p wide', disabled: !c?.ok, onclick: () => { const paths = [...p.sel]; FM.pick = null; nav('local'); locAddVoice(p.note, paths); } }, `Tambahkan (${p.sel.size})`),
    ].filter(Boolean));
  };
  p.paint();
  return bar;
}
async function pickToggle(path, on) {
  const p = FM.pick, n = ++p.n;
  on ? p.sel.add(path) : p.sel.delete(path);
  p.check = null; p.paint();
  if (!p.sel.size) return;
  let c;
  try { c = await api('/local/voice/check', 'POST', { use: p.note, paths: [...p.sel] }); } catch (e) { c = { ok: false, msg: e.message }; }
  if (FM.pick === p && n === p.n) { p.check = c; p.paint(); } // hanya jawaban terbaru yang dipakai
}
async function locRuntime(what, question) {
  if (!(await ask(question, { ok: 'Unduh' }))) return;
  try { await api('/local/install', 'POST', { what }); } catch (e) { return toast(e.message); }
  locLoad();
}
async function locAddVoice(use, paths) {
  await locDo('Menyiapkan dan mencoba model suara…', async () => {
    const r = await api('/local/voice/add', 'POST', { use, paths }), k = r.model.voice;
    setLocalProvider(r.provider); FM.data = null;
    const st = S.cfg.settings;
    if (!st[k + 'Provider'] || st[k + 'Provider'] === 'browser') { st[k + 'Provider'] = 'local'; st[k + 'Model'] = r.model.id; saveCfg(); }
    toast('Model suara siap. Pilihannya ada di Pengaturan > Media.');
  });
}
function voiceCard(m) {
  const st = S.cfg.settings, k = m.voice, used = st[k + 'Provider'] === 'local' && st[k + 'Model'] === m.id;
  const set = {}; // pilihan yang diubah, belum disimpan
  return h('div', { class: 'loc-card' },
    h('div', { class: 'loc-top' }, h('b', { class: 'raw' }, m.id), h('span', { class: 'chip' }, used ? 'Dipakai' : 'Siap')),
    h('p', { class: 'mute' }, h('span', {}, k === 'stt' ? 'Suara → Teks' : 'Teks → Suara'), ` · ${fsize(m.size)}`),
    m.settings?.length && h('details', { class: 'loc-fmt' }, h('summary', {}, 'Pengaturan model'),
      m.settings.map((o) => field(o.label, sel(o.choices, o.value, (v) => { set[o.key] = v; }, o.label), o.hint || undefined)),
      h('button', { type: 'button', class: 'btn sm', onclick: () => locDo('Menyimpan dan mencoba…', async () => { const r = await api('/local/voice/settings', 'POST', { id: m.id, opts: set }); toast('Pengaturan model disimpan.'); return r; }) }, 'Simpan')),
    h('div', { class: 'actions' },
      !used && h('button', { type: 'button', class: 'btn sm p', onclick: () => { st[k + 'Provider'] = 'local'; st[k + 'Model'] = m.id; saveCfg(); redraw(); } }, 'Pakai'),
      k === 'tts' && h('button', { type: 'button', class: 'btn sm', onclick: () => locDo('Membuat suara…', async () => {
        const r = await fetch('/api/tts', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ provider: 'local', model: m.id, text: 'Halo, ini suara dari Universe AI.' }) });
        if (!r.ok) throw new Error((await r.json()).error);
        await new Audio(URL.createObjectURL(await r.blob())).play();
      }) }, 'Coba suara'),
      h('button', { type: 'button', class: 'btn sm', onclick: async () => {
        const q = ['piper', 'cact', 'onnx'].includes(m.from) ? 'File dikembalikan ke folder asalnya.' : 'File hasil ekstrak dihapus. Arsip asli tidak disentuh.';
        if (!(await ask(`Keluarkan ${m.id}? ${q}`, { ok: 'Keluarkan' }))) return;
        locDo('Mengeluarkan…', async () => { const r = await api('/local/voice/remove', 'POST', { id: m.id }); setLocalProvider(r.provider); saveCfg(); FM.data = null; if (r.movedTo) toast('File dikembalikan ke ' + r.movedTo); });
      } }, 'Keluarkan')));
}
// Daftar jujur: hanya format yang punya runtime di Termux yang bisa dipasang.
const FORMATS = [['.gguf', 'Chat, lewat llama.cpp', true], ['.onnx + .json (Piper)', 'Teks ke suara, lewat sherpa-onnx', true], ['.tar.bz2 (Whisper)', 'Suara ke teks, banyak bahasa termasuk Indonesia', true], ['.tar.bz2 (Omnilingual)', 'Suara ke teks, banyak bahasa termasuk Indonesia', true],
  ['.tar.bz2 (SenseVoice)', 'Suara ke teks: Mandarin, Inggris, Jepang, Korea, Kanton', true], ['.tar.bz2 (Moonshine)', 'Suara ke teks, ringan. Bahasa tergantung model (umumnya Inggris)', true],
  ['.tar.bz2 (Zipformer, NeMo, Paraformer, WeNet)', 'Suara ke teks, bahasa tergantung model. Model offline maupun streaming', true], ['.tar.bz2 (VITS/Piper)', 'Teks ke suara, lewat sherpa-onnx', true],
  ['.onnx / .ort + tokens.txt', 'Suara ke teks, ekspor sherpa-onnx: semua keluarga di atas', true],
  ['.cact (Cactus Whistle, ArboASR)', 'Suara ke teks, ringan, termasuk Indonesia. Lewat Node.js', true],
  ['.tflite, .task, .litertlm', 'Belum: butuh aplikasi Android, bukan Termux', false], ['.safetensors, .pt', 'Belum: ubah ke .gguf dulu', false], ['.bin (whisper.cpp)', 'Belum: tidak ada paket Termux. Pakai Whisper .tar.bz2', false]];
const formatBox = () => h('details', { class: 'loc-fmt' }, h('summary', {}, 'Format yang didukung'),
  FORMATS.map(([f, t, ok]) => h('p', { class: ok ? '' : 'mute' }, h('b', { class: 'raw' }, (ok ? '✓ ' : '✕ ') + f), h('br'), t)),
  h('p', {}, h('a', { href: 'https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models', target: '_blank', rel: 'noopener' }, 'Unduh model suara-ke-teks resmi')));
// Tiap kata di elemen sendiri supaya terjemahan UI mengenalinya.
const lmNote = (m) => [CLS[m.cls] || '?', m.think && 'Berpikir', localOK({ ...m, local: true }, 'code0') ? 'bisa dipakai di Incode' : 'tidak memenuhi syarat Incode'].filter(Boolean).flatMap((t, i) => [i ? ' · ' : '', h('span', {}, t)]);
function locCard(m, d) {
  const on = d.active === m.id, form = { id: m.id, ctx: m.ctx ?? '', threads: m.threads ?? '', temp: m.temp ?? '', maxTokens: m.maxTokens ?? '', repeat: m.repeat ?? '', system: m.system ?? '' };
  const num = (k, label, hint) => field(label, h('input', { inputmode: 'decimal', value: form[k], oninput: (e) => { form[k] = e.target.value.trim(); } }), hint);
  return h('div', { class: 'loc-card' },
    h('div', { class: 'loc-top' }, h('b', { class: 'raw' }, m.id), h('span', { class: 'chip' }, on ? 'Aktif' : 'Tidak dimuat')),
    h('p', { class: 'mute' }, `${fsize(m.size)} · ${m.arch}`),
    h('p', { class: 'mute' }, lmNote(m)),
    h('div', { class: 'actions' },
      on ? h('button', { type: 'button', class: 'btn sm', onclick: () => locDo('Menghentikan…', () => api('/local/stop', 'POST', {})) }, 'Hentikan')
        : h('button', { type: 'button', class: 'btn sm p', onclick: () => locDo('Memuat model…', () => api('/local/load', 'POST', { id: m.id })) }, 'Muat'),
      h('button', { type: 'button', class: 'btn sm', onclick: () => { LOC.open = LOC.open === m.id ? '' : m.id; redraw(); } }, 'Atur'),
      h('button', { type: 'button', class: 'btn sm', onclick: async () => {
        if (!(await ask(`Keluarkan ${m.id}? File dikembalikan ke folder asalnya, tidak dihapus.`, { ok: 'Keluarkan' }))) return;
        locDo('Mengeluarkan…', async () => { const r = await api('/local/remove', 'POST', { id: m.id }); setLocalProvider(r.provider); FM.data = null; if (r.movedTo) toast('File dikembalikan ke ' + r.movedTo); });
      } }, 'Keluarkan')),
    LOC.open === m.id && h('div', {},
      h('p', { class: 'mute' }, 'Kosong = ikut Pengaturan > Parameter.'),
      num('ctx', 'Panjang konteks (token)', m.maxCtx ? `Maksimal model ini ${m.maxCtx}. Makin besar, makin banyak RAM.` : 'Makin besar, makin banyak RAM.'),
      num('threads', 'Thread CPU'), num('temp', 'Temperature', '0–2'), num('maxTokens', 'Maks token jawaban'), num('repeat', 'Penalti pengulangan', '0,8–2. Coba 1,1 bila jawaban berulang-ulang.'),
      field('Instruksi tambahan', h('textarea', { rows: 3, value: form.system, oninput: (e) => { form.system = e.target.value; } })),
      h('button', { type: 'button', class: 'btn p wide', onclick: () => locDo('Menyimpan…', async () => { await api('/local/settings', 'POST', form); LOC.open = ''; toast('Tersimpan. Berlaku saat model dimuat lagi.'); }) }, 'Simpan pengaturan model')));
}
function pageLocal() {
  FM.pick = null; PAGES.files[2] = '';
  const d = LOC.d;
  if (!d) {
    if (!LOC.busy && !LOC.err) locLoad();
    return [h('p', { class: 'mute' }, LOC.err || 'Memuat…'), LOC.err && h('button', { class: 'btn', type: 'button', onclick: locLoad }, 'Coba lagi')];
  }
  const i = d.install, voices = d.voices || [];
  return [
    h('div', { class: 'stats' }, [['RAM tersedia', d.ramAvail], ['RAM total', d.ramTotal], ['Ruang kosong', d.diskFree]].map(([l, v]) => h('div', {}, h('small', {}, l), h('b', { class: 'raw' }, fsize(v))))),
    LOC.work && spinLine(LOC.work),
    i.running && spinLine(i.what === 'voice' ? 'Mengunduh runtime suara…' : i.what === 'cactus' ? 'Mengunduh mesin Cactus…' : i.what === 'browser' ? 'Mengunduh browser headless…' : 'Mengunduh runtime chat…'),
    !i.running && i.err && h('p', { class: 'fm-note' }, i.err),
    !d.installed && h('p', { class: 'mute' }, 'Model chat lokal butuh runtime llama.cpp, dipasang sekali.'),
    !d.installed && !i.running && h('button', { type: 'button', class: 'btn p wide', disabled: !d.canInstall, onclick: () => locRuntime('llama', 'Unduh dan pasang runtime? Perlu internet dan beberapa ratus MB ruang.') }, 'Unduh runtime'),
    !d.installed && !d.canInstall && h('p', { class: 'fm-note' }, 'Perintah pkg tidak ada di perangkat ini. Unduhan hanya jalan di Termux.'),
    !d.voiceReady && d.voiceArch && !i.running && h('button', { type: 'button', class: 'btn wide', onclick: () => locRuntime('voice', 'Unduh runtime suara (sherpa-onnx dan data espeak) dari GitHub resmi? Perlu internet, puluhan MB.') }, 'Unduh runtime suara'),
    h('button', { type: 'button', class: 'btn p wide', disabled: !!LOC.work || i.running, onclick: locPurpose }, ico('plus'), 'Tambah model lokal'),
    ...d.models.map((m) => locCard(m, d)),
    ...voices.map(voiceCard),
    !d.models.length && !voices.length && h('p', { class: 'fx-empty' }, 'Belum ada model. Unduh file modelnya lewat browser, lalu pilih di sini.'),
    formatBox(),
  ].filter(Boolean);
}
