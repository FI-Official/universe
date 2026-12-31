# Panduan Universe AI

## Memasang atau memperbarui

```sh
pkg install golang unzip
pkill -f 'engine/.*-engine'    # hentikan server yang masih berjalan, termasuk versi lama
unzip -o universe-V0.1.9-beta-patch.zip -d ~/universe
cd ~/universe && sh scripts/build.sh && sh start.sh
```

Bila folder aplikasi belum bernama `universe`, ganti dulu: `mv ~/NAMA_FOLDER_LAMA ~/universe`. Buka http://localhost:8787, lalu muat ulang halaman. Data di `data/` tetap dipakai.

## Pemakaian pertama

1. **Pengaturan > Provider**: tambah provider, isi API key, jalankan Scan.
2. Pilih model, lalu mulai chat.
3. **Incode**: buat atau pilih proyek, atur izin dan model di Pengaturan > Incode.

## Backup dan pemulihan

**Membuat:** Pengaturan > Data > **Backup semua data** > Cadangkan. File `universe-backup-TANGGAL-JAM.zip` masuk ke folder Unduhan.

| Ikut | Tidak ikut |
|---|---|
| Chat, API key, pengaturan, memory, persona | Program unduhan (`data/runtime/`, paket Termux) |
| Model lokal dan suara yang Anda tambahkan | `node_modules`, venv Python, `__pycache__`, tautan |
| Log, kuota, cache suara, tangkapan layar | `logo/`, `logo.img`, `scan/` |
| Folder proyek Incode | |

File ini **berisi API key**. Jangan dibagikan atau diunggah ke tempat umum.

**Memulihkan:** Pengaturan > Data > **Pulihkan data** > pilih file zip > Pulihkan. Server memulai ulang sendiri.

- Data yang ada di cadangan menggantikan data sekarang. Data lama dipindah ke `data/.sebelum-pulih/` (hanya yang terakhir disimpan).
- File proyek yang sudah ada tidak ditimpa. Folder proyek yang tidak ditemukan dipulihkan ke `~/project/NAMA`.
- Sediakan ruang kosong sekitar dua kali ukuran cadangan.
- Setelahnya, unduh lagi runtime model lokal dan suara dari Pengaturan.
- Hanya pulihkan file cadangan buatan Anda sendiri: isinya menentukan API key, alamat provider, dan izin Incode.

## Setel ulang pabrik

Pengaturan > Data > **Reset Universe AI**, ketik `RESET`. Semua data dihapus permanen, jadi **backup dulu**.

## Masalah umum

| Gejala | Tindakan |
|---|---|
| "Port 8787 sudah dipakai" | `pkill -f 'engine/.*-engine'`, lalu `sh start.sh` |
| Engine gagal dibangun | `pkg install golang`, lalu `sh scripts/build.sh` |
| Tampilan masih lama | Muat ulang halaman; tutup tab lama |
| Jawaban AI bermasalah | Ikon bendera di bawah jawaban, atau Pengaturan > Developer > Unduh log |
