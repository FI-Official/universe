<div align="center">

<div align="center">

<img src="docs/logo.svg"
     alt="Universe AI logo"
     width="135"
     style="border: 1px solid #FFFFFF; border-radius: 18px; padding: 6px;">

# Universe AI

**Ruang kerja AI lokal untuk Termux dan Android**

Chat multi-provider · Scan kemampuan model · Incode coding agent · Model lokal · Suara

<br>

![Version](https://img.shields.io/badge/version-0.1.9%20Beta-64748b?style=flat-square)
![Platform](https://img.shields.io/badge/platform-Termux%20%7C%20Android-64748b?style=flat-square)
![Backend](https://img.shields.io/badge/backend-Go-64748b?style=flat-square)
![License](https://img.shields.io/badge/license-Proprietary-64748b?style=flat-square)

[**Panduan**](docs/PANDUAN.md) · [**Pengembangan**](docs/PENGEMBANGAN.md) · [**Changelog**](docs/CHANGELOG.md)

</div>

---

Universe AI adalah ruang kerja AI yang berjalan secara lokal di Termux. Gunakan berbagai penyedia model dalam satu antarmuka, periksa kemampuan model melalui fitur Scan, dan kerjakan proyek pemrograman dengan **Incode**, agen coding yang dapat membaca, menulis, serta menjalankan perintah sesuai izin yang diberikan.

> [!IMPORTANT]
> **Lisensi penggunaan terbatas.** Universe AI bukan perangkat lunak open source. Program boleh digunakan dan dijalankan apa adanya, tetapi tidak boleh diubah, disalin ulang, atau ditiru. Lihat bagian [Lisensi](#lisensi).

## Tampilan aplikasi

<p align="center">
  <img src="docs/screenshots/chat.png" alt="Tampilan Chat Universe AI" width="48%">
  <img src="docs/screenshots/incode.png" alt="Tampilan Incode Universe AI" width="48%">
</p>
<p align="center">
  <img src="docs/screenshots/menu.png" alt="Menu Universe AI" width="48%">
  <img src="docs/screenshots/pengaturan.png" alt="Pengaturan Universe AI" width="48%">
</p>

## Fitur utama

### Chat dan penyedia model

- **Multi-provider:** mendukung API OpenAI-compatible (Groq, OpenRouter, NVIDIA NIM, LLM7, dan lainnya), Anthropic, serta Gemini.
- **Penyimpanan lokal:** API key, persona, memory, dan riwayat chat disimpan sebagai file JSON di perangkat.
- **Pencarian web opsional:** DuckDuckGo, Tavily, Brave, Serper, atau SearXNG.
- **Obrolan suara:** bicara, dengarkan jawaban AI, lalu lanjutkan percakapan. Model suara ke teks, model teks, dan teks ke suara dapat diatur secara terpisah.

### Scan dan uji kemampuan model

Buka **Pengaturan → Provider** untuk memperbarui daftar model dari provider dan menguji kemampuan setiap model.

Pengujian mencakup teks, gambar (`gambar.*`), PDF (`dokumen.pdf`), dan audio (`suara.*`) di folder `scan/`. Kemampuan hanya ditandai tersedia jika jawaban memenuhi pemeriksaan yang ditentukan: cocok dengan `scan/kunci.txt`, atau—untuk gambar dan PDF—berhasil menjawab tantangan angka acak.

Informasi Gratis / Terbatas / Berbayar diambil dari bukti pengujian. Model yang tidak tersedia disembunyikan. Model yang tidak diterima sebagai chat juga dicoba untuk tugas Suara → Teks dan Teks → Suara.

### Incode — agen coding

Incode membantu mengerjakan proyek melalui beberapa sesi chat per proyek. Agen dapat menggunakan alat berikut:

- Membaca, menulis, dan mengedit file.
- Menjalankan perintah.
- Menggunakan `web_search`, `web_fetch`, dan `view_page`.
- Membuka hasil melalui tombol Run di tab browser.
- Memeriksa tampilan halaman hasil melalui screenshot menggunakan `view_page`.
- Menampilkan ringkasan file yang berubah dan potongan kode setelah tugas selesai.

**Kontrol dan pengaturan Incode:**

- Izin per kategori: baca, tulis, jalankan, dan web — masing-masing dapat diatur ke **Izinkan**, **Tanya**, atau **Tolak**.
- Tiga peran model: **Pekerja** (coding dengan dua slot cadangan), **Pembaca** (vision dengan dua slot), dan **Pemformat** (merapikan jawaban akhir).
- Batas waktu berpikir dan token keluaran per langkah.
- Model yang hanya berpikir dapat dipindahkan ke model cadangan.
- Pergantian model otomatis ketika terjadi kegagalan, dengan jeda (*cooldown*) yang dapat diatur.
- Tugas tetap berjalan di server meskipun browser ditutup.

### Model lokal dan suara

- **Model lokal:** menjalankan chat dengan model GGUF melalui `llama.cpp`. Universe AI dapat memperkirakan kecukupan RAM sebelum model dipindahkan ke `data/models/`.
- **Pengaturan per model:** konteks, thread, temperature, dan instruksi.
- **Suara lokal:** runtime `sherpa-onnx` diunduh sesuai kebutuhan.
- **Teks ke suara:** mendukung Piper `.onnx` + `.onnx.json` (misalnya ArboTTS) atau arsip `.tar.bz2`.
- **Suara ke teks:** mendukung sejumlah format model sherpa-onnx, termasuk Whisper, Omnilingual, SenseVoice, Moonshine, Zipformer, NeMo CTC, Paraformer, dan WeNet CTC.
- **Peredam bising:** GTCRN berukuran sekitar 0,5 MB, diunduh saat pertama kali digunakan. Aktif secara bawaan untuk model lokal dan dapat dimatikan.
- **ArboASR/Cactus:** format `.cact` didukung melalui mesin Cactus WebAssembly yang dijalankan Node.js.

Untuk daftar format, aturan pemilihan file, dan detail implementasi suara, baca [Panduan](docs/PANDUAN.md).

### Pengelolaan perangkat dan data

- **File Manager:** mengelola file di folder Termux dan penyimpanan HP setelah `termux-setup-storage`. Mendukung pratinjau gambar, audio, video, PDF, dan teks.
- **Backup dan pulihkan:** membuat satu file ZIP berisi data pengguna dan folder proyek Incode. Arsip ini **juga berisi API key**.
- **Setel ulang pabrik:** menghapus folder `data/`, termasuk chat, API key, pengaturan, memory, model lokal, suara, runtime, dan log. Penghapusan paket unduhan Universe AI serta folder proyek Incode dapat dipilih sebagai tambahan.
- **Tools Termux:** menampilkan status paket sebagai Aman, Tidak aman, Dipakai Universe AI, atau Terkunci.
- **Memory:** catatan dikelompokkan per topik dan dapat dibaca, diubah, dihapus, atau diatur melalui kalimat biasa.
- **Bahasa antarmuka:** Indonesia dan Inggris.
- **Logo sendiri:** gunakan file PNG, JPG, WEBP, GIF, atau ICO bernama `logo.img` di samping `start.sh`, lalu muat ulang halaman. SVG tidak diterima untuk logo pengguna.

### Kuota dan diagnostik developer

- **Kuota provider:** menampilkan meter penggunaan beserta asal data. Batas tertentu dideteksi otomatis, sedangkan batas lain dapat diisi sendiri.
- **Perhitungan penggunaan:** Universe AI menghitung pemakaian yang melewati aplikasinya melalui `data/usage.jsonl` selama 40 hari. Pemakaian di luar Universe AI tidak terlihat.
- **Penjaga Incode:** dapat memindahkan pekerjaan ke model cadangan sebelum kuota yang diketahui habis.
- **Log developer:** kejadian halaman, tombol, permintaan, panggilan model, alat Incode, dan galat dicatat lokal di `data/dev/` selama 14 hari. Kunci API disamarkan.
- **Laporan masalah:** ikon bendera di bawah jawaban AI membuat laporan `.md`. Log juga dapat diunduh sebagai ZIP.

## Kebutuhan

| Komponen | Keterangan |
|---|---|
| Perangkat | Android dengan Termux |
| Termux | Versi dari F-Droid atau GitHub; bukan versi lama dari Play Store |
| Go | Versi `1.21` atau lebih baru; dipakai untuk membangun engine |
| unzip | Untuk membuka arsip ZIP |
| API key | Minimal satu provider untuk menggunakan model cloud |
| Chromium | Opsional; diperlukan untuk `view_page` dan screenshot Incode |

Universe AI juga dapat dijalankan di Linux/macOS selama tersedia Go `1.21` atau lebih baru.

## Instalasi

Jalankan perintah berikut di Termux:

```sh
pkg update && pkg upgrade
pkg install golang unzip git

git clone https://github.com/FI-Official/universe.git
cd universe

sh start.sh
```

`start.sh` akan membangun engine jika diperlukan, kemudian menjalankan server.

Buka alamat berikut melalui browser di perangkat yang sama:

```text
http://localhost:8787
```

Folder `data/` akan dibuat otomatis saat pertama kali dijalankan.

### Penggunaan pertama

1. Buka **Settings → Provider**.
2. Tambahkan provider dan masukkan API key.
3. Perbarui daftar model, pilih model, lalu mulai **Chat**.
4. Untuk menggunakan Incode, buka tab **Incode**, pilih folder proyek, atur izin, dan tentukan model Pekerja di **Settings → Incode**.
5. Untuk pencarian web, buka **Settings → Pencarian** lalu pilih mesin pencari. DuckDuckGo tidak membutuhkan API key; mesin lainnya membutuhkan key.
6. Periksa paket Termux melalui **Settings → Tools Termux**.

## Konfigurasi

Universe AI menyediakan environment variable berikut:

| Variabel | Default | Fungsi |
|---|---:|---|
| `PORT` | `8787` | Port server |
| `HOST` | `127.0.0.1` | Alamat server untuk menerima koneksi |
| `DATA_DIR` | `./data` | Lokasi penyimpanan data, konfigurasi, chat, dan proyek |

Contoh menjalankan server pada port lain:

```sh
PORT=9000 sh start.sh
```

> [!WARNING]
> Sebaiknya biarkan `HOST=127.0.0.1`. Jangan mengubahnya menjadi `0.0.0.0` kecuali memahami risikonya. Universe AI tidak memiliki login; membuka server ke jaringan dapat membuat orang lain di jaringan tersebut menggunakan API key yang tersimpan.

## Struktur proyek

```text
universe/
├── docs/           # Panduan, dokumentasi pengembangan, changelog, screenshot
├── engine/         # Backend Go
├── logo/           # Aset logo
├── public/         # Antarmuka web
├── scan/           # Berkas uji kemampuan model
├── scripts/        # Skrip build
├── tests/          # Tes HTTP dan provider tiruan
├── start.sh        # Titik masuk: build bila perlu, lalu jalankan
└── README.md
```

Folder `data/` dibuat otomatis ketika aplikasi pertama kali berjalan dan tidak disertakan dalam repository. Peta kode yang lebih lengkap tersedia di [docs/PENGEMBANGAN.md](docs/PENGEMBANGAN.md).

## Keamanan

Perhatikan hal-hal berikut sebelum menggunakan Universe AI:

- API key disimpan **tanpa enkripsi** di `data/config.json`. Jangan membagikan folder `data/` atau file backup.
- Arsip backup berisi data pengguna dan API key.
- Incode dapat menjalankan perintah dan mengubah file jika izin terkait disetel ke **Izinkan**. Gunakan **Tanya** untuk proyek penting.
- Universe AI tidak memiliki sistem login. Pertahankan `HOST=127.0.0.1` agar server hanya dapat diakses secara lokal.
- Fitur `web_fetch` memeriksa nama host, tetapi belum melindungi dari serangan DNS rebinding.
- Server sherpa-onnx untuk model streaming membuka port acak ke jaringan lokal dan akan dimatikan setelah tiga menit tidak digunakan.

## Batasan yang diketahui

Beberapa fitur masih memiliki batasan atau belum diuji pada perangkat Android secara langsung:

- `view_page` bergantung pada Chromium headless dan belum diuji luas di berbagai perangkat Termux.
- File yang memuat teks literal `</tool>` tidak dapat ditulis melalui `write_file`.
- Pencarian DuckDuckGo menggunakan scraping dan dapat sewaktu-waktu diblokir.
- Hasil penggunaan sangat bergantung pada kualitas model dan provider yang dipilih.
- Model lokal diuji menggunakan `llama-server` tiruan, belum dengan llama.cpp asli di HP. Perkiraan RAM bukan jaminan; hanya satu model aktif dan GGUF terpecah belum didukung.
- Suara lokal dan fitur copot paket diuji menggunakan program tiruan, belum di HP. Whisper hanya memproses 30 detik pertama rekaman.
- Beberapa informasi batas kuota tidak tersedia melalui API key biasa. Deteksi kuota diuji dengan server tiruan sesuai dokumentasi, belum dengan API key asli.

Lihat [CHANGELOG](docs/CHANGELOG.md) untuk perubahan dan perbaikan pada setiap versi.

## Pengujian

```sh
# Tes HTTP (Node.js diperlukan hanya untuk pengujian)
sh scripts/build.sh && node --test tests/test.js

# Tes unit Go
cd engine && go test -race ./...
```

## Lisensi

Hak cipta © 2026 [FI-Official](https://github.com/FI-Official). Seluruh hak dilindungi.

Universe AI **bukan open source**. Penggunaan diperbolehkan sebatas menjalankan program apa adanya. Dilarang mengubah, menyalin ulang, atau meniru program ini.

Komponen pihak ketiga tetap mengikuti lisensinya masing-masing. Contohnya, `marked` menggunakan MIT; lihat `public/vendor/marked.LICENSE`. Logo dan merek penyedia AI merupakan milik pemiliknya masing-masing.

---

<div align="center">

**Universe AI** · Built for a local AI workspace

[README](README.md) · [Panduan](docs/PANDUAN.md) · [Changelog](docs/CHANGELOG.md)

</div>
