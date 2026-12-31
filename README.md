# Universe AI Agent

**Versi: V.0.1.9 Beta** · [Panduan](docs/PANDUAN.md) · [Catatan perubahan](docs/CHANGELOG.md)

Ruang kerja AI lokal untuk **Termux (Android)**: chat dengan banyak penyedia model, scan kemampuan model, dan **Incode**, agen coding yang bisa membaca, menulis, dan menjalankan perintah di proyekmu lewat antarmuka web.

> **Lisensi:** bukan open source. Boleh dipakai (dijalankan apa adanya), **tidak boleh** diubah, disalin ulang, atau ditiru.

## Fitur

- **Chat multi-provider**: OpenAI-compatible (Groq, OpenRouter, NVIDIA NIM, LLM7, dll.), Anthropic, dan Gemini. API key disimpan lokal.
- **Persona, memory, riwayat chat** tersimpan sebagai file JSON di perangkatmu.
- **Scan dan Uji model** (Pengaturan > Provider): daftar model diperbarui dari provider, lalu tiap model diuji dengan teks, `gambar.*`, `dokumen.pdf`, dan `suara.*` di `scan/`. Kemampuan hanya dinyatakan bisa bila isi jawaban lolos: cocok dengan `scan/kunci.txt`, atau (gambar dan PDF) menjawab tantangan angka acak. Label Gratis / Terbatas / Berbayar diambil dari bukti uji; model yang tidak tersedia disembunyikan. Model yang tidak diterima sebagai chat dicoba sebagai Suara → Teks dan Teks → Suara.
- **Pencarian web** (opsional): DuckDuckGo, Tavily, Brave, Serper, atau SearXNG.
- **Incode (agen coding)**:
  - Beberapa sesi chat per proyek (riwayat dan cabang baru); tombol Run membuka hasil di tab browser.
  - Batas per langkah: waktu berpikir dan token keluaran (Pengaturan > Incode); model yang hanya berpikir dipindah ke cadangan.
  - Tool: baca/tulis/edit file, jalankan perintah, `web_search`, `web_fetch`, `view_page`.
  - Izin per kategori (baca, tulis, jalankan, web): Izinkan / Tanya / Tolak.
  - Tiga peran model: **Pekerja** (coding, 2 slot cadangan), **Pembaca** (vision, 2 slot), **Pemformat** (merapikan jawaban akhir).
  - Otomatis pindah model bila gagal, dengan jeda (cooldown) yang bisa diatur.
  - `view_page`: membuka halaman hasil buatannya dan memeriksa tampilannya (screenshot).
  - Ringkasan perubahan di akhir tugas (file yang berubah + potongan kode).
- Tugas tetap berjalan di server walau browser ditutup.
- **Backup dan Pulihkan** (Pengaturan > Data): satu zip berisi data pengguna dan folder proyek Incode, tanpa program unduhan atau paket. **Berisi API key.** Cara kerja: [docs/PANDUAN.md](docs/PANDUAN.md#backup-dan-pemulihan).
- **Setel ulang pabrik** (Pengaturan > Data): menghapus seluruh folder `data/` (chat, API key, pengaturan, memory, model lokal, suara, runtime, log). Pilihan tambahan: mencopot program yang diunduh Universe AI (`llama-cpp`, `chromium`, `x11-repo`, `nodejs-lts`) dan menghapus folder proyek Incode di `~/project`. Folder proyek di tempat lain, `logo/`, dan `scan/` tidak disentuh.
- **Keluar**: di halaman utama, tekan kembali dua kali lalu pilih Keluar. Server tetap berjalan.
- **Developer** (Pengaturan > Developer): semua kejadian (halaman, tombol, permintaan, panggilan model, alat Incode, galat) dicatat lokal di `data/dev/` (14 hari, kunci API disamarkan). Ikon bendera di bawah tiap jawaban AI membuat laporan `.md` untuk dikirim saat ada masalah; log bisa diunduh sebagai zip. Sejak V.0.0.46 ikut dicatat: tiap permintaan ke provider (`out`: tujuan, kode, lama, badan galat), tiap hasil Scan beserta ujinya (`scan`), gambar dan suara (`media`), bentuk jawaban model (panjang, berpikir atau tidak), pesan yang muncul di layar, dan `scan.json` di dalam zip.
- **Kuota** (Pengaturan > Provider > Kuota & batas): meter per provider dengan label asal data. Batas terdeteksi otomatis per model: header jawaban (OpenAI, Anthropic, Groq, xAI, Mistral, Meta; dicek dengan satu permintaan sangat kecil, paling sering sekali per jam), API batas (Qwen), sisa harian model :free dan saldo (OpenRouter), saldo (DeepSeek, Moonshot), dan galat 429 (Gemini; provider lain hanya jeda tunggu). Disimpan di `data/limits.json`. Selain itu Anda bisa isi batasnya sendiri (token atau permintaan, per menit/jam/hari/7 hari/bulan; satu batas bersama atau per model) dan Universe AI menghitung dari pemakaian yang lewat Universe AI (`data/usage.jsonl`, 40 hari). Pemakaian di luar Universe AI tidak terlihat. Penjaga Incode (Pengaturan > Incode) memindahkan kerja ke model cadangan sebelum kuota habis.
- **File** (Pengaturan > File): file manajer bawaan untuk folder Termux dan penyimpanan HP (`termux-setup-storage` dulu). Pindah/ubah nama memakai `mv`, salin memakai `cp`; tidak pernah menimpa, hapus hanya file atau folder kosong. Pratinjau gambar, audio, video, PDF, dan teks. Pindah folder lewat jalur di atas daftar; tombol back (atau panah kiri atas) langsung kembali ke Pengaturan. Folder `data/` tidak bisa dibuka. Saat memilih model, hanya folder dan format yang didukung (`.gguf`) yang tampil, bisa dicari sampai subfolder. Browser headless untuk Incode bisa diunduh dari Pengaturan > Incode.
- **Model lokal** (Pengaturan > Model lokal, chat GGUF): tombol Unduh runtime menjalankan `pkg install -y llama-cpp`; pilih file `.gguf`, Universe AI memperkirakan cukup tidaknya RAM, lalu memindahkannya (`mv`) ke `data/models/`. "Keluarkan" mengembalikan file ke folder asal. Konteks, thread, temperature, dan instruksi bisa diatur per model.
- **Aturan model lokal:** Incode hanya menerima model yang punya deep thinking dan berukuran medium (2–6 miliar parameter) atau besar. Pencatat memory hanya kecil/medium; model kecil berjalan di proses terpisah.
- **Suara lokal:** runtime sherpa-onnx diunduh sesuai kebutuhan. Teks ke suara: Piper `.onnx` + `.onnx.json` (mis. ArboTTS) atau arsip `.tar.bz2`. Satu menu **Suara → Teks**; layar pilih file bisa mencentang beberapa file, memberi tahu file yang masih kurang, dan menampilkan syarat tiap jenis model. Format: arsip `.tar.bz2` sherpa-onnx (Whisper, Omnilingual, SenseVoice, Moonshine v1/v2, Zipformer/Transducer, Zipformer CTC, NeMo CTC, Paraformer, WeNet CTC, baik offline maupun streaming; model streaming menampilkan teks kata demi kata saat Anda bicara). **Peredam bising** (GTCRN 0,5 MB, diunduh sekali saat pertama dipakai) aktif secara bawaan untuk model lokal dan bisa dimatikan di Pengaturan > Media; penyedia cloud hanya memakai peredam bawaan browser. Saat model streaming dipakai, server sherpa-onnx berjalan di port acak yang terbuka ke jaringan lokal (programnya tidak punya pilihan alamat) dan dimatikan 3 menit setelah tidak dipakai. **Pengaturan per model** (di kartu model) mengikuti kemampuan model: bahasa, ketelitian, thread, atau kecepatan dan ekspresi suara TTS. Untuk model transducer banyak bahasa dengan tanda `<ID>`, `<EN>`, … (PengChengStarling), bahasa bawaan Indonesia; tanda itu disisipkan lewat salinan decoder, file asli tidak diubah, atau file `.onnx`/`.ort` lepas dari ekspor sherpa-onnx dengan `tokens.txt` di folder yang sama (bagian model dipindahkan, `tokens.txt` disalin; dikembalikan saat model dikeluarkan). `.cact` (Cactus Whistle, mis. ArboASR) didukung lewat mesin Cactus WebAssembly yang dijalankan Node.js: pilih **Suara → Teks**; mesinnya (1,3 MB, dikunci ke satu commit dan diperiksa SHA-256) diunduh dari repo ARBO-TEAM/arbo-asr-id-demo, lisensi mesin Cactus Apache-2.0. `.tflite` dan `.safetensors` belum didukung.
- **Copot paket** (Pengaturan > Tools Termux): label Aman, Tidak aman, Dipakai Universe AI, atau Terkunci (inti Termux). Yang tidak aman harus dikonfirmasi dengan mengetik nama paket.
- **Memory:** catatan dikelompokkan per topik, bisa dibaca, diubah, dihapus, atau diatur lewat kalimat biasa.
- Bahasa tampilan Indonesia/Inggris (Pengaturan > Tampilan).
- **Logo sendiri:** taruh gambar (PNG, JPG, WEBP, GIF, atau ICO) bernama `logo.img` di samping `start.sh`, lalu muat ulang halaman. Cukup ganti nama berkasnya, mis. `cp /sdcard/Download/logoku.png logo.img`. Tampil di sidebar, ikon tab, dan ikon layar utama. Gambar persegi paling pas. SVG tidak diterima.
- **Satu binary Go, tanpa dependensi.** Backend (server, agen Incode, proyek, scan, pencarian web) adalah satu program Go; Node.js tidak diperlukan.

### Obrolan suara

Bicara, AI menjawab dengan suara, lalu mendengarkan lagi. Atur tiga modelnya di **Pengaturan > Obrolan suara**: suara ke teks, model teks (bawaan: sama dengan chat), dan teks ke suara (bawaan: suara browser). Buka lewat menu samping atau tombol suara di kotak pesan yang masih kosong. Ketuk lingkaran untuk mengirim lebih cepat atau memotong jawaban. Tombol mikrofon di sebelahnya tetap untuk mendikte teks. Isi obrolan masuk ke chat biasa. Selagi AI bicara mikrofon diabaikan supaya suaranya tidak terekam ulang.

## Kebutuhan

| Kebutuhan | Keterangan |
|---|---|
| Termux | Dari F-Droid atau GitHub (bukan Play Store versi lama) |
| Go >= 1.21 | `pkg install golang` (untuk membangun engine; dibangun otomatis oleh `start.sh`) |
| unzip | `pkg install unzip` (untuk membuka zip) |
| API key | Minimal satu provider (banyak yang punya paket gratis/berbayar) |
| Chromium (opsional) | Hanya untuk `view_page` / screenshot: `pkg install x11-repo` lalu `pkg install chromium` |

Bisa juga dijalankan di Linux/macOS selama ada Go >= 1.21.

## Pemasangan

```sh
pkg update && pkg upgrade
pkg install golang unzip git
git clone https://github.com/FI-Official/universe.git
cd universe
sh start.sh          # membangun engine bila perlu, lalu menjalankannya
```

Buka **http://localhost:8787** di browser HP.

Folder `data/` dibuat otomatis saat pertama jalan.

## Pemakaian pertama

1. Buka **Settings > Provider**, tambahkan provider dan tempel API key.
2. Ambil daftar model, pilih satu, lalu mulai **Chat**.
3. Untuk Incode: buka tab **Incode**, pilih proyek (folder kerja), atur izin, dan isi model Pekerja di **Settings > Incode**.
4. Untuk pencarian web: **Settings > Pencarian**, pilih mesin (DuckDuckGo tanpa key; lainnya butuh key).
5. Cek alat Termux yang terpasang di **Settings > Tools Termux**.

## Pengaturan (environment variable)

| Variabel | Bawaan | Fungsi |
|---|---|---|
| `PORT` | `8787` | Port server |
| `HOST` | `127.0.0.1` | Alamat dengar. Jangan ubah ke `0.0.0.0` kecuali paham risikonya |
| `DATA_DIR` | `./data` | Lokasi data (config, chat, proyek) |

Contoh: `PORT=9000 sh start.sh`

## Struktur

```
start.sh   titik jalan (membangun engine bila perlu)
engine/    backend Go
public/    antarmuka web
tests/     tes HTTP dan provider tiruan
scripts/   build.sh
docs/      panduan, peta kode, catatan perubahan
logo/ scan/   opsional, diisi sendiri
data/      data pribadi, dibuat otomatis, tidak ikut repo
```

Peta lengkap per file: [docs/PENGEMBANGAN.md](docs/PENGEMBANGAN.md).

## Keamanan (baca ini)

- API key disimpan **polos** di `data/config.json`. Jangan bagikan folder `data/` atau file backup.
- Backup hanya bisa diunduh di HP yang menjalankan Universe AI, walau `HOST` dibuka ke jaringan.
- Incode dapat **menjalankan perintah dan mengubah file** di perangkatmu bila izin disetel "Izinkan". Pakai "Tanya" untuk proyek penting.
- Tanpa login. Biarkan `HOST=127.0.0.1`; membuka ke jaringan berarti siapa pun di jaringan itu bisa memakai API key-mu.
- `web_fetch` hanya memeriksa nama host, belum melindungi dari DNS rebinding.

## Batasan yang diketahui

- `view_page` bergantung pada Chromium headless; belum diuji luas di berbagai perangkat Termux.
- Berkas yang memuat teks literal `</tool>` tidak bisa ditulis lewat `write_file`.
- Pencarian DuckDuckGo lewat scraping bisa diblokir sewaktu-waktu.
- Hasil sangat bergantung pada kualitas model yang dipakai.
- Model lokal diuji dengan `llama-server` tiruan, belum dengan llama.cpp asli di HP. Perkiraan RAM bukan jaminan. Hanya satu model aktif; GGUF terpecah belum didukung. File di `data/models/` ikut membesarkan cadangan folder `data/`.
- Suara lokal dan copot paket hanya diuji dengan program tiruan, belum di HP. Whisper hanya memproses 30 detik pertama rekaman. Runtime suara tersimpan di `data/runtime/`.
- Batas: Perplexity, NVIDIA, Kimi (RPM/TPM perlu Admin Key), DeepSeek, dan Gemini (sebelum kena 429) tidak memberi sisa kuota lewat API key biasa. Deteksi batas diuji dengan server tiruan sesuai dokumentasi, belum dengan API key asli.

## Tes

```sh
sh scripts/build.sh && node --test tests/test.js   # tes HTTP (perlu node hanya untuk tes)
cd engine && go test -race ./...             # tes unit Go
```

## Lisensi

Hak cipta (c) 2026 [FI-Official](https://github.com/FI-Official). Seluruh hak dilindungi.
Komponen pihak ketiga (`marked`, MIT) tetap memakai lisensinya sendiri: `public/vendor/marked.LICENSE`.
Logo/merek penyedia AI milik pemiliknya masing-masing.

Riwayat versi: [docs/CHANGELOG.md](docs/CHANGELOG.md).
