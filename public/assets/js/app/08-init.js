// ---------- init ----------
// logo.img milik pengguna menggantikan tanda di sidebar dan ikon tab/layar utama. Tanpa berkas, tampilan bawaan dipakai.
function appLogo() {
  const img = h('img', { class: 'mark logo-own', alt: '' });
  img.onload = () => {
    $('.brand .mark')?.replaceWith(img);
    document.querySelector('link[rel=icon]').href = '/applogo';
    document.head.append(h('link', { rel: 'apple-touch-icon', href: '/applogo' }));
  };
  img.src = '/applogo';
}
function autosize() { const t = $('#input'); t.style.height = 'auto'; t.style.height = Math.min(t.scrollHeight, 200) + 'px'; drawSend(); }
async function init() {
  document.querySelectorAll('[data-i]').forEach((e) => (e.innerHTML = svg(e.dataset.i)));
  appLogo();
  const cfg = await api('/config');
  try { for (const f of await api('/logos')) LOGOS[f.replace(/\.\w+$/, '').toLowerCase()] = f; } catch {}
  cfg.personas = cfg.personas?.length ? cfg.personas : DEF.personas;
  cfg.settings = { ...DEF.settings, ...cfg.settings };
  cfg.memory = { ...DEF.memory, ...cfg.memory };
  const ic = cfg.settings.incode; // Incode: tiap izin bawaannya "Tanyakan"
  cfg.settings.incode = { ...DEF.settings.incode, ...ic, perms: { ...DEF.settings.incode.perms, ...ic?.perms }, models: ic?.models || [] };
  cfg.search = { ...DEF.search, ...cfg.search };
  { const inc = cfg.settings.incode ||= {}; inc.vision = Array.isArray(inc.vision) ? inc.vision : []; inc.format = inc.format && typeof inc.format === "object" ? inc.format : { provider: "", model: "" }; }
  cfg.settings.quota = { rules: [], warnPct: 80, ...cfg.settings.quota };
  S.cfg = cfg;
  dropDeadRefs();
  quotaLoad();
  for (const p of cfg.providers || []) for (const m of p.models || []) if (m.scan && m.scan.v !== 2) delete m.scan; // hasil scan lama tidak diverifikasi (bisa salah label): buang, scan ulang
  for (const p of cfg.providers) { // config lama menyimpan model sebagai teks: klasifikasikan sekali
    if ((p.models || []).some((m) => typeof m === 'string')) {
      try { p.models = (await api('/models', 'POST', { ids: p.models.map((m) => m.id || m) })).models; saveCfg(); } catch {}
    }
    p.models = (p.models || []).map((m) => (typeof m === 'string' ? { id: m } : m));
  }
  S.chat = blank();
  await loadList();
  // Server baru dijalankan = mulai dari beranda (chat baru). Memuat ulang halaman saat server sama tetap kembali ke chat terakhir.
  let boot = ''; try { boot = (await api('/boot')).boot; } catch {}
  const fresh = ls.get('boot') !== boot; ls.set('boot', boot);
  const last = ls.get('lastChat');
  S.fade = true;
  if (!fresh && last && S.chats.some((c) => c.id === last)) await openChat(last); else renderAll();
  if (!cfg.providers.length) openSettings('providers');

  $('#new').onclick = newChat;
  $('#menu').onclick = () => { if (matchMedia('(min-width: 861px)').matches) document.body.classList.toggle('side-closed'); else document.body.classList.add('side-open'); };
  $('#scrim').onclick = () => document.body.classList.remove('side-open');
  $('#openSettings').onclick = () => { document.body.classList.remove('side-open'); openSettings(); };
  $('#closeSettings').onclick = () => $('#settings').close();
  $('#back').onclick = () => (backs.at(-1)?.key === 'nav' ? history.back() : nav(PAGES[S.nav][2], true));
  $('#settings').onclose = () => { renderBar(); renderMsgs(); };
  $('#title').onclick = async () => {
    if (!S.chat.messages.length) return;
    const v = await ask('Nama chat', { input: S.chat.title, ok: 'Simpan' });
    if (v?.trim()) { S.chat.title = v.trim().slice(0, 80); $('#title').textContent = S.chat.title; saveChat(); }
  };
  let qt; $('#q').oninput = () => { clearTimeout(qt); qt = setTimeout(loadList, 250); };
  $('#plus').onclick = plusMenu;
  $('#file').onchange = (e) => { addFiles([...e.target.files]); e.target.value = ''; };
  $('#composer').onsubmit = (e) => {
    e.preventDefault();
    const k = sendMode();
    if (k === 'voice') openVoice(); else if (k === 'stop') stop(); else send();
  };
  const inp = $('#input');
  inp.oninput = autosize;
  inp.onkeydown = (e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && matchMedia('(pointer: fine)').matches) { e.preventDefault(); S.busy || send(); } };
  inp.onpaste = (e) => { if (e.clipboardData.files.length) { e.preventDefault(); addFiles([...e.clipboardData.files]); } };
  addEventListener('dragover', (e) => e.preventDefault());
  addEventListener('drop', (e) => { e.preventDefault(); if (e.dataTransfer.files.length) window.codeFiles ? window.codeFiles([...e.dataTransfer.files]) : addFiles([...e.dataTransfer.files]); });

  const recover = () => { if (!document.hidden && S.chat.messages.some((m) => m.lost)) openChat(S.chat.id); }; // koneksi sempat putus: ambil hasil dari server
  addEventListener('visibilitychange', recover); addEventListener('online', recover);
  $('#pick').onclick = () => (S.imgMode ? openSettings('media') : openPicker()); // mode gambar: yang dipilih model gambar, bukan model chat
  $('#openCode').onclick = openCode;
  $('#openVoice').onclick = () => { document.body.classList.remove('side-open'); window.closeCode?.(); openVoice(); };
  $('#mic').onclick = () => (S.rec ? S.rec.stop() : featTry('mic') && mic());
  $('#closePicker').onclick = () => $('#picker').close();
  $('#picker').onclick = (e) => { if (e.target === e.currentTarget) e.currentTarget.close(); }; // klik di luar kotak = tutup
  addEventListener('resize', () => $('#picker').open && placePicker());
  $('#pq').oninput = drawPicker;
  $('#picker').onclose = renderBar;
}
