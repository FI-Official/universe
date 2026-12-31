// ---------- chat: simpan, buka, hapus ----------
const blank = () => {
  const st = S.cfg.settings, p = provOf(st.provider) || S.cfg.providers[0];
  return { id: uid(), title: 'Chat baru', created: Date.now(), updated: Date.now(), messages: [], provider: p?.id || '', model: p?.id === st.provider ? st.model : firstText(p), persona: persona(st.persona) ? st.persona : S.cfg.personas[0].id };
};
async function loadList() { try { S.chats = await api('/chats' + ($('#q').value.trim() ? '?q=' + enc($('#q').value.trim()) : '')); } catch (e) { toast(e.message); } renderList(); }
async function saveChat(chat = S.chat) {
  if (!chat.messages.length) return;
  chat.updated = Date.now();
  if (chat === S.chat) ls.set('lastChat', chat.id);
  try { await api('/chats/' + chat.id, 'PUT', chat); } catch (e) { toast('Gagal menyimpan chat: ' + e.message); return; }
  if (!$('#q').value.trim()) { S.chats = [{ id: chat.id, title: chat.title, updated: chat.updated }, ...S.chats.filter((c) => c.id !== chat.id)]; renderList(); } else loadList();
}
function leave() { S.files = []; document.body.classList.remove('side-open'); window.closeCode?.(); }
function newChat() { leave(); S.chat = blank(); S.imgMode = false; S.fade = true; renderAll(); $('#input').focus(); }
async function openChat(id) {
  leave();
  try { S.chat = LIVE.get(id) || await api('/chats/' + id); } catch (e) { return toast(e.message); }
  ls.set('lastChat', id); S.imgMode = false; S.fade = true; renderAll(); resume(S.chat);
}
async function delChat(c) {
  if (!(await ask(`Hapus chat "${c.title}"?`, { ok: 'Hapus' }))) return;
  if (LIVE.has(c.id)) LIVE.get(c.id).deleted = true;
  await api('/chats/' + c.id, 'DELETE').catch((e) => toast(e.message));
  if (S.chat.id === c.id) newChat();
  loadList();
}

// ---------- kirim & stream ----------
const EXTRACT = 'You maintain long-term memory about the user. Known facts are numbered. From the latest exchange output ONLY a JSON object {"add":[...],"drop":[...]}. "add": NEW durable facts about the user (identity, preferences, projects, constraints, decisions), each one short sentence in the user\'s language; merge related facts into one. "drop": numbers of known facts that are now outdated or contradicted by what the user said. Each item of "add" may be {"text":"...","topic":"profil|preferensi|proyek|lain"}. Use {"add":[],"drop":[]} when nothing changed. Never repeat known facts. Never store secrets, API keys, or one-off task details.';
const MEM_MAX = 40; // hanya catatan terbaru yang dikirim ke AI, supaya token hemat
const memLines = (items) => items.slice(-MEM_MAX).map((i) => '- ' + i.text).join('\n');
const memKey = (t) => t.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
function ready() {
  const c = S.chat;
  if (!provOf(c.provider)) { toast('Pilih provider dulu. Tambahkan di Pengaturan bila belum ada.'); if (!S.cfg.providers.length) openSettings('providers'); return false; }
  if (!c.model) { toast('Pilih model dulu.'); openPicker(); return false; }
  return true;
}
const okMsg = (m) => m.kind !== 'image' && !m.error && (m.content || m.files?.length);
function buildBody(msgs) {
  const st = S.cfg.settings, c = S.chat, mem = S.cfg.memory;
  let system = (persona(c.persona)?.prompt || '').trim();
  if (mem.mode !== 'off' && mem.items.length) system += (system ? '\n\n' : '') + 'Long-term memory about the user (use when relevant; do not mention it unless asked):\n' + memLines(mem.items);
  const cut = c.sum ? msgs.findIndex((m) => m.id === c.sum.upto) : -1; // bagian lama chat dikirim sebagai ringkasan, bukan pesan satu per satu
  if (cut >= 0) { msgs = msgs.slice(cut + 1); system += (system ? '\n\n' : '') + 'Summary of the earlier part of this conversation (it already happened; continue naturally, do not mention the summary):\n' + c.sum.text; }
  let list = msgs.filter(okMsg).map((m) => {
    if (m.role !== 'user') return { role: 'assistant', content: split(m)[1] };
    const txt = (m.files || []).filter((f) => f.text != null).map((f) => `\n\n<berkas nama="${f.name}">\n${f.text}\n</berkas>`).join('');
    const files = (m.files || []).filter((f) => f.data).map(({ name, mime, data }) => ({ name, mime, data }));
    return { role: 'user', content: m.content + txt + (m.web?.text ? '\n\n' + m.web.text : ''), ...(files.length && { files }) };
  });
  if (+st.maxHistory > 0) list = list.slice(-st.maxHistory);
  while (list.length && list[0].role !== 'user') list.shift();
  return { provider: c.provider, model: c.model, system, messages: list, stream: st.stream, params: { temperature: st.temperature, topP: st.topP, maxTokens: st.maxTokens } };
}
// Proses dengan `job` berjalan di server. Kalau koneksi putus (layar mati, pindah aplikasi), kita menyambung lagi
// dan melanjutkan dari event terakhir yang diterima. `attach: true` = hanya menyambung ke proses yang sudah jalan.
const LOST = 'Koneksi ke server terputus. Prosesnya tetap berjalan di server, hasilnya muncul saat chat ini dibuka lagi.';
async function chatCall(body, onEv, signal) {
  let n = 0, ended = false;
  for (let tries = 0; ; tries++) {
    try {
      const r = tries || body.attach ? await fetch(`/api/jobs/${body.job}?from=${n}`, { signal })
        : await fetch('/api/chat', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal });
      if (!r.ok) throw Object.assign(new Error(r.status === 404 && body.job && (tries || body.attach) ? 'Proses ini sudah tidak ada di server (server mungkin dimulai ulang sebelum selesai).' : (await r.json().catch(() => ({}))).error || 'HTTP ' + r.status), { fatal: true });
      const rd = r.body.getReader(), dec = new TextDecoder();
      let buf = '';
      for (;;) {
        const { done, value } = await rd.read();
        if (done) break;
        buf += dec.decode(value, { stream: true });
        const lines = buf.split('\n');
        buf = lines.pop();
        for (const l of lines) if (l) { const e = JSON.parse(l); n++; ended ||= e.t === 'end'; onEv(e); }
      }
      if (ended || !body.job) return;
      throw new Error('Aliran berhenti sebelum selesai');
    } catch (e) {
      if (e.name === 'AbortError' || e.fatal || !body.job) throw e;
      if (tries >= 6) throw Object.assign(new Error(LOST), { lost: true });
      await new Promise((ok) => setTimeout(ok, 800 * (tries + 1)));
    }
  }
}
function setBusy(b) {
  S.busy = b;
  drawSend();
}
function setWeb(on) {
  S.cfg.settings.webChat = on;
  if (on && S.imgMode) setImgMode(false);
  renderChips();
}
function setImgMode(on) {
  S.imgMode = on; if (on) setWeb(false);
  $('#input').placeholder = on ? 'Deskripsikan gambar yang ingin dibuat' : 'Tulis pesan';
  renderBar(); renderChips();
}
async function send() {
  if (S.busy || S.rec) return; // jangan kirim teks yang masih ditranskripsi
  const text = $('#input').value.trim();
  if (!text && !S.files.length) return;
  if (S.imgMode) {
    const st = S.cfg.settings;
    if (!text) return toast('Tulis deskripsi gambar dulu.');
    if (!provOf(st.imageProvider) || !st.imageModel) { toast('Atur provider dan model gambar di Pengaturan > Media.'); return openSettings('media'); }
  } else if (!ready()) return;
  else quotaWarn(S.chat.provider);
  const m = { id: uid(), role: 'user', content: text, ts: Date.now() };
  if (S.cfg.settings.webChat && !S.imgMode && text) { // cari dulu; hasilnya dikirim ke AI bersama pertanyaan, dan sumbernya tampil di pesan
    S.busy = true; $('#send').disabled = true; toast('Mencari di web…');
    try { const w = await api('/search', 'POST', { q: text }); m.web = { q: text, results: w.results, text: w.text }; }
    catch (e) { toast('Pencarian web gagal, dikirim tanpa hasil web: ' + e.message); }
    S.busy = false; $('#send').disabled = false;
  }
  if (S.files.length && !S.imgMode) m.files = S.files;
  if (S.imgMode) m.kind = 'image';
  const c = S.chat;
  c.messages.push(m);
  if (c.messages.length === 1) { c.title = (text || m.files[0].name).slice(0, 50); $('#title').textContent = c.title; }
  S.files = []; $('#input').value = ''; autosize(); renderChips();
  await go();
  quotaLoad();
}
const LIVE = new Map(); // id chat -> objek chat yang prosesnya sedang diikuti tab ini (tetap diikuti walau pindah chat)
const CTRL = new Map(); // id pesan AI -> AbortController untuk koneksi menonton (bukan untuk prosesnya)
const busy = (chat) => chat.messages.some((m) => m.streaming);
async function go(voice) { // voice: { provider, model, system } dari obrolan suara
  const chat = S.chat, st = S.cfg.settings, u = chat.messages.at(-1), img = u.kind === 'image';
  const a = { id: uid(), role: 'assistant', content: '', ts: Date.now(), streaming: true, kind: u.kind, provider: voice?.provider || (img ? st.imageProvider : chat.provider), model: voice?.model || (img ? st.imageModel : chat.model), ...(voice && { voice: true }) };
  const job = { job: a.id, chatId: chat.id };
  const body = img ? { ...job, image: true, provider: a.provider, model: a.model, prompt: u.content, size: st.imageSize } : { ...job, ...buildBody(chat.messages.slice()) };
  if (voice) Object.assign(body, { provider: a.provider, model: a.model, system: [body.system, voice.system].filter(Boolean).join('\n\n') });
  chat.messages.push(a);
  renderMsgs();
  document.querySelectorAll('#msgs .col > .msg').forEach((e, i, l) => { if (i >= l.length - 2) e.classList.add('enter'); }); // hanya pesan baru yang beranimasi masuk
  setBusy(true);
  await saveChat(chat); // server mengisi hasil ke pesan ini di berkas chat, jadi pesan harus sudah tersimpan sebelum proses mulai
  await follow(chat, a, body);
}
// Menonton satu proses AI: lipat event ke pesan `a`, gambar ulang, lalu simpan.
async function follow(chat, a, body) {
  const live = () => S.chat === chat, elOf = () => live() && $('.col')?.children[chat.messages.indexOf(a)]; // elemen dicari tiap kali: layar bisa digambar ulang
  const ctrl = new AbortController();
  CTRL.set(a.id, ctrl); LIVE.set(chat.id, chat);
  let raf = 0;
  const draw = () => { raf = 0; const el = elOf(); if (!el) return; const stick = pinned($('#msgs')).on; paint(a, el); if (stick) toEnd(); };
  const tick = setInterval(() => { if (!raf) raf = requestAnimationFrame(draw); }, 1000); // detik berjalan di kartu proses
  try {
    await chatCall(body, (e) => { fold(a, e); if (!raf) raf = requestAnimationFrame(draw); }, ctrl.signal);
  } catch (e) { if (e.name === 'AbortError') a.stopped = true; else { a.error = e.message; a.lost = !!e.lost; } }
  cancelAnimationFrame(raf); clearInterval(tick); CTRL.delete(a.id);
  a.streaming = false; a.ms ??= Date.now() - a.ts;
  if (!busy(chat)) LIVE.delete(chat.id);
  const el = elOf();
  if (el) paint(a, el);
  if (live()) setBusy(busy(chat));
  if (a.lost || chat.deleted) return; // hasil akhir ada di server: jangan menimpanya dengan keadaan setengah jalan
  saveChat(chat);
  const u = chat.messages[chat.messages.indexOf(a) - 1];
  if (!a.error && !a.stopped && u?.kind !== 'image' && live()) {
    if (S.cfg.settings.autoSpeak && !a.voice) speak(split(a)[1]);
    autoMemory(u, a, { fb: chat });
    summarize(chat);
  }
}
// Pesan yang masih "menulis" saat chat dibuka (halaman dimuat ulang, atau ditutup lalu dibuka lagi): sambung ke prosesnya di server.
function resume(chat) {
  for (const a of chat.messages) {
    if (!a.streaming || CTRL.has(a.id)) continue;
    for (const k of ['content', 'think', 'files', 'usage', 'error', 'tk', 'tx', 'ms', 'steps']) delete a[k]; // diputar ulang dari event pertama
    follow(chat, a, { job: a.id, attach: true });
  }
}
function stop() {
  const a = S.chat.messages.find((m) => m.streaming);
  if (!a) return;
  a.stopped = true;
  fetch(`/api/jobs/${a.id}/stop`, { method: 'POST' }).catch(() => {}).finally(() => CTRL.get(a.id)?.abort());
}
async function regen(m) {
  if (S.busy) return;
  S.chat.messages.length = idxOf(m);
  if (S.chat.messages.at(-1)?.role !== 'user') return renderMsgs();
  await go();
}
function edit(m) {
  if (S.busy) return;
  $('#input').value = m.content; autosize();
  S.files = m.files || []; setImgMode(m.kind === 'image');
  S.chat.messages.length = idxOf(m);
  renderMsgs(); renderChips(); saveChat(); $('#input').focus();
}

// ---------- memory otomatis ----------
// store: {items} tempat catatan disimpan (bawaan: memory umum; Incode memakai memory proyek). extra: catatan lain yang sudah diketahui AI (tidak diulang).
// Pencatat memory: model pilihan pengguna, atau model chat. null = model lokal besar (tidak boleh di sini).
function noteTaker(fb) {
  const m = S.cfg.memory, own = m.provider && m.model, provider = own ? m.provider : fb.provider, model = own ? m.model : fb.model, lm = localModel(provider, model);
  return lm?.cls === 'besar' ? null : { provider, model, tiny: lm?.cls === 'kecil' };
}
async function noteJSON(w, system, text) {
  let out = '';
  await chatCall({ provider: w.provider, model: w.model, stream: false, system, params: {}, messages: [{ role: 'user', content: text }] },
    (e) => { if (e.t === 'text') out += e.v; else if (e.t === 'error') throw new Error(e.v); });
  let r = {}; try { const j = JSON.parse(out.match(/[\[{][\s\S]*[\]}]/)?.[0] || '{}'); r = Array.isArray(j) ? { add: j } : j; } catch {}
  return r;
}
const memList = (items) => items.map((i, n) => `${n + 1}. ${i.text}`).join('\n') || '(kosong)';
// memPlan menyaring jawaban pencatat: nomor yang benar-benar ada, catatan baru yang belum diketahui. Teks boleh string atau {text, topic}.
function memPlan(r, items, extra, maxDrop) {
  const drop = new Set((Array.isArray(r.drop) ? r.drop : []).map((n) => +n - 1).filter((n) => items[n]).slice(0, maxDrop));
  const have = new Set([...items.filter((_, n) => !drop.has(n)), ...extra].map((i) => memKey(i.text)));
  const add = (Array.isArray(r.add) ? r.add : []).map((t) => (typeof t === 'string' ? { text: t } : t)).filter((t) => typeof t?.text === 'string' && memKey(t.text) && !have.has(memKey(t.text)))
    .slice(0, 5).map((t) => ({ id: uid(), text: t.text.trim().slice(0, 300), ts: Date.now(), ...(MEMTOPIC[t.topic] && { topic: t.topic }) }));
  return { drop, add };
}
const memApply = (store, { drop, add }) => { store.items = [...store.items.filter((_, n) => !drop.has(n)), ...add].slice(-200); };
async function autoMemory(u, a, { store = S.cfg.memory, save = saveCfg, extra = [], fb }) {
  const m = S.cfg.memory;
  if (m.mode !== 'auto' || (u?.content || '').trim().length < 12) return; // pesan sangat pendek jarang berisi fakta: hemat 1 panggilan API
  const w = noteTaker(fb);
  if (!w) { if (!S.memSkip) { S.memSkip = true; toast('Memory otomatis dilewati: model lokal besar tidak dipakai sebagai pencatat. Pilih di Pengaturan > Memory.'); } return; }
  const also = extra.map((i) => '- ' + i.text).join('\n');
  let r;
  try { r = await noteJSON(w, EXTRACT, `Known facts:\n${memList(store.items)}${also ? `\n\nAlso known (do not repeat):\n${also}` : ''}\n\nUser said:\n${u.content.slice(0, 1500)}\n\nAssistant replied:\n${split(a)[1].slice(0, 1500)}`); }
  catch (e) { return toast('Memory otomatis gagal: ' + e.message); }
  const plan = memPlan(w.tiny ? { add: r.add } : r, store.items, extra, 3); // model kecil hanya boleh menambah, tidak menghapus
  if (!plan.add.length && !plan.drop.size) return;
  memApply(store, plan);
  save();
  toast(plan.add.length ? 'Memory ditambah: ' + plan.add.map((i) => i.text).join('; ') : 'Memory diperbarui');
}

// ---------- ringkasan percakapan ----------
// Chat panjang menguras token karena seluruh riwayat dikirim ulang tiap pesan. Saat bagian yang belum diringkas melewati SUM_AT karakter,
// semua kecuali SUM_KEEP pesan terakhir diringkas oleh model pencatat; berikutnya hanya ringkasan + pesan terakhir yang dikirim.
let SUM_AT = 24000;
const SUM_KEEP = 6, SUMMING = new Set(), SUMFAIL = new Map();
const SUMMARIZE = 'You compress a chat history for an AI assistant. Merge the previous summary with the new messages into ONE concise summary of at most 250 words, in the conversation language. Keep: user goals, decisions, key facts, names, numbers, file and code names, constraints, open questions and current state. Output ONLY the summary, no preamble.';
const msgText = (m) => (m.role === 'user' ? m.content + (m.files || []).map((f) => `\n[lampiran: ${f.name}]`).join('') : split(m)[1]);
const msgSize = (m) => (m.role === 'user' ? (m.content || '').length + (m.files || []).reduce((n, f) => n + (f.text?.length || 0), 0) : split(m)[1].length);
async function summarize(chat) {
  const mem = S.cfg.memory;
  if (mem.sum === false || SUMMING.has(chat.id) || Date.now() - (SUMFAIL.get(chat.id) || 0) < 3e5) return;
  const i0 = chat.sum ? chat.messages.findIndex((m) => m.id === chat.sum.upto) : -1, prev = i0 >= 0 ? chat.sum.text : '';
  const ms = chat.messages.slice(i0 + 1).filter(okMsg);
  if (ms.length <= SUM_KEEP + 1 || ms.reduce((n, m) => n + msgSize(m), 0) < SUM_AT) return;
  let n = ms.length - SUM_KEEP; while (n > 0 && ms[n].role !== 'user') n--; // bagian yang tersisa harus dimulai dari pesan pengguna
  if (n <= 0) return;
  let w = noteTaker(chat);
  if (w?.tiny) w = localModel(chat.provider, chat.model)?.cls === 'besar' ? null : { provider: chat.provider, model: chat.model }; // ringkasan dari model kecil terlalu buruk: pakai model chat
  if (!w) return;
  const old = ms.slice(0, n), cap = Math.max(300, Math.min(3000, Math.floor(60000 / old.length)));
  let out = ''; SUMMING.add(chat.id);
  try {
    await chatCall({ provider: w.provider, model: w.model, stream: false, system: SUMMARIZE, params: {},
      messages: [{ role: 'user', content: `Previous summary:\n${prev || '(none)'}\n\nNew messages:\n` + old.map((m) => `${m.role === 'user' ? 'User' : 'Assistant'}: ${msgText(m).slice(0, cap)}`).join('\n\n') }] },
    (e) => { if (e.t === 'text') out += e.v; else if (e.t === 'error') throw new Error(e.v); });
    out = out.trim().slice(0, 3000);
    if (!out) throw new Error('jawaban kosong');
    if (chat.deleted || !chat.messages.some((m) => m.id === old.at(-1).id)) return; // chat berubah (ulang/edit) selagi meringkas
    chat.sum = { text: out, upto: old.at(-1).id, at: Date.now() };
    saveChat(chat); toast('Chat panjang diringkas supaya token hemat.');
  } catch (e) { SUMFAIL.set(chat.id, Date.now()); toast('Ringkasan chat gagal: ' + e.message); }
  finally { SUMMING.delete(chat.id); }
}
