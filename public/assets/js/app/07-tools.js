// ---------- Tools Termux ----------
const TOOLS_UI = { items: null, info: {}, help: {}, q: '' };
function pageTools() {
  const box = h('div', { class: 'tools-list' }), q = h('input', { type: 'search', placeholder: 'Cari paket atau program', 'aria-label': 'Cari tools', value: TOOLS_UI.q, oninput: (e) => { TOOLS_UI.q = e.target.value; draw(); } });
  const draw = () => {
    if (!TOOLS_UI.items) return box.replaceChildren(h('p', { class: 'mute' }, 'Memuat daftar…'));
    const f = TOOLS_UI.q.trim().toLowerCase(), all = TOOLS_UI.items.filter((t) => !f || t.name.toLowerCase().includes(f) || t.summary.toLowerCase().includes(f)), shown = all.slice(0, 120);
    box.replaceChildren(h('p', { class: 'mute' }, `${all.length} dari ${TOOLS_UI.items.length} terpasang${TOOLS_UI.src === 'path' ? ' (dpkg tidak ada: hanya program di PATH)' : ''}`),
      ...shown.map((t) => toolRow(t)), ...(all.length > shown.length ? [h('p', { class: 'mute' }, 'Persempit pencarian untuk melihat sisanya.')] : []));
  };
  if (!TOOLS_UI.items) api('/tools').then((r) => { TOOLS_UI.items = r.items; TOOLS_UI.src = r.source; draw(); }).catch((e) => box.replaceChildren(h('p', { class: 'mute' }, 'Gagal memuat: ' + e.message)));
  draw();
  return [q, box];
}
function toolRow(t) {
  const det = h('div', { class: 'tool-det', hidden: true }), btn = h('button', { type: 'button', class: 'srow', 'aria-expanded': 'false', onclick: async () => {
    det.hidden = !det.hidden; btn.setAttribute('aria-expanded', String(!det.hidden));
    if (det.hidden || det.dataset.ok) return; det.textContent = 'Memuat…';
    try { det.replaceChildren(...toolInfo(t, TOOLS_UI.info[t.name] ||= await api('/tools/info?name=' + encodeURIComponent(t.name)))); det.dataset.ok = '1'; } catch (e) { det.textContent = 'Gagal: ' + e.message; }
  } }, h('span', { class: 'tx' }, h('b', {}, t.name), h('small', {}, [t.version, t.summary].filter(Boolean).join(' · '))), PKGL[t.label] && h('span', { class: 'pkg-l ' + t.label }, PKGL[t.label][0]), h('i', { class: 'nx', html: svg('next') }));
  return h('div', { class: 'tool' }, btn, det);
}
function toolInfo(t, i) {
  const kv = (k, v) => v && h('p', {}, h('b', {}, k + ': '), v), help = h('div', {});
  const run = h('button', { type: 'button', class: 'btn sm', onclick: async () => {
    run.disabled = true; help.textContent = 'Menjalankan…';
    try { const r = TOOLS_UI.help[t.name] ||= await api('/tools/help?name=' + encodeURIComponent(t.name)); help.replaceChildren(r.version && h('p', {}, h('b', {}, 'Versi: '), r.version), r.help && h('pre', { class: 'tool-help' }, r.help), r.note && h('p', { class: 'mute' }, r.note)); }
    catch (e) { help.textContent = 'Gagal: ' + e.message; } run.disabled = false;
  } }, 'Jalankan --version dan --help');
  const cmd = i.main ? i.main.split('/').pop() : t.name;
  return [h('p', {}, i.summary || t.summary || 'Tidak ada deskripsi.'), i.description && h('p', { class: 'mute', style: 'white-space:pre-line' }, i.description),
    kv('Versi', i.version || t.version), kv('Ukuran terpasang', i.size), kv('Situs', i.homepage), kv('Perintah', i.exes?.map((p) => p.split('/').pop()).join(', ')), kv('Bergantung pada', i.depends?.join(', ')),
    h('p', {}, h('b', {}, 'Cara memakai: '), i.main ? `ketik ${cmd} --help di Termux untuk daftar opsi, atau man ${cmd} bila ada.` : 'Paket ini tidak punya perintah sendiri (library atau data); dipakai program lain.'),
    i.main && run, help, ...(PKGL[t.label] ? [h('p', { class: 'pkg-why ' + t.label }, h('b', {}, PKGL[t.label][1]), ' — ', h('span', {}, t.why)),
      t.label !== 'locked' && h('button', { type: 'button', class: 'btn sm danger', onclick: (e) => pkgRemove(t.name, e.target) }, 'Copot paket')] : [])].filter(Boolean);
}
const PKGL = { safe: ['Aman', 'Aman dicopot'], used: ['Tidak aman', 'Tidak aman dicopot'], universe: ['Dipakai Universe AI', 'Tidak aman dicopot'], locked: ['Terkunci', 'Tidak bisa dicopot'] };
async function pkgRemove(name, btn) {
  btn.disabled = true;
  try {
    const p = await api('/pkg/plan?name=' + encodeURIComponent(name));
    if (p.label === 'locked') return void (await ask(p.why, { ok: 'Mengerti' }));
    const also = p.also.length ? '\nIkut terhapus: ' + p.also.join(', ') : '';
    let confirm = '';
    if (p.label === 'safe') { if (!(await ask(`Copot ${name}?`, { ok: 'Copot' }))) return; }
    else {
      confirm = await ask(`TIDAK AMAN. ${p.why}${also}\nKetik ${name} untuk tetap mencopot.`, { input: '', ok: 'Copot' });
      if (confirm == null || confirm === false) return;
      if (confirm.trim() !== name) return toast('Nama tidak cocok. Tidak ada yang dicopot.');
    }
    btn.textContent = 'Mencopot…';
    const r = await api('/pkg/remove', 'POST', { name, confirm: String(confirm).trim() });
    toast('Sudah dicopot: ' + r.removed.join(', '));
    TOOLS_UI.items = null; TOOLS_UI.info = {}; TOOLS_UI.help = {}; S.browser = undefined; redraw();
  } catch (e) { await ask(e.message, { ok: 'Mengerti' }); }
  finally { btn.disabled = false; btn.textContent = 'Copot paket'; }
}
function drawSettings() {
  const body = (PAGES[S.nav] || PAGES['']) [1]().filter(Boolean); // dipanggil dulu: halaman detail bisa mengalihkan S.nav
  const [title] = PAGES[S.nav];
  $('#stitle').textContent = title; $('#back').hidden = !S.nav;
  const top = $('#tabbody').scrollTop;
  $('#tabbody').replaceChildren(...body);
  $('#tabbody').scrollTop = top;
}
function openSettings(page) { const to = PAGES[page] ? page : ''; if ($('#settings').open) return nav(to); S.nav = ''; drawSettings(); $('#settings').showModal(); if (to) nav(to); }
