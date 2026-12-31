#!/usr/bin/env sh
# Membangun backend: engine/universe-engine. Dipakai start.sh (hanya bila perlu); bisa dijalankan sendiri: sh scripts/build.sh
cd "$(dirname "$0")/../engine" || exit 1
command -v go >/dev/null 2>&1 || { echo "Go belum terpasang: pkg install golang"; exit 1; }
go build -o universe-engine . || exit 1
for f in *-engine; do [ "$f" = universe-engine ] || rm -f "$f"; done # binary lama dengan nama lain
echo "Engine siap."
