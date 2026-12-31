'use strict';
// Obrolan suara: dengar -> suara-ke-teks -> model teks -> teks-ke-suara, berulang. Pesannya masuk ke chat biasa.
// Setengah dupleks: mikrofon diabaikan selagi AI berpikir atau bicara, supaya suaranya sendiri tidak ikut direkam.

// Deteksi bicara dari kerasnya tiap potongan audio; ambangnya mengikuti bising latar. Hasil: 'start', 'end', atau null.
function makeVad({ quietMs = 1100, maxMs = 30000 } = {}) {
  let floor = Infinity, seen = 0, loud = 0, quiet = 0, len = 0, on = false;
  const feed = (rms, ms) => {
    if (seen < 4) { seen++; floor = Math.min(floor, rms); return null; } // setengah detik pertama: ukur bising latar
    const hit = rms > Math.min(Math.max(0.015, floor * 2.5), 0.06);
    if (!on) {
      if (!hit) floor = rms < floor ? rms : floor + (rms - floor) * 0.02;
      loud = hit ? loud + 1 : 0;
      if (loud < 2) return null; // satu letupan pendek bukan bicara
      on = true; quiet = len = 0;
      return 'start';
    }
    len += ms; quiet = hit ? 0 : quiet + ms;
    if (quiet < quietMs && len < maxMs) return null;
    feed.reset();
    return 'end';
  };
  feed.reset = () => { on = false; loud = 0; };
  return feed;
}
// Batas potongan yang sudah boleh dibacakan selagi jawaban masih ditulis: akhir kalimat, minimal `min` huruf, di luar blok kode.
function nextChunk(text, from, final, min) {
  if (final) return text.length;
  const re = /[.!?…:](?=\s)|\n/g;
  re.lastIndex = from;
  for (let m; (m = re.exec(text));) {
    const end = m.index + 1;
    if (end - from >= min && (text.slice(0, end).split('```').length & 1)) return end;
  }
  return from;
}
function wavOf(chunks) { // potongan float 16 kHz -> WAV
  const n = chunks.reduce((s, c) => s + c.length, 0), v = new DataView(new ArrayBuffer(44 + n * 2));
  const w = (o, s) => [...s].forEach((ch, i) => v.setUint8(o + i, ch.charCodeAt(0)));
  w(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); w(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true);
  v.setUint32(24, 16000, true); v.setUint32(28, 32000, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true); w(36, 'data'); v.setUint32(40, n * 2, true);
  let o = 44;
  for (const c of chunks) for (const x of c) { v.setInt16(o, Math.max(-1, Math.min(1, x)) * 0x7fff, true); o += 2; }
  return v.buffer;
}

const VOICE_PROMPT = 'Kamu sedang dalam obrolan suara: jawabanmu akan dibacakan. Jawab singkat dengan bahasa percakapan, dalam bahasa pengguna, tanpa Markdown, daftar, kode, atau emoji.';
const VSTATE = { listen: ['Mendengarkan…', 'Ketuk lingkaran bila sudah selesai bicara'], think: ['Berpikir…', 'Ketuk lingkaran untuk membatalkan'], speak: ['Berbicara…', 'Ketuk lingkaran untuk memotong'], wait: ['Menyiapkan mikrofon…', ''] };
let V = null; // sesi yang sedang terbuka

const voiceModel = () => { const st = S.cfg.settings; return st.voiceProvider ? [st.voiceProvider, st.voiceModel] : [S.chat.provider, S.chat.model]; };
const browserTTS = () => { const p = S.cfg.settings.ttsProvider; return !p || p === 'browser'; };
function voiceMissing() { // alasan belum bisa dimulai; '' = siap
  const [p, m] = voiceModel();
  if (!FEAT.mic()[0]) return 'Atur model suara-ke-teks dulu.';
  if (!provOf(p) || !m) return 'Pilih model teks untuk obrolan suara.';
  if (browserTTS() ? !('speechSynthesis' in window) : !S.cfg.settings.ttsModel) return 'Atur model teks-ke-suara dulu.';
  return '';
}

function voiceState(s) {
  V.state = s; V.d.dataset.state = s;
  [V.stat.textContent, V.hint.textContent] = VSTATE[s];
  V.orb.style.removeProperty('--lv');
}
function voiceListen() {
  V.chunks = V.live = null; V.pre = []; V.vad.reset();
  V.deaf = Date.now() + 300; // ekor suara dari speaker
  voiceState('listen');
}
const voiceHush = () => { window.speechSynthesis?.cancel(); V?.audio?.pause(); };

async function openVoice() {
  if (V) return;
  if (S.busy) return toast('Tunggu jawaban selesai dulu.');
  if (S.rec) return toast('Selesaikan rekaman dulu.');
  const why = voiceMissing();
  if (why) { toast(why); return openSettings('voice'); }
  if (!navigator.mediaDevices?.getUserMedia) return toast('Mikrofon hanya jalan di alamat http://localhost atau HTTPS.');
  stopSpeak();
  let toSettings = false;
  const orb = h('button', { type: 'button', class: 'v-orb', 'aria-label': 'Ketuk lingkaran', onclick: voiceTap });
  const stat = h('strong', { role: 'status' }), hint = h('small', { class: 'mute' }), cap = h('p', { class: 'v-cap' });
  const d = h('dialog', { id: 'voice', 'aria-label': 'Obrolan suara' },
    h('div', { class: 'v-top' }, h('strong', {}, 'Obrolan suara'), iconBtn('gear', 'Pengaturan obrolan suara', () => { toSettings = true; d.close(); }), iconBtn('x', 'Akhiri obrolan suara', () => d.close())),
    h('div', { class: 'v-mid' }, orb, stat, hint, cap));
  const me = V = { d, orb, stat, hint, cap, turn: 0, vad: makeVad(), pre: [] };
  d.addEventListener('close', () => { endVoice(); if (toSettings) openSettings('voice'); });
  document.body.append(d); d.showModal();
  voiceState('wait');
  try {
    const st = S.cfg.settings;
    const stream = await navigator.mediaDevices.getUserMedia({ audio: { noiseSuppression: st.denoise !== false, echoCancellation: true, autoGainControl: true } });
    if (V !== me) return stream.getTracks().forEach((t) => t.stop()); // sudah ditutup selagi menunggu izin
    me.stream = stream;
    me.ac = new AudioContext({ sampleRate: 16000 });
    const node = me.ac.createScriptProcessor(2048, 1, 1);
    node.onaudioprocess = (e) => voiceAudio(new Float32Array(e.inputBuffer.getChannelData(0)));
    me.ac.createMediaStreamSource(stream).connect(node);
    node.connect(me.ac.destination);
    me.ac.resume();
    me.online = st.sttProvider === 'local' && /^online_/.test(provOf('local')?.models.find((m) => m.id === st.sttModel)?.sttKind || '');
    if (me.online) { const warm = liveSTT(st.sttModel, () => {}, () => setTimeout(() => warm.close())); } // muat model sekarang, bukan setelah kalimat pertama
    navigator.wakeLock?.request('screen').then((l) => (V === me ? (me.wake = l) : l.release())).catch(() => {});
    voiceListen();
  } catch (e) { if (V === me) { stat.textContent = 'Mikrofon tidak bisa dipakai'; cap.textContent = e.message; } }
}
function endVoice() {
  const v = V;
  if (!v) return;
  v.turn++; voiceHush(); V = null;
  v.live?.close(); v.stream?.getTracks().forEach((t) => t.stop()); v.ac?.close(); v.wake?.release(); v.d.remove();
}

function voiceAudio(buf) {
  if (!V || V.state !== 'listen' || Date.now() < V.deaf) return;
  const rms = Math.sqrt(buf.reduce((s, x) => s + x * x, 0) / buf.length);
  V.orb.style.setProperty('--lv', Math.min(1, rms * 8).toFixed(2));
  const ev = V.vad(rms, buf.length / 16);
  if (V.chunks) {
    V.chunks.push(buf); V.live?.push(buf);
    if (ev === 'end') voiceTurn();
    return;
  }
  V.pre.push(buf);
  if (V.pre.length > 6) V.pre.shift(); // ±0,8 dtk sebelum terdeteksi, supaya awal kata tidak terpotong
  if (ev !== 'start') return;
  V.chunks = V.pre.splice(0);
  V.cap.textContent = '';
  if (V.online) { // teks muncul kata per kata
    const me = V, live = (V.live = liveSTT(S.cfg.settings.sttModel, (t) => V === me && t && (me.cap.textContent = t)));
    V.chunks.forEach((c) => live.push(c));
  }
}
function voiceTap() {
  if (!V) return;
  if (V.state === 'listen') { if (V.chunks) { V.vad.reset(); voiceTurn(); } return; }
  if (V.state === 'think' || V.state === 'speak') { V.turn++; voiceHush(); stop(); voiceListen(); }
}

// Satu giliran: ucapan pengguna -> teks -> jawaban AI -> dibacakan.
async function voiceTurn() {
  const me = V, chunks = me.chunks, live = me.live, turn = ++me.turn;
  const alive = () => V === me && me.turn === turn;
  me.chunks = me.live = null;
  voiceState('think');
  try {
    let text = live ? await live.done() : null; // null: bukan model streaming, atau server streaming gagal
    if (!alive()) return;
    if (text === null) text = await sttPost(wavOf(chunks));
    if (!alive()) return;
    text = (text || '').trim();
    if (!text) return voiceListen();
    me.cap.textContent = text;
    const chat = S.chat, [provider, model] = voiceModel();
    chat.messages.push({ id: uid(), role: 'user', content: text, ts: Date.now() });
    if (chat.messages.length === 1) { chat.title = text.slice(0, 50); $('#title').textContent = chat.title; }
    const done = go({ provider, model, system: VOICE_PROMPT }), a = chat.messages.at(-1);
    const speaker = voiceSpeaker(me, alive);
    let pos = 0, first = true;
    const feed = (final) => {
      const raw = split(a)[1];
      for (let end; (end = nextChunk(raw, pos, final, first ? 1 : 160)) > pos;) { // potongan pertama sependek mungkin, lalu digabung supaya hemat permintaan
        const t = plainText(raw.slice(pos, end));
        pos = end;
        if (t) { speaker.say(t); first = false; }
      }
    };
    const timer = setInterval(() => alive() && feed(false), 150);
    try { await done; } finally { clearInterval(timer); }
    quotaLoad();
    if (!alive()) return;
    if (a.error) throw new Error(a.error);
    feed(true);
    await speaker.wait();
    if (alive()) voiceListen();
  } catch (e) {
    if (!alive()) return;
    voiceListen();
    me.cap.textContent = e.message;
  }
}
// Antrean bicara: audio potongan berikutnya dibuat selagi yang sekarang diputar, urutannya tetap.
function voiceSpeaker(me, alive) {
  let make = Promise.resolve(), play = Promise.resolve();
  const show = (t) => { voiceState('speak'); me.cap.textContent = t; };
  const fail = (e) => { if (alive()) me.cap.textContent = 'Suara gagal: ' + e.message; };
  return {
    say(text) {
      const got = browserTTS() ? null : make.then(() => (alive() ? ttsBlob(text) : null));
      if (got) make = got.catch(() => {});
      play = play.then(async () => {
        const blob = got && await got;
        if (!alive()) return;
        show(text);
        if (!got) {
          return new Promise((ok) => {
            const u = new SpeechSynthesisUtterance(text);
            u.lang = S.cfg.settings.sttLang === 'en' ? 'en-US' : 'id-ID';
            u.onend = u.onerror = ok;
            speechSynthesis.speak(u);
          });
        }
        const url = URL.createObjectURL(blob);
        me.audio = new Audio(url);
        await new Promise((ok, no) => {
          me.audio.onended = ok; me.audio.onerror = () => no(new Error('audio tidak bisa diputar'));
          me.audio.play().catch(no);
        }).finally(() => URL.revokeObjectURL(url));
      }).catch(fail);
    },
    wait: () => play,
  };
}

if (typeof module === 'object') module.exports = { makeVad, nextChunk, wavOf };
