# Peta kode

## Backend (`engine/`, satu package Go)

Go mengharuskan satu package berada dalam satu folder, jadi pengelompokan memakai awalan nama file. File baru mengikuti awalan yang sama.

| Awalan | Isi |
|---|---|
| `main.go` | titik masuk |
| `agent_` | Incode: putaran kerja, alat, proses, instruksi, screenshot |
| `ai_` | provider, model, chat, scan, kuota, batas |
| `data_` | penyimpanan, backup, pulihkan, reset, log |
| `local_` | model dan suara lokal |
| `web_` | server, routing, HTTP, pencarian web |
| `sys_` | file manajer, proyek, paket Termux |
| `internal/` | pencarian chat, pohon proyek |

## Frontend (`public/assets/js/`)

`app/01-core.js` sampai `app/11-nav.js` dimuat berurutan seperti di `index.html` dan berbagi satu lingkup global. `11-nav.js` harus tetap paling akhir. File baru harus ditambahkan di `index.html`. Teks UI beserta terjemahannya ada di `ui.js`.

## Setelah mengubah kode

```sh
sh scripts/build.sh && node --test tests/test.js
cd engine && go test ./...
```
