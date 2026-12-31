# Catatan perubahan

## V.0.1.9 Beta (30 Desember 2026)

- Baru: halaman Tentang di Pengaturan.
- File `engine/` diberi awalan per kelompok (lihat PENGEMBANGAN.md).

- Nama aplikasi menjadi **Universe AI** di layar, pesan, kode, dan dokumentasi (binary `engine/universe-engine`, variabel `UNIVERSE_*`). Data tersimpan tidak berubah.
- Baru: **Pulihkan data** dari zip cadangan. Program unduhan dan paket tidak dicadangkan maupun dipulihkan.
- `sh start.sh` menghentikan server versi lama yang masih berjalan.
- Baru: **Backup** di Pengaturan > Data (konfirmasi, lalu zip diunduh otomatis).
- Alat Incode tidak boleh memanggil API Universe AI sendiri lewat `run_command`.
- Ikon tab berhuruf U.
- Baru: folder `docs/`; `.gitignore` diperbarui.

## V.0.0.48

- Tekan kembali dua kali menampilkan konfirmasi keluar; server tetap berjalan.
- Setel ulang pabrik di Pengaturan > Data.

## V.0.0.47

- Daftar pilihan model disaring sesuai kemampuan yang dibutuhkan fitur (teks, coding, gambar, suara), termasuk di Incode.

## V.0.0.46

- Scan model: batas pemakaian tidak lagi dianggap "berbayar"; model tidak didukung dan klasifikasi dikenali.
- Pesan yang lebih jelas saat API key belum diisi.
- Log pengembang mencatat permintaan ke provider, hasil scan, serta gambar dan suara.

Versi sebelum V.0.0.46 tidak dicantumkan di file ini.
