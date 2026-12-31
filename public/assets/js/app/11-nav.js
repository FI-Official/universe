// ---------- daftar halaman, tombol kembali, dan mulai (harus dimuat paling akhir) ----------
const PAGES = { memtopic: ['Memory', tabMemTopic, 'memory'], '': ['Pengaturan', pageMenu, ''], local: ['Model lokal', pageLocal, ''], files: ['File', pageFiles, ''], providers: ['Provider', pageProviders, ''], quota: ['Kuota & batas', pageQuota, 'provider'], addprovider: ['Tambah provider', pageAddProvider, 'providers'], provider: ['Provider', tabProviders, 'providers'], personas: ['Kepribadian', pagePersonas, ''],
  persona: ['Kepribadian', tabPersonas, 'personas'], memory: ['Memory', tabMemory, ''], incode: ['Incode', tabIncode, ''], ui: ['Tampilan', tabUI, ''], params: ['Parameter', tabParams, ''], media: ['Media', tabMedia, ''], voice: ['Obrolan suara', tabVoice, ''], search: ['Pencarian web', searchSettings, ''], tools: ['Tools Termux', pageTools, ''], data: ['Data', tabData, ''], dev: ['Developer', tabDev, ''], about: ['Tentang', pageAbout, ''] };

// Tombol back Android: satu tumpukan riwayat untuk semua lapisan (dialog, sub-halaman Pengaturan, sidebar, Incode, proyek).
// Back menutup lapisan teratas saja. Yang dihitung hanya jumlah entri riwayat, jadi lapisan boleh dibuang dari tengah tumpukan.
const backs = []; let ignore = 0, owed = 0; // ignore = popstate yang kita picu sendiri; owed = entri riwayat yang belum dimundurkan
const settle = () => { if (owed) { ignore++; history.go(-owed); owed = 0; } };
const later = (n) => { if (n) { owed += n; setTimeout(settle); } }; // ditunda: lapisan baru di giliran yang sama memakai ulang entrinya
const B = window.B = {
  push(key, fn, ref) { if (owed) owed--; else history.pushState({ b: 1 }, ''); const e = { key, fn, ref }; backs.push(e); return e; },
  has: (key) => backs.some((b) => b.key === key),
  drop(pred, last) { // buang lapisan yang cocok beserta semua di atasnya
    const i = last ? backs.findLastIndex(pred) : backs.findIndex(pred); if (i < 0) return;
    later(backs.splice(i).length);
  },
  remove(pred) { // buang hanya lapisan yang cocok
    let n = 0;
    for (let i = backs.length - 1; i >= 0; i--) if (pred(backs[i])) { backs.splice(i, 1); n++; }
    later(n);
  },
};
// Chrome memperlakukan tombol back Android sebagai "tutup dialog", sehingga Pengaturan langsung tertutup dari halaman mana pun.
// closedby="none" mematikannya, jadi back lewat riwayat di atas. Escape (desktop) dan Chrome lama diarahkan ke jalur yang sama.
const dlgOpen = HTMLDialogElement.prototype.showModal;
HTMLDialogElement.prototype.showModal = function () {
  if (this.open) return;
  this.setAttribute('closedby', 'none');
  dlgOpen.call(this); B.push('dlg', () => { this._byBack = 1; this.close(); }, this);
};
const dlgBack = (e) => { if (e.cancelable && B.has('dlg')) { e.preventDefault(); history.back(); } };
addEventListener('keydown', (e) => { if (e.key === 'Escape') dlgBack(e); });
document.addEventListener('cancel', (e) => { if (e.target.localName === 'dialog') dlgBack(e); }, true);
document.addEventListener('close', (e) => {
  const d = e.target;
  if (d.localName !== 'dialog') return;
  if (d._byBack) { d._byBack = 0; return; }
  B.remove((b) => b.ref === d || (d.id === 'settings' && b.key === 'nav')); // sub-halaman ikut tertutup bersama Pengaturan
}, true);
addEventListener('popstate', (e) => {
  if (ignore) { ignore--; return; }
  const top = backs.pop();
  if (top) top.fn(); else rootBack(e.state);
});
// Keluar dari Universe AI: dua entri penjaga di dasar riwayat, dipasang sebelum lapisan apa pun. Back pertama hanya memberi tahu,
// yang kedua memunculkan dialog. Sesudah dipakai, penjaga dipasang lagi pada sentuhan berikutnya.
let leaving = false, exiting = false;
function arm() { if (leaving || owed || backs.length) return; for (let g = history.state?.g || 0; g < 2; g++) history.pushState({ g: g + 1 }, ''); }
addEventListener('pointerup', arm, true);
addEventListener('keydown', (e) => { if (e.key !== 'Escape') arm(); }, true);
arm();
async function rootBack(state) {
  if (exiting) return void history.back(); // lewati sisa riwayat lama
  if (state?.g === 1) return toast('Tekan kembali sekali lagi untuk keluar.');
  if (state?.g || leaving) return;
  // tanpa penanda = dasar riwayat, atau sisa entri dari sebelum halaman dimuat ulang
  leaving = true; // ketukan di dalam dialog tidak boleh memasang penjaga lagi
  const yes = await ask('Keluar dari Universe AI? Server tetap berjalan di Termux, jadi proses yang sedang dikerjakan tidak terhenti.', { ok: 'Keluar' });
  if (!yes) return void setTimeout(() => { leaving = false; arm(); }, 100);
  exiting = true;
  setTimeout(() => { leaving = exiting = false; }, 5000); // bila halaman tetap terbuka dan dipakai lagi
  setTimeout(() => { // ditunda sampai entri dialog selesai dimundurkan
    window.close();
    history.back();
    setTimeout(() => toast('Tekan kembali sekali lagi untuk menutup. Server tetap berjalan.'), 600); // browser tidak mengizinkan tab ditutup dari halaman
  }, 100);
}
// Sidebar (ponsel) juga satu lapisan: back menutupnya, bukan keluar dari aplikasi.
new MutationObserver(() => {
  const open = document.body.classList.contains('side-open');
  if (open && !B.has('side')) B.push('side', () => document.body.classList.remove('side-open'));
  else if (!open) B.remove((b) => b.key === 'side');
}).observe(document.body, { attributes: true, attributeFilter: ['class'] });
init().catch((e) => { document.body.textContent = 'Gagal memuat Universe AI: ' + e.message; });
