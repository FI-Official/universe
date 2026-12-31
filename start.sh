#!/usr/bin/env sh
cd "$(dirname "$0")" || exit 1
command -v termux-wake-lock >/dev/null 2>&1 && termux-wake-lock
# Bangun engine bila belum ada atau ada berkas .go yang lebih baru.
if [ ! -x engine/universe-engine ] || [ -n "$(find engine \( -name '*.go' -o -name '*.js' \) -newer engine/universe-engine | head -n 1)" ]; then
  sh scripts/build.sh || { echo "Engine gagal dibangun. Pasang Go: pkg install golang"; exit 1; }
fi
# Server versi sebelumnya (nama binary lain) yang masih hidup memegang port dan tetap menyajikan tampilan lama: hentikan.
for p in $(pgrep -f 'engine/[a-z]+-engine$' 2>/dev/null); do
  tr '\0' ' ' 2>/dev/null < "/proc/$p/cmdline" | grep -q universe-engine && continue
  [ -f "/proc/$p/cwd/engine/go.mod" ] && kill "$p" && sleep 1
done
exec engine/universe-engine
