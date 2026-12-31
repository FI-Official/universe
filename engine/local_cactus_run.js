// Menjalankan model .cact (Cactus Whistle) lewat mesin Cactus WebAssembly.
// node local_cactus_run.js <cactus.js> <model.cact> <audio.wav 16 kHz mono 16-bit> [kode bahasa]
'use strict';
const fs = require('fs');

function samples(b) {
  let fmt = false;
  for (let off = 12; off + 8 <= b.length;) {
    const id = b.toString('latin1', off, off + 4), len = b.readUInt32LE(off + 4);
    if (id === 'fmt ') fmt = b.readUInt16LE(off + 8) === 1 && b.readUInt16LE(off + 10) === 1 && b.readUInt32LE(off + 12) === 16000 && b.readUInt16LE(off + 22) === 16;
    if (id === 'data' && fmt) {
      const pcm = new Float32Array(Math.min(len, b.length - off - 8) >> 1);
      for (let i = 0; i < pcm.length; i++) pcm[i] = b.readInt16LE(off + 8 + i * 2) / 32768;
      return pcm;
    }
    off += 8 + len + (len & 1);
  }
  throw new Error('audio harus WAV 16 kHz mono 16-bit');
}

// Rekaman pelan dikeraskan (maksimal 6x). Mengembalikan false bila isinya hening.
function prepare(pcm) {
  let sum = 0, peak = 0;
  for (let i = 0; i < pcm.length; i += 320) { // bingkai 20 ms
    let f = 0;
    const end = Math.min(i + 320, pcm.length);
    for (let k = i; k < end; k++) f += pcm[k] * pcm[k];
    sum += f;
    peak = Math.max(peak, Math.sqrt(f / (end - i)));
  }
  if (peak < 0.0012) return false;
  const rms = Math.sqrt(sum / pcm.length);
  if (rms >= 0.0018 && rms < 0.125) {
    const gain = Math.min(0.125 / rms, 6);
    for (let i = 0; i < pcm.length; i++) pcm[i] = Math.max(-0.95, Math.min(0.95, pcm[i] * gain));
  }
  return true;
}

async function main() {
  const [engine, model, audio, lang = ''] = process.argv.slice(2);
  const pcm = samples(fs.readFileSync(audio));
  const M = await require(require('path').resolve(engine))({ print: (s) => console.error(s), printErr: (s) => console.error(s) });
  const fail = (what) => { throw new Error(what + ': ' + M.UTF8ToString(M._cactus_last_error())); };
  const put = (bytes) => {
    const p = M._malloc(bytes.length);
    if (!p) throw new Error('memori tidak cukup');
    M.HEAPU8.set(bytes, p);
    return p;
  };
  const weights = fs.readFileSync(model);
  const w = put(weights);
  if (M._cactus_load(w, BigInt(weights.length)) !== 0) fail('model ditolak');
  M._free(w);
  if (!prepare(pcm)) return { text: '' };
  const data = put(new Uint8Array(pcm.buffer)), code = put(Buffer.from(lang + '\0')), words = put(Buffer.from('\0'));
  const cap = Math.max(65536, Math.ceil(pcm.length / 16000) * 16384), out = M._malloc(cap);
  if (M._cactus_transcribe(data, pcm.length, code, words, 0, out, cap) < 0) fail('transkripsi gagal');
  return JSON.parse(M.UTF8ToString(out));
}

main().then((r) => console.log(JSON.stringify(r)), (e) => { console.error(e.message); process.exitCode = 1; });
