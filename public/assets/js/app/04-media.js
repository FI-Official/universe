// ---------- lampiran, suara ----------
const TEXTEXT = /\.(txt|md|json|csv|tsv|js|mjs|ts|tsx|jsx|py|html|css|xml|ya?ml|toml|ini|sh|log|sql|c|h|cpp|java|go|rs|rb|php|kt|swift)$/i;
async function shrink(f) { // foto kamera besar -> maks 2048 px, supaya tidak melewati batas provider
  if (!/^image\/(png|jpe?g|webp)$/.test(f.type)) return f;
  try {
    const bm = await createImageBitmap(f), k = Math.min(1, 2048 / Math.max(bm.width, bm.height));
    if (k === 1 && f.size < 3e6) return f;
    const c = h('canvas', { width: Math.round(bm.width * k), height: Math.round(bm.height * k) });
    c.getContext('2d').drawImage(bm, 0, 0, c.width, c.height);
    return (await new Promise((ok) => c.toBlob(ok, 'image/jpeg', 0.88))) || f;
  } catch { return f; }
}
async function addFiles(list, into = S.files, after = renderChips) { // Incode memakai daftar dan penggambar chip sendiri
  for (const f of list) {
    if (f.size > 30e6) { toast(`${f.name} terlalu besar (maks 30 MB).`); continue; }
    if (f.type.startsWith('text/') || TEXTEXT.test(f.name)) into.push({ name: f.name, mime: f.type || 'text/plain', text: await f.text() });
    else { const b = await shrink(f); into.push({ name: f.name || 'berkas', mime: b.type || f.type || 'application/octet-stream', data: await b64(b) }); }
  }
  after();
}
async function toWav(blob) { // rekaman browser (webm/mp4) -> WAV 16 kHz mono, diterima semua provider
  const ctx = new (window.AudioContext || window.webkitAudioContext)();
  const buf = await ctx.decodeAudioData(await blob.arrayBuffer());
  ctx.close();
  const rate = 16000, n = Math.max(1, Math.round(buf.duration * rate)), off = new OfflineAudioContext(1, n, rate), src = off.createBufferSource();
  src.buffer = buf; src.connect(off.destination); src.start();
  const pcm = (await off.startRendering()).getChannelData(0), v = new DataView(new ArrayBuffer(44 + n * 2));
  const w = (o, s) => [...s].forEach((ch, i) => v.setUint8(o + i, ch.charCodeAt(0)));
  w(0, 'RIFF'); v.setUint32(4, 36 + n * 2, true); w(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true);
  v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true); v.setUint16(32, 2, true); v.setUint16(34, 16, true); w(36, 'data'); v.setUint32(40, n * 2, true);
  for (let i = 0; i < n; i++) v.setInt16(44 + i * 2, Math.max(-1, Math.min(1, pcm[i])) * 0x7fff, true);
  return v.buffer;
}
// Sambungan ke model streaming: kirim potongan PCM 16 kHz, teks kembali selagi dikirim.
function liveSTT(model, onText, onReady) {
  const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/stt/live?model=${enc(model)}`), seg = [], queue = [new Float32Array(16000)]; // hening 1 dtk: tanpa ini kata pertama bisa hilang (Zipformer)

  let text = '', finish;
  const result = new Promise((ok) => (finish = ok));
  const push = (d) => (ws.readyState === 1 ? ws.send(d) : ws.readyState === 0 && queue.push(d)); // model masih dimuat: tahan dulu
  ws.onopen = () => { onReady?.(); queue.splice(0).forEach((d) => ws.send(d)); }; // tersambung = model sudah dimuat
  ws.onmessage = (e) => {
    if (e.data === 'Done!') { finish(text); return ws.close(); }
    const j = JSON.parse(e.data);
    seg[j.segment || 0] = j.text.trim();
    text = seg.filter(Boolean).join(' ');
    onText(text);
  };
  ws.onclose = () => finish(null); // tertutup sebelum "Done!": gagal (tidak berpengaruh bila sudah selesai)
  return { push, done: () => { push(new Float32Array(9600)); push('Done'); setTimeout(() => finish(null), 180000); return result; }, close: () => ws.close() };
}
async function pcm16k(audio) { // Blob/ArrayBuffer rekaman -> sampel float 16 kHz mono
  const buf = await new OfflineAudioContext(1, 1, 16000).decodeAudioData(audio);
  return buf.getChannelData(0);
}
async function sttPost(wav) { // satu rekaman utuh -> teks
  const st = S.cfg.settings, extra = st.sttProvider === 'local' ? (st.denoise !== false ? '&clean=1' : '') : `&lang=${enc(st.sttLang || '')}`;
  const r = await fetch(`/api/stt?provider=${enc(st.sttProvider)}&model=${enc(st.sttModel)}${extra}`, { method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body: wav });
  const j = await r.json();
  if (!r.ok) throw new Error(j.error);
  return j.text;
}
async function mic(inp = $('#input'), btn = $('#mic')) {
  const st = S.cfg.settings;
  if (S.rec) return S.rec.stop();
  if (!provOf(st.sttProvider) || !st.sttModel) { toast('Atur provider dan model suara-ke-teks di Pengaturan > Media.'); return openSettings('media'); }
  if (!navigator.mediaDevices?.getUserMedia) return toast('Mikrofon hanya jalan di alamat http://localhost atau HTTPS.');
  try {
    const local = st.sttProvider === 'local', clean = st.denoise !== false;
    const sttKind = provOf(st.sttProvider).models?.find((m) => m.id === st.sttModel)?.sttKind || '';
    const stream = await navigator.mediaDevices.getUserMedia({ audio: { noiseSuppression: clean, echoCancellation: true, autoGainControl: true } });
    const rec = new MediaRecorder(stream), parts = [], before = inp.value, base = before + (inp.value && !/\s$/.test(inp.value) ? ' ' : '');
    const show = (t) => { inp.readOnly = true; inp.value = base + t; inp.dispatchEvent(new Event('input', { bubbles: true })); };
    let live = null, tap = null, wait = null; // teks langsung hanya untuk model lokal streaming; selain itu tetap setelah selesai
    const status = (t) => { wait?.remove(); wait = t ? h('div', {}, t) : null; if (wait) $('#toast').append(wait); }; // tidak hilang sendiri seperti toast biasa
    if (local && (!sttKind || /^online_/.test(sttKind))) {
      live = liveSTT(st.sttModel, (t) => t && show(t), () => S.rec && status(rec.state === 'recording' ? '' : 'Mentranskripsi…'));
      if (/^online_/.test(sttKind)) status('Memuat model suara… Anda sudah boleh bicara.');
      try {
        tap = new AudioContext({ sampleRate: 16000 });
        const node = tap.createScriptProcessor(4096, 1, 1);
        node.onaudioprocess = (e) => live.push(new Float32Array(e.inputBuffer.getChannelData(0)));
        tap.createMediaStreamSource(stream).connect(node);
        node.connect(tap.destination);
      } catch { live.close(); live = null; }
    }
    const transcribe = async () => {
      const blob = new Blob(parts);
      if (live) {
        let text = await live.done(); // null: model bukan streaming atau server gagal
        if (text !== null && clean) { // hasil akhir: seluruh rekaman diredam, lalu lewat model yang sudah dimuat
          const r = await fetch('/api/stt/clean', { method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body: await toWav(blob) });
          if (!r.ok) return text;
          const again = liveSTT(st.sttModel, () => {}), pcm = await pcm16k(await r.arrayBuffer());
          for (let i = 0; i < pcm.length; i += 4096) again.push(pcm.slice(i, i + 4096));
          text = (await again.done()) || text;
        }
        if (text !== null) return text;
      }
      return sttPost(await toWav(blob));
    };
    rec.ondataavailable = (e) => parts.push(e.data);
    rec.onstop = async () => {
      stream.getTracks().forEach((t) => t.stop());
      tap?.close();
      status('Mentranskripsi…'); btn.classList.add('wait'); btn.setAttribute('aria-busy', 'true');
      let ok = false;
      try {
        const text = await transcribe();
        if (text) show(text); else { inp.value = before; inp.dispatchEvent(new Event('input', { bubbles: true })); }
        ok = !!text;
      } catch (e) { toast('Transkripsi gagal: ' + e.message); }
      status('');
      inp.readOnly = false; S.rec = null; btn.classList.remove('on', 'wait'); btn.removeAttribute('aria-busy'); drawSend(); inp.focus();
      if (ok && st.autoSend && inp.id === 'input') send();
    };
    rec.start(); S.rec = { btn, stop: () => rec.state === 'recording' && rec.stop() }; btn.classList.add('on'); drawSend();
  } catch (e) { toast('Mikrofon: ' + e.message); }
}
function stopSpeak() {
  speechSynthesis?.cancel();
  const t = S.tts;
  if (!t) return;
  S.tts = null; clearInterval(t.timer); t.ctl.abort(); t.audio?.pause(); t.el.remove();
}
const plainText = (text) => text.replace(/```[\s\S]*?```/g, ' ').replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/[*_#>`~|]/g, '').trim();
async function ttsBlob(text, signal) {
  const st = S.cfg.settings;
  const r = await fetch('/api/tts', { method: 'POST', signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ provider: st.ttsProvider, model: st.ttsModel, voice: st.ttsVoice, text: text.slice(0, 4000) }) });
  if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'HTTP ' + r.status);
  return r.blob();
}
async function speak(text) {
  const st = S.cfg.settings;
  const plain = plainText(text);
  if (!plain) return;
  const playing = S.tts || speechSynthesis?.speaking; // S.tts juga berlaku saat suara masih dibuat
  stopSpeak();
  if (playing && !st.autoSpeak) return; // klik lagi = berhenti
  if (!st.ttsProvider || st.ttsProvider === 'browser') {
    if (!('speechSynthesis' in window)) return toast('Browser ini tidak punya suara bawaan. Pilih provider TTS di Pengaturan > Media.');
    return speechSynthesis.speak(new SpeechSynthesisUtterance(plain));
  }
  // Status di layar: tanpa ini tidak terlihat apakah model TTS masih bekerja.
  const spin = h('i', { class: 'spin' }), label = h('span', {}, 'Menyiapkan suara AI…'), info = h('small', { 'aria-hidden': 'true' }, st.ttsModel);
  const stop = h('button', { type: 'button', class: 'btn sm', onclick: stopSpeak }, 'Batal'), from = Date.now();
  const t = S.tts = { ctl: new AbortController(), el: h('div', { class: 'tts' }, spin, h('span', {}, label, info), stop) };
  t.timer = setInterval(() => (info.textContent = `${st.ttsModel} · ${Math.round((Date.now() - from) / 1000)} s`), 1000);
  $('#toast').append(t.el);
  const fail = (e) => { if (S.tts !== t) return; stopSpeak(); toast('Suara gagal: ' + e); }; // S.tts !== t: sudah dibatalkan atau diganti
  try {
    const blob = await ttsBlob(plain, t.ctl.signal);
    if (S.tts !== t) return;
    t.audio = new Audio(URL.createObjectURL(blob));
    t.audio.onended = () => { if (S.tts === t) stopSpeak(); };
    t.audio.onerror = () => fail('audio tidak bisa diputar');
    await t.audio.play();
    if (S.tts !== t) return;
    clearInterval(t.timer); spin.remove(); info.remove();
    label.textContent = 'Memutar suara'; stop.textContent = 'Berhenti';
  } catch (e) { fail(e.message); }
}

// ---------- ekspor ----------
