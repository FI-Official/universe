Folder uji untuk fitur Scan model (Pengaturan > Provider > Scan model).

Taruh berkas contoh di sini, dengan nama persis:
  gambar.png   (atau gambar.jpg / gambar.jpeg / gambar.webp)  -> menguji Vision. Gambar KECIL (maks 1,5 MB).
  suara.mp3    (atau suara.wav / suara.m4a / suara.ogg / suara.webm / suara.flac) -> menguji Suara -> Teks. Beberapa detik saja (maks 3 MB).
  dokumen.pdf  -> menguji baca Dokumen. PDF kecil (maks 3 MB). Tanpa berkas ini dipakai PDF buatan bawaan.

  kunci.txt    -> jawaban yang diharapkan dari ketiga berkas, satu baris "nama = kata | kata lain". GANTI BERKAS = GANTI KUNCINYA.

Vision dan Dokumen tetap akurat tanpa berkas atau kunci: ada tantangan angka acak buatan sebagai penentu.
Audio hanya bisa dibuktikan bila kunci "suara" cocok dengan isi rekaman; kalau tidak cocok, hasilnya "belum pasti".
Tanpa suara.*, Audio tidak diuji dan model Suara -> Teks dilewati.
Teks, Berpikir, Buat gambar, dan Teks -> Suara memakai prompt contoh bawaan.
