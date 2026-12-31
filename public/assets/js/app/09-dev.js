// ---------- Developer: catatan kejadian dan laporan respons ----------
// Semua dikirim ke server lokal (data/dev/). Isi ketikan tidak dicatat; hanya nama tombol, halaman, dan galat.
const DEVQ = [];
function devEv(k, f = {}) { DEVQ.push({ k, at: Date.now(), ...f }); if (DEVQ.length > 150) DEVQ.shift(); }
function devFlush() {
  if (!DEVQ.length || S.cfg?.settings?.dev?.log === false) return void (DEVQ.length = 0);
  fetch('/api/dev/log', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ events: DEVQ.splice(0) }), keepalive: true }).catch(() => {});
}
addEventListener('error', (e) => devEv('jserr', { msg: e.message, src: `${(e.filename || '').split('/').pop()}:${e.lineno}:${e.colno}` }));
addEventListener('unhandledrejection', (e) => devEv('jsrej', { msg: String(e.reason?.message || e.reason).slice(0, 300) }));
const ce0 = console.error; console.error = (...x) => { devEv('console', { msg: x.map(String).join(' ').slice(0, 300) }); ce0.apply(console, x); };
addEventListener('click', (e) => {
  const b = e.target.closest?.('button, a, summary, [role=button], .srow'); if (!b) return;
  devEv('click', { t: (b.getAttribute('aria-label') || b.title || b.textContent || b.id || b.className || '').trim().replace(/\s+/g, ' ').slice(0, 50), page: S.nav || (document.body.classList.contains('incode') ? 'incode' : 'chat') });
}, true);
setInterval(devFlush, 4000);
document.addEventListener('visibilitychange', () => { if (document.hidden) devFlush(); });
addEventListener('pagehide', devFlush);

async function reportDlg(chat, m) { // laporan satu respons AI: permintaan, jawaban, langkah, galat, dan log sekitar waktu itu
  if (!chat || !m) return;
  const note = await ask('Apa masalah pada respons ini? (boleh dikosongkan). Laporan berisi permintaan, jawaban, langkah alat, dan log; kunci API disamarkan.', { input: '', ok: 'Buat laporan' });
  if (note === null) return;
  try {
    if (chat === S.chat) await saveChat(chat); // pastikan berkas chat sudah di server
    const r = await fetch(`/api/dev/report?chat=${encodeURIComponent(chat.id)}&msg=${encodeURIComponent(m.id)}&note=${encodeURIComponent(note.slice(0, 1500))}`);
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'HTTP ' + r.status);
    const url = URL.createObjectURL(await r.blob());
    h('a', { href: url, download: `laporan-universe-${Date.now().toString(36)}.md` }).click();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
    toast('Laporan diunduh. Kirim berkas itu bila ada masalah.');
    devEv('report', { chat: chat.id, msg: m.id });
  } catch (e) { toast('Gagal membuat laporan: ' + e.message); }
}
