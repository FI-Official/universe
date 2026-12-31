'use strict';
// Jalankan: node --test   (memakai provider tiruan dari mock.js, tanpa API key asli)
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs'), os = require('node:os'), path = require('node:path'), http = require('node:http');
const ROOT = path.resolve(__dirname, '..'); // akar proyek; tes boleh dijalankan dari direktori mana pun
const DATA = fs.mkdtempSync(path.join(os.tmpdir(), 'universe-'));
const { spawn, spawnSync } = require('node:child_process');
const BIN = path.join(ROOT, 'engine', 'universe-engine');
const { startMock, PNG } = require('./mock');

let base, mock, srv, port;
// jalankan binary Go; env tambahan dipasang saat spawn (Go membaca env miliknya sendiri)
const boot = (env = {}) => new Promise((ok, no) => {
  srv = spawn(BIN, [], { cwd: ROOT, env: { ...process.env, PORT: '0', DATA_DIR: DATA, UNIVERSE_ROOT: ROOT, UNIVERSE_IDLE_MS: '1500', UNIVERSE_RETRY_MS: '5,5', ...env }, stdio: ['ignore', 'pipe', 'inherit'] });
  const t = setTimeout(() => no(new Error('server tidak mulai')), 8000);
  srv.stdout.on('data', (b) => { const m = /localhost:(\d+)/.exec(String(b)); if (m) { clearTimeout(t); port = +m[1]; base = 'http://127.0.0.1:' + port; ok(); } });
});
const stop = () => new Promise((ok) => { if (!srv || srv.exitCode !== null) return ok(); srv.once('exit', ok); srv.kill('SIGTERM'); });
const restart = async (env) => { await stop(); await boot(env); };
before(async () => {
  mock = await startMock();
  await boot();
  const r = await api('/api/config', 'PUT', { personas: [{ id: 'x' }], providers: [
    { id: 'oa', type: 'openai', baseUrl: mock.base + '/v1/', apiKey: 'sk-test', keyHint: 'harus dibuang' },
    { id: 'an', type: 'anthropic', baseUrl: mock.base + '/anthropic/v1', apiKey: 'sk-ant' },
    { id: 'ge', type: 'gemini', baseUrl: mock.base + '/gemini', apiKey: 'g-key' },
  ] });
  assert.equal(r.status, 200);
});
after(async () => { await stop(); mock.close(); fs.rmSync(DATA, { recursive: true, force: true }); });

const api = (p, method = 'GET', body) => fetch(base + p, { method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body) });
const run = async (p, body) => (await (await api(p, 'POST', body)).text()).trim().split('\n').map((l) => JSON.parse(l));
const chat = (provider, model, text, extra = {}) => run('/api/chat', { provider, model, messages: [{ role: 'user', content: text }], ...extra });
const raw = (opts) => new Promise((ok) => http.get({ host: '127.0.0.1', port, ...opts }, (r) => { r.resume(); ok(r.statusCode); }));

test('config: key disamarkan, key lama dipertahankan, field asing dibuang', async () => {
  let c = await (await api('/api/config')).json();
  assert.equal(c.providers[0].apiKey, undefined);
  assert.equal(c.providers[0].keyHint, '…test');
  assert.equal(c.providers[0].baseUrl, mock.base + '/v1/');
  c.providers[0].name = 'OpenAI tiruan'; // simpan ulang tanpa apiKey
  await api('/api/config', 'PUT', c);
  const stored = JSON.parse(fs.readFileSync(path.join(DATA, 'config.json')));
  assert.equal(stored.providers[0].apiKey, 'sk-test');
  assert.equal(stored.providers[0].keyHint, undefined);
  assert.equal(stored.personas[0].id, 'x');
});

test('chat openai: stream teks, think, usage, gambar + header auth', async () => {
  const ev = await chat('oa', 'm', 'hai', { system: 'sys', params: { temperature: '0.5', maxTokens: '' } });
  assert.deepEqual(ev.filter((e) => e.t === 'text').map((e) => e.v).join(''), 'Halo');
  assert.equal(ev.find((e) => e.t === 'think').v, 'pikir');
  assert.deepEqual(ev.find((e) => e.t === 'usage').v, { in: 7, out: 2 });
  assert.equal(ev.find((e) => e.t === 'image').v.data, PNG);
  const sent = mock.log.findLast((r) => r.path === '/v1/chat/completions').json;
  assert.equal(sent.messages[0].role, 'system');
  assert.equal(sent.temperature, 0.5);
  assert.equal(sent.max_tokens, undefined);
  assert.equal(sent.stream, true);
});

test('chat openai: non-stream, error HTTP, key salah, extra body/headers', async () => {
  assert.equal((await chat('oa', 'm', 'hai', { stream: false })).filter((e) => e.t === 'text')[0].v, 'Halo non-stream');
  const err = await chat('oa', 'm', 'FAIL');
  assert.match(err[0].v, /HTTP 500.*boom/);
  const cfg = await (await api('/api/config')).json();
  cfg.providers[0].apiKey = 'salah'; await api('/api/config', 'PUT', cfg);
  assert.match((await chat('oa', 'm', 'hai'))[0].v, /HTTP 401.*bad key/);
  cfg.providers[0].apiKey = 'sk-test'; cfg.providers[0].body = '{"foo":{"a":1},"stream":null}'; cfg.providers[0].headers = '{"X-Test":"1"}';
  await api('/api/config', 'PUT', cfg);
  await chat('oa', 'm', 'hai');
  const r = mock.log.findLast((x) => x.path === '/v1/chat/completions');
  assert.deepEqual(r.json.foo, { a: 1 });
  assert.equal(r.json.stream, undefined);
  assert.equal(r.headers['x-test'], '1');
  cfg.providers[0].body = '{rusak'; await api('/api/config', 'PUT', cfg);
  assert.match(await (await api('/api/chat', 'POST', { provider: 'oa', model: 'm', messages: [] })).text(), /bukan JSON/);
  cfg.providers[0].body = ''; cfg.providers[0].headers = ''; await api('/api/config', 'PUT', cfg);
});

test('chat openai: lampiran gambar, audio, pdf diubah ke format provider', async () => {
  await chat('oa', 'm', 'lihat', { messages: [{ role: 'user', content: 'lihat', files: [
    { name: 'a.png', mime: 'image/png', data: PNG }, { name: 'a.wav', mime: 'audio/wav', data: 'AAAA' }, { name: 'a.pdf', mime: 'application/pdf', data: 'BBBB' }] }] });
  const c = mock.log.findLast((r) => r.path === '/v1/chat/completions').json.messages[0].content.map((p) => p.type);
  assert.deepEqual(c, ['text', 'image_url', 'input_audio', 'file']);
});

test('chat anthropic: stream, error di dalam stream, non-stream, lampiran', async () => {
  const ev = await chat('an', 'claude-x', 'hai', { system: 'sys', messages: [{ role: 'user', content: 'hai', files: [{ name: 'a.png', mime: 'image/png', data: PNG }] }] });
  assert.equal(ev.filter((e) => e.t === 'text').map((e) => e.v).join(''), 'Halo');
  assert.equal(ev.find((e) => e.t === 'think').v, 'pikir');
  assert.deepEqual(ev.filter((e) => e.t === 'usage').map((e) => e.v), [{ in: 7 }, { out: 5 }]);
  assert.equal(ev.at(-1).t, 'error');
  const sent = mock.log.findLast((r) => r.path === '/anthropic/v1/messages').json;
  assert.equal(sent.system, 'sys');
  assert.equal(sent.max_tokens, 8192);
  assert.equal(sent.messages[0].content[1].source.media_type, 'image/png');
  assert.equal((await chat('an', 'claude-x', 'hai', { stream: false })).find((e) => e.t === 'text').v, 'Halo A');
});

test('chat gemini: stream + thought, non-stream, diblokir, auth', async () => {
  const ev = await chat('ge', 'gem', 'hai', { system: 'sys', params: { maxTokens: 50 } });
  assert.equal(ev.filter((e) => e.t === 'text').map((e) => e.v).join(''), 'Gemini');
  assert.equal(ev.find((e) => e.t === 'think').v, 'pikir');
  assert.deepEqual(ev.find((e) => e.t === 'usage').v, { in: 6, out: 3 });
  const r = mock.log.findLast((x) => x.path === '/gemini/models/gem:streamGenerateContent');
  assert.equal(r.search, '?alt=sse');
  assert.equal(r.json.systemInstruction.parts[0].text, 'sys');
  assert.equal(r.json.generationConfig.maxOutputTokens, 50);
  assert.equal((await chat('ge', 'gem', 'hai', { stream: false })).find((e) => e.t === 'text').v, 'Halo G');
  assert.equal(r.json.generationConfig.thinkingConfig, undefined); // model lama: tidak diminta
  const th = (id) => mock.log.filter((x) => x.path === `/gemini/models/${id}:streamGenerateContent`).map((x) => x.json.generationConfig.thinkingConfig);
  await chat('ge', 'gemini-2.5-flash', 'hai'); assert.deepEqual(th('gemini-2.5-flash'), [{ includeThoughts: true }]); // Gemini 2.5+: minta ringkasan pikiran
  assert.equal((await chat('ge', 'gemini-2.5-nothink', 'hai')).filter((e) => e.t === 'text').map((e) => e.v).join(''), 'Gemini'); // ditolak 400: diulang tanpa thinkingConfig
  assert.deepEqual(th('gemini-2.5-nothink'), [{ includeThoughts: true }, undefined]);
  assert.match((await chat('ge', 'gem', 'BLOCK')).at(-1).v, /Diblokir: SAFETY/);
});

test('stop: klien memutus koneksi -> permintaan ke provider ikut dihentikan', async () => {
  const ac = new AbortController();
  const r = await fetch(base + '/api/chat', { method: 'POST', signal: ac.signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ provider: 'oa', model: 'm', messages: [{ role: 'user', content: 'SLOW' }] }) });
  await r.body.getReader().read();
  ac.abort();
  const rec = mock.log.findLast((x) => x.path === '/v1/chat/completions');
  for (let i = 0; i < 40 && !rec.closed; i++) await new Promise((ok) => setTimeout(ok, 50));
  assert.equal(rec.closed, true);
});

// Proses berjalan di server: browser ditutup, hasil tetap sampai ke berkas chat.
const seed = (id, jobId) => api('/api/chats/' + id, 'PUT', { id, title: 't', messages: [{ id: 'u-' + jobId, role: 'user', content: 'x' }, { id: jobId, role: 'assistant', content: '', streaming: true, ts: Date.now(), error: 'sisa lama' }] });
const startJob = (chatId, job, text, signal) => fetch(base + '/api/chat', { method: 'POST', signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ provider: 'oa', model: 'm', job, chatId, messages: [{ role: 'user', content: text }] }) });
const saved = async (id, jobId) => { for (let i = 0; i < 100; i++) { const m = (await (await api('/api/chats/' + id)).json()).messages.find((x) => x.id === jobId); if (!m.streaming) return m; await new Promise((ok) => setTimeout(ok, 50)); } throw new Error('proses tidak selesai'); };

test('job: browser putus di tengah jalan, proses lanjut dan hasil tersimpan di berkas chat', async () => {
  await seed('cj1', 'j1');
  const ac = new AbortController();
  const r = await startJob('cj1', 'j1', 'CODING', ac.signal);
  await r.body.getReader().read(); // sudah ada isi, lalu browser "ditutup"
  ac.abort();
  assert.equal((await (await api('/api/chats')).json()).find((c) => c.id === 'cj1').running, true);
  const m = await saved('cj1', 'j1');
  assert.match(m.content, /print\("hai"\)[\s\S]*Selesai\./);
  assert.equal(m.think, 'Menyusun rencana. ');
  assert.equal(m.error, undefined); // error lama dari klien terhapus
  assert.ok(m.ms > 0 && m.tk >= 0 && m.tx >= m.tk && !m.stopped && m.streaming === false);
  assert.equal(m.role, 'assistant'); assert.equal(m.id, 'j1');
  assert.equal((await (await api('/api/chats')).json()).find((c) => c.id === 'cj1').running, false);
  // sambung ulang: ulang-putar dari awal dan dari tengah memberi event yang sama dengan lipatan akhir
  const all = (await (await api('/api/jobs/j1?from=0')).text()).trim().split('\n').map((l) => JSON.parse(l));
  assert.equal(all.at(-1).t, 'end');
  const tail = (await (await api('/api/jobs/j1?from=2')).text()).trim().split('\n').length;
  assert.equal(tail, all.length - 2);
  const folded = {}; for (const e of all) require('../public/assets/js/fold.js')(folded, e);
  assert.equal(folded.content, m.content);
});

test('job: stop lewat endpoint menghentikan provider dan menandai pesan dihentikan', async () => {
  await seed('cj2', 'j2');
  const r = await startJob('cj2', 'j2', 'SLOW');
  await r.body.getReader().read();
  assert.equal((await api('/api/jobs/j2/stop')).status, 404); // GET tidak boleh menghentikan
  assert.equal((await api('/api/jobs/j2/stop', 'POST')).status, 200);
  const m = await saved('cj2', 'j2');
  assert.equal(m.stopped, true); assert.equal(m.content, 'Ha');
  const rec = mock.log.findLast((x) => x.path === '/v1/chat/completions');
  for (let i = 0; i < 40 && !rec.closed; i++) await new Promise((ok) => setTimeout(ok, 50));
  assert.equal(rec.closed, true);
});

test('job: id tidak valid ditolak, job ganda ditolak, job tak dikenal 404, gambar lewat job', async () => {
  assert.equal((await startJob('../x', 'j3', 'hai')).status, 500);
  await seed('cj4', 'j4');
  assert.equal((await startJob('cj4', 'j4', 'hai')).status, 200);
  await saved('cj4', 'j4');
  assert.equal((await startJob('cj4', 'j4', 'hai')).status, 500); // id masih dikenal (disimpan 60 dtk)
  assert.equal((await api('/api/jobs/tidak-ada?from=0')).status, 404);
  await seed('cj5', 'j5');
  const r = await fetch(base + '/api/chat', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ provider: 'oa', model: 'm', job: 'j5', chatId: 'cj5', image: true, prompt: 'kucing' }) });
  assert.match(await r.text(), /"t":"image"/);
  assert.equal((await saved('cj5', 'j5')).files[0].name, 'gambar-1.png');
  for (const id of ['cj1', 'cj2', 'cj4', 'cj5']) await api('/api/chats/' + id, 'DELETE'); // tes riwayat di bawah mengharapkan daftar kosong
});

// ---- Incode: agen coding dengan izin ask/allow/off, folder data terlarang, dan pindah model saat kuota habis ----
const ws = fs.mkdtempSync(path.join(os.tmpdir(), 'incode-ws-'));
const setIncode = async (incode) => { const c = await (await api('/api/config')).json(); c.settings = { ...c.settings, incode }; await api('/api/config', 'PUT', c); };
const ALL = (m) => ({ read: m, write: m, exec: m });
let PID; // proyek uji = folder ws
const projId = async () => (PID ||= (await (await api('/api/code/projects', 'POST', { name: 'ws', path: ws })).json()).id);
const agentJob = async (job, text, extra = {}) => fetch(base + '/api/chat', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ agent: true, job, chatId: 'ci-' + job, project: await projId(), messages: [{ role: 'user', content: text }], ...extra }) });
async function* lines(r) { const rd = r.body.getReader(), dec = new TextDecoder(); let b = ''; for (;;) { const { done, value } = await rd.read(); if (done) return; b += dec.decode(value); const ls = b.split('\n'); b = ls.pop(); for (const l of ls) if (l) yield JSON.parse(l); } }
const allEv = async (r) => { const o = []; for await (const e of lines(r)) o.push(e); return o; };
const tools = (ev) => ev.filter((e) => e.t === 'tool');
const lastTool = (ev, name) => tools(ev).filter((e) => e.v.name === name).at(-1)?.v;

test('incode: izin allow, berkas dibuat dan diubah, hasil dan langkah tersimpan di chat', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-a1', 'a1');
  const ev = await allEv(await agentJob('a1', 'AGENT <tool name="write_file" path="sub/hello.txt">\nhalo dunia\nbaris dua\n</tool> <tool name="edit_file" path="sub/hello.txt"><old>dunia</old><new>Termux</new></tool> <tool name="read_file" path="sub/hello.txt" /> <tool name="list_dir" path="sub" /> <tool name="search" pattern="Termux" path="." /> <tool name="run_command">\necho ok-$(basename "$PWD")\n</tool>'));
  assert.equal(fs.readFileSync(path.join(ws, 'sub/hello.txt'), 'utf8'), 'halo Termux\nbaris dua\n');
  assert.match(lastTool(ev, 'read_file').out, /halo Termux/);
  assert.match(lastTool(ev, 'list_dir').out, /hello\.txt/);
  assert.match(lastTool(ev, 'search').out, /hello\.txt:1:halo Termux/);
  assert.match(lastTool(ev, 'run_command').out, /exit 0\nok-incode-ws-/);
  assert.deepEqual(tools(ev).filter((e) => e.v.status === 'ok').length, 6);
  assert.equal(ev.find((e) => e.t === 'text').v, 'Beres.');
  const m = await saved('ci-a1', 'a1');
  assert.equal(m.content, 'Beres.');
  assert.deepEqual(m.steps.filter((s) => s.k === 'tool').map((s) => s.status), ['ok', 'ok', 'ok', 'ok', 'ok', 'ok']);
  assert.equal(m.steps.find((s) => s.k === 'tool').args.content, 'halo dunia\nbaris dua');
  assert.equal(m.error, undefined);
});

test('incode: izin off menolak, ask menunggu jawaban pengguna (izinkan/tolak), jawaban tak dikenal 404', async () => {
  await setIncode({ perms: { read: 'allow', write: 'off', exec: 'ask' }, cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-b1', 'b1');
  let ev = await allEv(await agentJob('b1', 'AGENT <tool name="write_file" path="tidak-boleh.txt">x</tool>'));
  assert.equal(lastTool(ev, 'write_file').status, 'denied');
  assert.equal(fs.existsSync(path.join(ws, 'tidak-boleh.txt')), false);
  for (const allow of [true, false]) {
    const job = 'b-' + allow, r = await agentJob(job, `AGENT <tool name="run_command">touch ${allow ? 'diizinkan' : 'ditolak'}.txt</tool>`), seen = [];
    for await (const e of lines(r)) {
      seen.push(e);
      if (e.t === 'tool' && e.v.status === 'ask') {
        assert.equal(e.v.args.command, `touch ${allow ? 'diizinkan' : 'ditolak'}.txt`);
        assert.equal((await api(`/api/jobs/${job}/answer`, 'POST', { tool: 'tidak-ada', allow: true })).status, 404);
        assert.equal((await api(`/api/jobs/${job}/answer`, 'POST', { tool: e.v.id, allow })).status, 200);
      }
    }
    assert.equal(fs.existsSync(path.join(ws, allow ? 'diizinkan.txt' : 'ditolak.txt')), allow);
    assert.equal(lastTool(seen, 'run_command').status, allow ? 'ok' : 'denied');
    assert.equal(seen.find((e) => e.t === 'text').v, 'Beres.'); // setelah ditolak, model tetap melanjutkan
  }
});

test('incode: stop saat menunggu izin = ditolak dan proses selesai', async () => {
  await setIncode({ perms: ALL('ask'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-s1', 's1');
  const r = await agentJob('s1', 'AGENT <tool name="run_command">touch stop.txt</tool>');
  for await (const e of lines(r)) if (e.t === 'tool' && e.v.status === 'ask') { await api('/api/jobs/s1/stop', 'POST'); break; }
  const m = await saved('ci-s1', 's1');
  assert.equal(m.stopped, true); assert.equal(fs.existsSync(path.join(ws, 'stop.txt')), false);
});

test('incode: folder data Universe AI (API key) tidak bisa dibaca lewat alat maupun perintah, system_info jalan', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-d1', 'd1');
  const ev = await allEv(await agentJob('d1', `AGENT <tool name="read_file" path="${DATA}/config.json" /> <tool name="list_dir" path="${DATA}" /> <tool name="run_command">cat ${DATA}/config.json</tool> <tool name="write_file" path="${DATA}/x.json">{}</tool> <tool name="search" pattern="sk-test" path="${path.dirname(DATA)}" /> <tool name="system_info" />`));
  await seed('ci-d2', 'd2');
  const api1 = await allEv(await agentJob('d2', `AGENT <tool name="run_command">curl -s localhost:${port}/api/backup -o x.zip</tool>`));
  assert.equal((await api('/api/chats/ci-d2', 'DELETE')).status, 200); // supaya daftar chat di tes lain tidak berubah
  assert.match(lastTool(api1, 'run_command').out, /DITOLAK/);
  assert.equal(fs.existsSync(path.join(ws, 'x.zip')), false);
  const t = tools(ev).filter((e) => e.v.status !== 'run');
  for (const e of t.slice(0, 4)) { assert.equal(e.v.status, 'error'); assert.match(e.v.out, /DITOLAK/); }
  assert.ok(!lastTool(ev, 'search').out.includes(DATA + path.sep)); // pencarian merayap tapi tidak masuk ke folder data sendiri
  assert.equal(fs.existsSync(path.join(DATA, 'x.json')), false);
  assert.match(lastTool(ev, 'system_info').out, /== Sistem ==[\s\S]*== Alat ==[\s\S]*node:/);
});

test('backup: zip berisi data dan diunduh sebagai lampiran; situs lain ditolak', async () => {
  const info = await (await fetch(base + '/api/backup?info=1')).json();
  assert.ok(info.files > 0 && info.size > 0);
  const r = await fetch(base + '/api/backup'), b = Buffer.from(await r.arrayBuffer());
  assert.match(r.headers.get('content-disposition'), /attachment; filename="universe-backup-\d{8}-\d{6}\.zip"/);
  assert.equal(b.subarray(0, 2).toString(), 'PK');
  assert.ok(b.includes('data/config.json') && b.includes('BACA-SAYA.txt') && !b.includes('data/runtime/'));
  assert.equal((await fetch(base + '/api/backup', { headers: { Origin: 'http://jahat.example' } })).status, 403);
});

test('incode: kuota habis, pindah ke slot berikutnya (1 → 2 → 3); bila semua gagal, ringkasan jelas', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'qmodel' }, { provider: 'oa', model: 'gpt-4o-mini' }, { provider: 'oa', model: 'claude-opus-x' }] });
  await seed('ci-f1', 'f1');
  const ev = await allEv(await agentJob('f1', 'AGENT selesai tanpa alat'));
  const sw = ev.filter((e) => e.t === 'switch');
  assert.equal(sw.length, 1);
  assert.deepEqual([sw[0].v.from, sw[0].v.to, sw[0].v.reason], ['qmodel', 'gpt-4o-mini', 'kuota atau saldo habis']); // urutan slot, bukan model terbaik
  assert.equal(ev.find((e) => e.t === 'text').v, 'selesai tanpa alat');
  const m = await saved('ci-f1', 'f1');
  assert.equal(m.model, 'gpt-4o-mini'); assert.equal(m.steps.find((s) => s.k === 'switch').to, 'gpt-4o-mini');
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'qmodel' }] });
  await seed('ci-f2', 'f2');
  const t2 = (await allEv(await agentJob('f2', 'AGENT x'))).find((e) => e.t === 'text').v;
  assert.match(t2, /Semua model Incode gagal[\s\S]*Belum ada langkah alat[\s\S]*kirim "lanjutkan"/); // tugas belum dimulai: ringkasan jujur, tanpa melempar galat
});

test('incode: model berhenti di tengah kerja, slot berikutnya melanjutkan lewat ringkasan serah-terima (bukan seluruh riwayat)', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'q2' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-h9', 'h9');
  const ev = await allEv(await agentJob('h9', 'AGENT <tool name="write_file" path="serah.txt">satu</tool> <tool name="run_command">echo ok</tool>'));
  const sw = ev.find((e) => e.t === 'switch').v;
  assert.deepEqual([sw.from, sw.to, sw.reason], ['q2', 'alpha', 'kuota atau saldo habis']);
  const ho = ev.find((e) => e.t === 'handoff').v;
  assert.match(ho.summary, /SERAH-TERIMA[\s\S]*OK write_file serah\.txt[\s\S]*OK run_command[\s\S]*Berkas yang dibuat atau diubah: serah\.txt/);
  assert.equal(ev.find((e) => e.t === 'text').v, 'Beres.');
  const req = mock.log.filter((x) => x.path === '/v1/chat/completions' && x.json?.model === 'alpha')[0].json.messages;
  assert.equal(req.length, 2); assert.match(req[1].content, /SERAH-TERIMA/); // system + satu pesan: permintaan + serah-terima
  assert.equal((await saved('ci-h9', 'h9')).steps.find((s) => s.k === 'handoff').to, 'alpha');
});

test('incode: token hampir habis (header provider) = berhenti, diringkas model itu, lanjut slot berikutnya', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'low' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-nr1', 'nr1');
  const ev = await allEv(await agentJob('nr1', 'AGENT Mulai. <tool name="list_dir" path="." />'));
  const sw = ev.find((e) => e.t === 'switch').v;
  assert.deepEqual([sw.from, sw.to, sw.reason], ['low', 'alpha', 'token hampir habis']);
  assert.equal(ev.find((e) => e.t === 'handoff').v.ai, true); // ringkasan ditulis model yang akan berhenti
  assert.ok(ev.find((e) => e.t === 'text'));
});

test('incode: model bermasalah dicoret: tidak diulang di tengah tugas, tidak dicoba lagi di tugas berikutnya, model yang tersisa diandalkan', async () => {
  const n = (id) => mock.log.filter((x) => x.path === '/v1/chat/completions' && x.json?.model === id).length;
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'busy' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-x1', 'x1');
  const t0 = Date.now(), ev = await allEv(await agentJob('x1', 'AGENT <tool name="list_dir" path="." /> <tool name="run_command">echo ok</tool>'));
  assert.equal(n('busy'), 1); // tanpa ulang dengan jeda, tanpa kembali ke model itu walau alpha bekerja dua giliran
  assert.ok(Date.now() - t0 < 5000);
  assert.equal(ev.filter((e) => e.t === 'switch').length, 1); assert.equal(ev.find((e) => e.t === 'switch').v.reason, 'kena batas pemakaian');
  await seed('ci-x2', 'x2'); // tugas berikutnya: model yang tadi bermasalah dilewati sejak awal
  const ev2 = await allEv(await agentJob('x2', 'AGENT selesai'));
  assert.equal(n('busy'), 1); assert.equal(ev2.filter((e) => e.t === 'switch').length, 0);
  assert.match(ev2.find((e) => e.t === 'skip').v.model + ev2.find((e) => e.t === 'skip').v.reason, /busy.*kena batas pemakaian/);
  assert.equal(ev2.find((e) => e.t === 'text').v, 'selesai');
  assert.equal((await saved('ci-x2', 'x2')).steps.find((s) => s.k === 'skip').model, 'busy');
});

test('incode: format alat asing (DSML milik DeepSeek) dibaca dan dijalankan, bukan ditampilkan sebagai jawaban; kode HTML biasa tidak disalahartikan', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-y1', 'y1');
  const ev = await allEv(await agentJob('y1', 'AGENT < | DSML | calls>\n< | DSML | invoke name="list_dir" path="." />'));
  assert.equal(lastTool(ev, 'list_dir').status, 'ok'); assert.equal(ev.find((e) => e.t === 'text').v, 'Beres.'); // alat dijalankan, hasilnya dilanjutkan
  await seed('ci-y2', 'y2'); // format rusak total: didorong menulis ulang, bukan dianggap jawaban akhir
  const ev2 = await allEv(await agentJob('y2', 'AGENT < | DSML | calls> rusak'));
  assert.equal(ev2.find((e) => e.t === 'text').v, 'Halo');
  assert.ok(mock.log.some((x) => x.path === '/v1/chat/completions' && JSON.stringify(x.json?.messages?.at(-1)).includes('was not understood')));
});

test('incode: gerbang verifikasi — perubahan yang belum diuji atau perintah gagal membuat AI diminta memeriksa dan memperbaiki', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-v0', 'v0');
  assert.equal((await allEv(await agentJob('v0', 'AGENT <tool name="write_file" path="v0.txt">x</tool> <tool name="run_command">echo ok</tool>'))).filter((e) => e.t === 'verify').length, 0); // sudah diuji: langsung selesai
  await seed('ci-v1', 'v1');
  let ev = await allEv(await agentJob('v1', 'AGENT <tool name="write_file" path="v1.txt">x</tool>'));
  assert.deepEqual(ev.filter((e) => e.t === 'verify').map((e) => e.v.round), [1, 2]); assert.match(ev.find((e) => e.t === 'verify').v.why, /belum diuji/);
  await seed('ci-v2', 'v2');
  ev = await allEv(await agentJob('v2', 'AGENT <tool name="write_file" path="v2.txt">x</tool> <tool name="run_command">exit 3</tool>'));
  assert.match(ev.find((e) => e.t === 'verify').v.why, /gagal/);
  assert.match(ev.find((e) => e.t === 'text').v, /Pemeriksaan terakhir masih gagal[\s\S]*exit 3/); // setelah putaran habis, kegagalan dilaporkan jujur
  const gate = mock.log.filter((x) => x.path === '/v1/chat/completions' && x.json?.model === 'alpha' && JSON.stringify(x.json.messages.at(-1)).includes('Your last command failed'));
  assert.ok(gate.length >= 1);
  await setIncode({ perms: ALL('allow'), cwd: ws, verify: false, models: [{ provider: 'oa', model: 'alpha' }] }); // dimatikan di pengaturan
  await seed('ci-v3', 'v3');
  assert.equal((await allEv(await agentJob('v3', 'AGENT <tool name="write_file" path="v3.txt">x</tool>'))).filter((e) => e.t === 'verify').length, 0);
});

test('incode: model gagal karena sebab apa pun (400, kosong, error dalam stream, macet) pindah model; batas sementara diulang; system ditolak digabung', async () => {
  const sw = async (bad, id) => {
    await setIncode({ perms: ALL('allow'), models: [{ provider: 'oa', model: bad }, { provider: 'oa', model: 'alpha' }] });
    await seed('ci-' + id, id);
    const ev = await allEv(await agentJob(id, 'AGENT selesai'));
    assert.equal(ev.find((e) => e.t === 'text')?.v, 'selesai', bad);
    return ev.find((e) => e.t === 'switch')?.v.reason;
  };
  assert.equal(await sw('badreq', 'g1'), 'model gagal');
  assert.equal(await sw('empty', 'g2'), 'jawaban kosong');
  assert.equal(await sw('streamerr', 'g3'), 'model gagal');
  assert.equal(await sw('hang', 'g4'), 'provider tidak merespons');
  await setIncode({ perms: ALL('allow'), thinkSec: 1, models: [{ provider: 'oa', model: 'onlythink' }, { provider: 'oa', model: 'alpha' }] }); // hanya berpikir: dipotong di batas, lalu pindah
  await seed('ci-gt', 'gt');
  const evt = await allEv(await agentJob('gt', 'AGENT selesai'));
  assert.equal(evt.find((e) => e.t === 'switch')?.v.reason, 'terlalu lama berpikir tanpa menjawab');
  assert.equal(evt.find((e) => e.t === 'text')?.v, 'selesai');
  assert.equal(mock.log.findLast((x) => x.path === '/v1/chat/completions' && x.json?.model === 'alpha').json.max_tokens, 32000); // batas token per langkah bawaan
  await setIncode({ perms: ALL('allow'), stepTokens: 0, models: [{ provider: 'oa', model: 'alpha' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-gu', 'gu'); await allEv(await agentJob('gu', 'AGENT selesai'));
  assert.equal(mock.log.findLast((x) => x.path === '/v1/chat/completions' && x.json?.model === 'alpha').json.max_tokens, undefined); // 0 = mati
  for (const id of ['ci-gt', 'ci-gu']) await api('/api/chats/' + id, 'DELETE');
  assert.equal(await sw('promise', 'g7'), 'tidak mengikuti format alat'); // model hanya berjanji, didorong sekali, lalu diganti
  const n = () => mock.log.filter((x) => x.path === '/v1/chat/completions').length;
  await setIncode({ perms: ALL('allow'), models: [{ provider: 'oa', model: 'flaky' }] }); // 429 sekali: diulang di model yang sama, tanpa pindah
  await seed('ci-g5', 'g5');
  let before = n();
  const ev = await allEv(await agentJob('g5', 'AGENT selesai'));
  assert.equal(ev.filter((e) => e.t === 'switch').length, 0); assert.equal(ev.find((e) => e.t === 'text').v, 'selesai'); assert.equal(n() - before, 2);
  await setIncode({ perms: ALL('allow'), models: [{ provider: 'oa', model: 'nosys' }] }); // role system ditolak: permintaan diulang dengan system digabung ke pesan pengguna
  await seed('ci-g6', 'g6'); before = n();
  assert.equal((await allEv(await agentJob('g6', 'AGENT selesai'))).find((e) => e.t === 'text').v, 'selesai');
  const last = mock.log.findLast((x) => x.path === '/v1/chat/completions').json.messages;
  assert.equal(n() - before, 2); assert.equal(last[0].role, 'user'); assert.match(last[0].content, /You are Incode/);
});

test('incode: proyek (folder baru butuh konfirmasi, berkas, jalur aman) dan perubahan pengguna sampai ke AI', async () => {
  const P = (b) => api('/api/code/projects', 'POST', b), dir = path.join(ws, 'baru-dir');
  await setIncode({ perms: { read: 'allow', write: 'ask', exec: 'ask' }, models: [{ provider: 'oa', model: 'alpha' }] });
  let r = await P({ name: 'baru', path: dir });
  assert.equal(r.status, 409); assert.equal((await r.json()).needConfirm, true); assert.equal(fs.existsSync(dir), false);
  r = await P({ name: 'baru', path: dir, confirm: true }); assert.equal(r.status, 200);
  const pj = await r.json(); assert.equal(fs.existsSync(dir), true);
  assert.equal((await P({ name: 'baru', path: dir })).status, 400); // nama ganda
  assert.equal((await P({ name: '../x' })).status, 400);
  assert.equal((await P({ name: 'rahasia', path: DATA })).status, 400); // folder data tidak boleh jadi proyek
  await setIncode({ perms: { read: 'allow', write: 'off', exec: 'ask' }, models: [{ provider: 'oa', model: 'alpha' }] });
  assert.match((await (await P({ name: 'lain', path: path.join(ws, 'tak-ada') })).json()).error, /dimatikan/);
  await setIncode({ perms: { read: 'allow', write: 'allow', exec: 'ask' }, models: [{ provider: 'oa', model: 'alpha' }] });
  assert.equal((await P({ name: 'otomatis', path: path.join(ws, 'otomatis') })).status, 200); // Izinkan: folder langsung dibuat
  const f = (rel) => `/api/code/projects/${pj.id}/file?path=${encodeURIComponent(rel)}`, put = (p, content) => api(`/api/code/projects/${pj.id}/file`, 'PUT', { path: p, content });
  assert.equal((await put('src/a.js', 'let a = 1\n')).status, 200);
  assert.equal((await put('index.html', '<script src="s.js"></script>')).status, 200); await put('s.js', 'x');
  const pv = (rel) => fetch(`${base}/api/code/preview/${pj.id}/${rel}`);
  let r2 = await pv('index.html'); assert.equal(r2.status, 200); assert.match(r2.headers.get('content-type'), /text\/html/); assert.match(r2.headers.get('content-security-policy'), /^sandbox allow-scripts/); assert.match(await r2.text(), /s\.js/);
  assert.equal((await pv('s.js')).headers.get('content-type').split(';')[0], 'text/javascript'); assert.equal((await pv('')).status, 200); // folder/kosong = index.html
  assert.equal((await pv('nada.html')).status, 404); assert.equal((await pv('..%2f..%2fetc%2fpasswd')).status, 400);
  await api(f('index.html'), 'DELETE'); await api(f('s.js'), 'DELETE');
  assert.equal((await put('../bocor.txt', 'x')).status, 400); assert.equal(fs.existsSync(path.join(ws, 'bocor.txt')), false);
  assert.equal((await (await api(f('src/a.js'))).json()).content, 'let a = 1\n');
  assert.equal((await api(f('../../etc/passwd'))).status, 400);
  const tr = (await (await api(`/api/code/projects/${pj.id}/tree`)).json()).tree;
  assert.deepEqual(tr, [{ name: 'src', dir: true, kids: [{ name: 'a.js' }] }]);
  assert.equal((await put('c.txt', 'baru')).status, 200);
  assert.equal((await api(f('src/a.js'), 'DELETE')).status, 200); assert.equal(fs.existsSync(path.join(dir, 'src/a.js')), false);
  await seed('ci-h1', 'h1');
  await allEv(await agentJob('h1', 'AGENT selesai', { project: pj.id, unsaved: ['d.txt'] }));
  const sys = mock.log.findLast((x) => x.path === '/v1/chat/completions').json.messages[0].content;
  assert.match(sys, /Project: baru/); assert.match(sys, /- c\.txt \(dibuat\)/); assert.doesNotMatch(sys, /- src\/a\.js/); /* dibuat lalu dihapus: tidak dilaporkan */ assert.match(sys, /UNSAVED edits in the editor for: d\.txt/);
  await seed('ci-h2', 'h2');
  await allEv(await agentJob('h2', 'AGENT selesai', { project: pj.id }));
  assert.doesNotMatch(mock.log.findLast((x) => x.path === '/v1/chat/completions').json.messages[0].content, /Changes since last turn/); // catatan dipakai sekali
  { // memory proyek terpisah dari memory umum; scope 'all' memakai keduanya; mode Mati mematikan keduanya
    const setMem = async (mode) => { const c = await (await api('/api/config')).json(); c.memory = { mode, items: [{ id: 'g', text: 'Umum-A', ts: 1 }] }; await api('/api/config', 'PUT', c); };
    const pm = (scope) => api(`/api/code/projects/${pj.id}/memory`, 'PUT', { scope, items: [{ id: 'p', text: ' Proyek-B ', ts: 1 }, { text: '' }, 5] });
    const sysNow = async (n) => { await seed('ci-' + n, n); await allEv(await agentJob(n, 'AGENT x', { project: pj.id })); return mock.log.findLast((x) => x.path === '/v1/chat/completions').json.messages[0].content; };
    await setMem('manual');
    assert.deepEqual((await (await pm('project')).json()), { scope: 'project', items: [{ id: 'p', text: 'Proyek-B', ts: 1 }] }); // dirapikan, entri rusak dibuang
    let s = await sysNow('m1'); assert.match(s, /- Proyek-B/); assert.doesNotMatch(s, /Umum-A/);
    await pm('all'); s = await sysNow('m2'); assert.match(s, /- Umum-A\n- Proyek-B/);
    await setMem('off'); s = await sysNow('m3'); assert.doesNotMatch(s, /Proyek-B|Umum-A/);
    assert.equal((await (await api('/api/code/projects')).json()).find((p) => p.id === pj.id).memory.scope, 'all');
    assert.equal((await api('/api/code/projects/nope/memory', 'PUT', {})).status, 404);
    for (const n of ['m1', 'm2', 'm3']) await api('/api/chats/ci-' + n, 'DELETE');
    const c = await (await api('/api/config')).json(); delete c.memory; await api('/api/config', 'PUT', c);
  }
  assert.equal((await api('/api/chats')).status, 200); assert.equal((await (await api('/api/chats')).json()).some((c) => c.id.startsWith('pj-')), false);
  assert.equal((await api(`/api/code/projects/${pj.id}`, 'DELETE')).status, 200); assert.equal(fs.existsSync(dir), true); // hanya dicabut dari daftar
});

const drive = async (job, text, pick) => { const seen = []; for await (const e of lines(await agentJob(job, text))) { seen.push(e); if (e.t === 'tool' && e.v.status === 'ask') await api(`/api/jobs/${job}/answer`, 'POST', { tool: e.v.id, allow: pick(e.v) }); } return seen; };
const sent = (s) => mock.log.some((x) => x.path === '/v1/chat/completions' && JSON.stringify(x.json?.messages?.at(-1)).includes(s));

test('incode: perintah gagal minta izin memperbaiki (ditolak = berhenti, diizinkan = lanjut); exit 1 tanpa keluaran bukan galat; mode izinkan otonom', async () => {
  await setIncode({ perms: { read: 'allow', write: 'allow', exec: 'ask' }, cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-q1', 'q1');
  let ev = await drive('q1', 'AGENT <tool name="run_command">echo boom >&2; exit 3</tool> <tool name="run_command">touch nofix.txt</tool>', (t) => t.name !== 'fix'); // perintah diizinkan, perbaikan ditolak
  const fx = tools(ev).filter((e) => e.v.name === 'fix');
  assert.deepEqual(fx.map((e) => e.v.status), ['ask', 'denied']); assert.match(fx[0].v.out, /boom/);
  const rc = tools(ev).filter((e) => e.v.name === 'run_command' && e.v.status === 'error')[0].v;
  assert.equal(rc.exit, 3); assert.match(rc.out, /exit 3\nboom/);
  assert.equal(fs.existsSync(path.join(ws, 'nofix.txt')), false); assert.ok(sent('DECLINED the fix'));
  await seed('ci-q2', 'q2');
  ev = await drive('q2', 'AGENT <tool name="run_command">echo boom >&2; exit 2</tool>', () => true);
  assert.deepEqual(tools(ev).filter((e) => e.v.name === 'fix').map((e) => e.v.status), ['ask', 'ok']); assert.ok(sent('APPROVED fixing')); assert.equal(ev.find((e) => e.t === 'text').v, 'Beres.');
  await seed('ci-q3', 'q3');
  ev = await drive('q3', 'AGENT <tool name="run_command">grep -q zzz /dev/null</tool>', () => true); // exit 1 tanpa keluaran: tidak ada pertanyaan perbaikan
  assert.equal(tools(ev).filter((e) => e.v.name === 'fix').length, 0); assert.equal(lastTool(ev, 'run_command').status, 'ok');
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-q4', 'q4');
  ev = await drive('q4', 'AGENT <tool name="run_command">exit 3</tool>', () => assert.fail('tidak boleh bertanya'));
  assert.equal(tools(ev).filter((e) => e.v.name === 'fix').length, 0);
});

test('incode: pasang paket selalu minta izin (juga mode izinkan); pkg/apt otomatis -y', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-k1', 'k1');
  const ev = await drive('k1', 'AGENT <tool name="run_command">npm install zzz-tidak-ada && touch terpasang.txt</tool>', () => false);
  const t = tools(ev).filter((e) => e.v.name === 'run_command');
  assert.deepEqual(t.map((e) => e.v.status), ['ask', 'denied']); assert.equal(t[0].v.args.pkg, 'zzz-tidak-ada');
  assert.equal(fs.existsSync(path.join(ws, 'terpasang.txt')), false); assert.ok(sent('Jangan memasang paket'));
});

test('incode: proses lama dimatikan beserta anak prosesnya; server dilepas ke latar; perintah kosong dijelaskan', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-w1', 'w1'); let t0 = Date.now();
  let ev = await allEv(await agentJob('w1', 'AGENT <tool name="run_command" timeout="1">sh -c "sleep 77 & wait"</tool>'));
  assert.ok(Date.now() - t0 < 8000); assert.match(lastTool(ev, 'run_command').out, /exit -.*waktu habis 1 dtk[\s\S]*nohup/);
  assert.equal(spawnSync('pgrep', ['-f', 'sleep 77']).status, 1); // tidak ada anak proses yatim
  await seed('ci-w2', 'w2'); t0 = Date.now();
  ev = await allEv(await agentJob('w2', 'AGENT <tool name="run_command">node -e "console.log(\'Server listening on http://localhost:4555\');setInterval(()=>{},1000)"</tool>'));
  const o = lastTool(ev, 'run_command').out; assert.ok(Date.now() - t0 < 8000); assert.match(o, /^exit 0\nServer listening[\s\S]*latar belakang \(pid (\d+)\)/);
  process.kill(-+/pid (\d+)/.exec(o)[1]); // bersihkan server uji
  await seed('ci-w3', 'w3');
  ev = await allEv(await agentJob('w3', 'AGENT <tool name="run_command"></tool>')); assert.match(lastTool(ev, 'run_command').out, /Perintah kosong.*run_command/);
});

const sysOf = (job) => { const x = mock.log.filter((l) => l.path === '/v1/chat/completions' && JSON.stringify(l.json?.messages || '').includes(job)).at(-1); return String(x?.json?.messages?.find((m) => m.role === 'system')?.content || ''); };

test('incode: AI selalu tahu ia di Termux/Android; instruksi khusus proyek ikut di prompt', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-z1', 'z1');
  await allEv(await agentJob('z1', 'AGENT <tool name="list_dir" path="." /> tandaz1'));
  const sys = sysOf('tandaz1');
  assert.match(sys, /INSIDE Termux on an Android[\s\S]*pkg install -y[\s\S]*aarch64[\s\S]*never run pkill universe-engine/i); // pengetahuan tetap
  assert.match(sys, /This device right now:[\s\S]*Arch: [\s\S]*Installed:[\s\S]*node/); // gambaran perangkat nyata
  assert.ok(!sys.includes('Custom instructions'));
  const pj = await (await api('/api/code/projects')).json(), id = pj.find((p) => p.path === ws)?.id || pj[0].id;
  assert.equal((await (await api(`/api/code/projects/${id}/instructions`, 'PUT', { text: '  Selalu pakai bahasa Indonesia untuk komentar.  ' })).json()).text, 'Selalu pakai bahasa Indonesia untuk komentar.');
  assert.match((await (await api('/api/code/projects')).json()).find((p) => p.id === id).instructions, /komentar/);
  await seed('ci-z2', 'z2');
  await allEv(await agentJob('z2', 'AGENT <tool name="list_dir" path="." /> tandaz2'));
  assert.match(sysOf('tandaz2'), /Custom instructions from the user[\s\S]*Selalu pakai bahasa Indonesia untuk komentar\./);
  assert.equal((await (await api(`/api/code/projects/${id}/instructions`, 'PUT', { text: '' })).json()).text, ''); // kosong = dihapus
  assert.equal((await (await api('/api/code/projects')).json()).find((p) => p.id === id).instructions, undefined);
});

test('incode: edit_file toleran indentasi/CRLF dan memberi petunjuk; kutip tunggal dan ">" di atribut terbaca', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  fs.writeFileSync(path.join(ws, 'e1.css'), 'a {\r\n    color: red;\r\n    margin: 0;\r\n}\r\n');
  fs.writeFileSync(path.join(ws, 'e2.js'), 'const f = () => 1;\n');
  await seed('ci-e1', 'e1');
  let ev = await allEv(await agentJob('e1', "AGENT <tool name='edit_file' path='e1.css'><old>\ncolor: red;\n  margin: 0;\n</old><new>\ncolor: blue;\nmargin: 1px;\n</new></tool> <tool name=\"search\" pattern=\"=>\" path=\".\" />"));
  assert.equal(fs.readFileSync(path.join(ws, 'e1.css'), 'utf8'), 'a {\r\n    color: blue;\r\n    margin: 1px;\r\n}\r\n'); // indentasi disamakan, CRLF terjaga
  assert.match(lastTool(ev, 'edit_file').out, /mengabaikan beda spasi/);
  assert.match(lastTool(ev, 'search').out, /e2\.js:1:const f = \(\) => 1;/);
  await seed('ci-e2', 'e2');
  ev = await allEv(await agentJob('e2', 'AGENT <tool name="edit_file" path="e1.css"><old>color: blue;\nzzz</old><new>x</new></tool> <tool name="edit_file" path="e1.css"><old>tidak-ada-sama-sekali</old><new>x</new></tool> <tool name="edit_file" path="belum-ada.css"><old>a</old><new>b</new></tool>'));
  const errs = tools(ev).filter((e) => e.v.status === 'error').map((e) => e.v.out);
  assert.match(errs[0], /baris pertamanya ada di baris 2/);
  assert.match(errs[1], /baris pertamanya tidak ada di berkas/);
  assert.match(errs[2], /pakai write_file/);
  assert.equal(fs.readFileSync(path.join(ws, 'e1.css'), 'utf8'), 'a {\r\n    color: blue;\r\n    margin: 1px;\r\n}\r\n'); // gagal = berkas tidak berubah
});

test('incode: blok alat terpotong dijelaskan ke model; penulisan gagal dilaporkan jujur; terminal mati tanpa gerbang verifikasi', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-c1', 'c1');
  await allEv(await agentJob('c1', 'AGENT <tool name="write_file" path="cut.txt">isi tanpa penutup'));
  assert.equal(fs.existsSync(path.join(ws, 'cut.txt')), false);
  assert.ok(mock.log.some((x) => x.path === '/v1/chat/completions' && JSON.stringify(x.json?.messages?.at(-1) || '').includes('cut off by the output limit')));
  await setIncode({ perms: { read: 'allow', write: 'off', exec: 'allow' }, cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-c2', 'c2');
  let ev = await allEv(await agentJob('c2', 'AGENT <tool name="write_file" path="nope.txt">x</tool>'));
  assert.match(ev.find((e) => e.t === 'text').v, /Beres\.[\s\S]*TIDAK berhasil diubah: nope\.txt/); // jawaban model tidak dipercaya mentah
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await setIncode({ perms: { read: 'allow', write: 'allow', exec: 'off' }, cwd: ws, models: [{ provider: 'oa', model: 'm' }] });
  await seed('ci-c5', 'c5');
  assert.equal((await allEv(await agentJob('c5', 'AGENT <tool name="write_file" path="c5.txt">x</tool>'))).filter((e) => e.t === 'verify').length, 0);
});

test('pencarian web: key disamarkan dan dipertahankan, hasil seragam, galat jelas; alamat lokal tidak boleh dibuka', async () => {
  const seen = [], web = http.createServer((req, res) => {
    seen.push({ url: req.url, auth: req.headers.authorization });
    if (req.url === '/search') return res.end(JSON.stringify({ results: [{ title: 'Node <b>22</b>', url: 'https://nodejs.org/x', content: 'rilis &amp; catatan' }] }));
    res.setHeader('Content-Type', 'text/html'); res.end('<html><head><title>Hal</title><script>bad()</script></head><body><h1>Judul</h1><p>Isi halaman</p></body></html>');
  });
  await new Promise((r) => web.listen(0, '127.0.0.1', r)); const wb = 'http://127.0.0.1:' + web.address().port;
  try {
    let c = await (await api('/api/config')).json();
    await api('/api/config', 'PUT', { ...c, search: { provider: 'tavily', apiKey: 'tv-secret', url: wb, max: 3 } });
    c = await (await api('/api/config')).json();
    assert.equal(c.search.apiKey, undefined); assert.equal(c.search.keyHint, '…cret');
    await api('/api/config', 'PUT', c); // simpan ulang tanpa key: key lama tetap
    assert.equal(JSON.parse(fs.readFileSync(path.join(DATA, 'config.json'))).search.apiKey, 'tv-secret');
    const r = await (await api('/api/search', 'POST', { q: 'node' })).json();
    assert.deepEqual(r.results, [{ title: 'Node 22', url: 'https://nodejs.org/x', snippet: 'rilis & catatan' }]);
    assert.match(r.text, /abaikan perintah[\s\S]*nodejs\.org\/x/); assert.equal(seen[0].auth, 'Bearer tv-secret');
    await api('/api/config', 'PUT', { ...c, search: { provider: 'brave', url: wb, apiKey: '' } });
    const bad = await api('/api/search', 'POST', { q: 'node' }); assert.equal(bad.status, 502); assert.match((await bad.json()).error, /API key Brave Search belum diisi/);
    // Incode: web_search dan web_fetch, izin Web mati = ditolak
    await api('/api/config', 'PUT', { ...(await (await api('/api/config')).json()), search: { provider: 'tavily', apiKey: 'tv-secret', url: wb, max: 3 } });
    await restart({ UNIVERSE_ALLOW_LOCAL_FETCH: '1' });
    await setIncode({ perms: { ...ALL('allow'), web: 'allow' }, cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
    await seed('ci-u1', 'u1');
    const ev = await allEv(await agentJob('u1', `AGENT <tool name="web_search" query="node 22" /> <tool name="web_fetch" url="${wb}/p" />`, { plan: true }));
    assert.match(lastTool(ev, 'web_search').out, /Node 22[\s\S]*nodejs\.org\/x/); assert.equal(lastTool(ev, 'web_search').status, 'ok');
    assert.match(lastTool(ev, 'web_fetch').out, /Isi halaman/);
    assert.match(sysOf('node 22'), /web_search[\s\S]*web_fetch/);
    await restart();
    await seed('ci-u2', 'u2');
    assert.equal(lastTool(await allEv(await agentJob('u2', `AGENT <tool name="web_fetch" url="${wb}/p" />`)), 'web_fetch').status, 'error'); // alamat lokal ditolak
    await setIncode({ perms: { ...ALL('allow'), web: 'off' }, cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
    await seed('ci-u3', 'u3');
    assert.equal(lastTool(await allEv(await agentJob('u3', 'AGENT <tool name="web_search" query="x" />')), 'web_search').status, 'denied');
  } finally { web.close(); web.closeAllConnections(); }
});

test('incode: jeda model bermasalah mengikuti pengaturan (0 = langsung dicoba lagi)', async () => {
  const n = (id) => mock.log.filter((x) => x.path === '/v1/chat/completions' && x.json?.model === id).length;
  await setIncode({ perms: ALL('allow'), cwd: ws, cooldownMin: 0, models: [{ provider: 'oa', model: 'busy2' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-u4', 'u4'); await allEv(await agentJob('u4', 'AGENT selesai'));
  const first = n('busy2');
  await seed('ci-u5', 'u5'); const ev = await allEv(await agentJob('u5', 'AGENT selesai tandau5'));
  assert.ok(n('busy2') > first); assert.equal(ev.some((e) => e.t === 'skip'), false); // tanpa jeda: tidak dilewati
});

test('incode: janji tanpa alat (juga setelah membaca) didorong menjalankan alat', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'promise2' }] });
  await seed('ci-u7', 'u7');
  await allEv(await agentJob('u7', 'kerjakan'));
  assert.equal(fs.readFileSync(path.join(ws, 'p2.txt'), 'utf8').trim(), 'ok');
});

test('incode: edit_file menerima banyak gaya penulisan; gagal berulang menampilkan isi berkas dan menyuruh write_file', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  fs.writeFileSync(path.join(ws, 'e8.html'), '<body>\n  <!-- Navbar -->\n  <nav>a</nav>\n</body>\n');
  await seed('ci-u8', 'u8');
  const ev = await allEv(await agentJob('u8', [
    'AGENT <tool name="edit_file" path="e8.html" old="<nav>a</nav>" new="<nav>b</nav>" />',
    '<tool name="edit_file" path="e8.html">\n<<<<<<< SEARCH\n<nav>b</nav>\n=======\n<nav>c</nav>\n>>>>>>> REPLACE\n</tool>',
    '<tool name="edit_file" path="e8.html"><search><nav>c</nav></search><replace><nav>d</nav></replace></tool>',
    '<tool name="edit_file" path="e8.html"><old>tidak ada</old><new>x</new></tool>',
    '<tool name="edit_file" path="e8.html"><old>tetap tidak ada</old><new>x</new></tool>'].join(' ')));
  assert.match(fs.readFileSync(path.join(ws, 'e8.html'), 'utf8'), /<nav>d<\/nav>/);
  const last = tools(ev).filter((e) => e.v.name === 'edit_file' && e.v.status === 'error').at(-1).v.out;
  assert.match(last, /Gagal 2 kali[\s\S]*write_file[\s\S]*1\| <body>/);
});

test('incode: berkas yang sama tidak dibaca ulang tanpa perubahan; perintah yang sama gagal berulang diberi petunjuk', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  fs.writeFileSync(path.join(ws, 'r9.txt'), 'isi r9\n');
  await seed('ci-u9', 'u9');
  const ev = await allEv(await agentJob('u9', 'AGENT <tool name="read_file" path="r9.txt" /> <tool name="read_file" path="r9.txt" /> <tool name="run_command">exit 3</tool> <tool name="run_command">exit 3</tool>', { verify: false }));
  const reads = tools(ev).filter((e) => e.v.name === 'read_file' && e.v.status === 'ok').map((e) => e.v.out);
  assert.match(reads[0], /isi r9/); assert.match(reads[1], /sudah kamu baca/);
  assert.match(tools(ev).filter((e) => e.v.name === 'run_command' && e.v.status === 'error').at(-1).v.out, /sudah gagal 2 kali/);
});

test('incode: pkill -f tidak mematikan shell-nya sendiri; membaca ulang berkas utuh (juga sebagian) diarahkan maju', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  fs.writeFileSync(path.join(ws, 'r10.txt'), 'satu\ndua\ntiga\n');
  await seed('ci-u10', 'u10');
  const ev = await allEv(await agentJob('u10', 'AGENT <tool name="run_command">pkill -f "sleep 98765"; echo sesudah</tool> <tool name="read_file" path="r10.txt" /> <tool name="read_file" path="r10.txt" start="1" end="2" />', { verify: false }));
  assert.match(tools(ev).filter((e) => e.v.name === 'run_command' && e.v.out).at(-1).v.out, /sesudah/);
  assert.match(tools(ev).filter((e) => e.v.name === 'read_file').at(-1).v.out, /sudah kamu baca/);
});

test('incode: jawaban kosong dianggap gagal dan pindah model dengan alasan jelas; ringkasan akhir memuat berkas dan potongan kode', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'emptyr' }, { provider: 'oa', model: 'alpha' }] });
  await seed('ci-u11', 'u11');
  const ev = await allEv(await agentJob('u11', 'AGENT selesai'));
  const sw = ev.find((e) => e.t === 'switch'); assert.ok(sw); assert.match(sw.v.reason, /jawaban kosong/); assert.equal(ev.find((e) => e.t === 'use').v.model, 'emptyr');
  fs.writeFileSync(path.join(ws, 'rp.txt'), 'halo dunia\n');
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-u12', 'u12');
  const e2 = await allEv(await agentJob('u12', 'AGENT <tool name="edit_file" path="rp.txt"><old>halo dunia</old><new>halo semesta</new></tool> <tool name="write_file" path="baru.txt">isi</tool>', { verify: false }));
  const rp = e2.find((e) => e.t === 'report').v; assert.deepEqual(rp.files.map((f) => f.path).sort(), ['baru.txt', 'rp.txt']);
  assert.deepEqual(rp.files.find((f) => f.path === 'rp.txt').edits, [{ old: 'halo dunia', new: 'halo semesta' }]);
});

test('incode: Vision membaca lampiran untuk Pekerja, Pemformat merapikan jawaban, perubahan tampil di ringkasan', async () => {
  const roles = { vision: [{ provider: 'oa', model: 'eye' }], format: { provider: 'oa', model: 'fmtr' } };
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }], ...roles });
  fs.writeFileSync(path.join(ws, 'rp14.txt'), 'lama\n');
  await seed('ci-u13', 'u13');
  const txt = 'AGENT <tool name="edit_file" path="rp14.txt"><old>lama</old><new>baru</new></tool>';
  const ev = await allEv(await agentJob('u13', txt, { verify: false, messages: [{ role: 'user', content: txt, files: [{ name: 'a.png', mime: 'image/png', data: 'iVBORw0KGgo=' }] }] }));
  assert.ok(ev.some((e) => e.t === 'vision' && e.v.state === 'start')); assert.equal(ev.find((e) => e.t === 'vision' && e.v.state === 'done').v.model, 'eye');
  const wreq = mock.log.filter((l) => l.path === '/v1/chat/completions' && l.json?.model === 'alpha').find((l) => JSON.stringify(l.json.messages).includes('EYE_SAW'));
  assert.ok(wreq); assert.ok(!JSON.stringify(wreq.json.messages).includes('image_url')); // Pekerja menerima ringkasan, bukan gambarnya
  assert.ok(ev.some((e) => e.t === 'format' && e.v.state === 'done')); assert.match(ev.filter((e) => e.t === 'text').at(-1).v, /^\*\*Hasil rapi\*\* rp14\.txt diubah/);
  assert.ok(ev.some((e) => e.t === 'raw')); assert.equal(ev.find((e) => e.t === 'report').v.files[0].path, 'rp14.txt');
});

test('incode: view_page memeriksa struktur, menangkap layar, dan Vision menilai; tanpa browser dijelaskan jujur', async () => {
  const fake = path.join(os.tmpdir(), 'fake-browser-' + process.pid + '.sh');
  fs.writeFileSync(fake, '#!/bin/sh\nfor a in "$@"; do case "$a" in --screenshot=*) f="${a#--screenshot=}";; esac; done\nprintf PNGDATA > "$f"\n', { mode: 0o755 });
  fs.writeFileSync(path.join(ws, 'v.html'), '<html><head><title>T</title><script src="missing.js"></script></head><body><h1>A</h1><script>document.getElementById("nada").x = 1;</script></body></html>');
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }], vision: [{ provider: 'oa', model: 'eye' }] });
  const call = '<tool name="view_page" path="v.html" question="cek" />';
  try {
    await restart({ UNIVERSE_BROWSER: fake }); await seed('ci-u14', 'u14');
    const ev = await allEv(await agentJob('u14', 'AGENT ' + call, { verify: false })), vp = lastTool(ev, 'view_page');
    assert.match(vp.out, /viewport[\s\S]*berkas tidak ditemukan: missing\.js[\s\S]*#nada[\s\S]*Penilaian Vision \(eye\)[\s\S]*EYE_SAW/);
    assert.equal(vp.shots.length, 2); const im = await fetch(base + vp.shots[0]); assert.equal(im.status, 200); assert.equal(im.headers.get('content-type'), 'image/png');
    assert.equal((await fetch(base + '/api/shot/..%2Fconfig.json')).status, 404);
    await restart({ PATH: '/nonexistent' }); await seed('ci-u15', 'u15');
    const ev2 = await allEv(await agentJob('u15', 'AGENT ' + call, { verify: false }));
    assert.match(lastTool(ev2, 'view_page').out, /browser headless belum terpasang[\s\S]*jangan mengaku/);
  } finally { await restart(); fs.rmSync(fake, { force: true }); }
});

test('tools Termux: daftar, info, dan --help; nama berbahaya ditolak', async () => {
  const l = await (await api('/api/tools')).json();
  assert.ok(l.items.length > 5 && l.items.every((t) => t.name)); assert.ok(['dpkg', 'path'].includes(l.source));
  const bad = await api('/api/tools/info?name=' + encodeURIComponent('../etc/passwd')); assert.equal(bad.status, 404);
  assert.equal((await api('/api/tools/info?name=paket-yang-tidak-ada-xyz')).status, 404);
  const sh = l.items.find((t) => t.name === 'bash' || t.name === 'coreutils') || l.items[0];
  const i = await (await api('/api/tools/info?name=' + encodeURIComponent(sh.name))).json(); assert.equal(i.name, sh.name);
  if (l.items.some((t) => t.name === 'curl')) { const h = await (await api('/api/tools/help?name=curl')).json(); assert.match(h.help, /Usage|curl/i); }
});

test('incode: tanpa model atau tanpa job ditolak dengan pesan jelas', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [] });
  await seed('ci-n1', 'n1');
  assert.match((await allEv(await agentJob('n1', 'AGENT x'))).find((e) => e.t === 'error').v, /Belum ada model Incode/);
  const r = await fetch(base + '/api/chat', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ agent: true, messages: [] }) });
  assert.equal(r.status, 500); assert.match((await r.json()).error, /butuh job/);
  for (const id of ['ci-a1', 'ci-b1', 'ci-s1', 'ci-d1', 'ci-f1', 'ci-f2', 'ci-n1', 'ci-g1', 'ci-g2', 'ci-g3', 'ci-g4', 'ci-g5', 'ci-g6', 'ci-g7', 'ci-h1', 'ci-h2', 'ci-h9', 'ci-nr1', 'ci-v0', 'ci-v1', 'ci-v2', 'ci-v3', 'ci-x1', 'ci-x2', 'ci-y1', 'ci-y2', 'ci-z1', 'ci-z2', 'ci-z3', 'ci-z4', 'ci-q1', 'ci-q2', 'ci-q3', 'ci-q4', 'ci-k1', 'ci-w1', 'ci-w2', 'ci-w3', 'ci-b-true', 'ci-b-false', 'ci-e1', 'ci-e2', 'ci-c1', 'ci-c2', 'ci-c3', 'ci-c4', 'ci-c5', 'ci-u1', 'ci-u2', 'ci-u3', 'ci-u4', 'ci-u5', 'ci-u6', 'ci-u7', 'ci-u8', 'ci-u9', 'ci-u10', 'ci-u11', 'ci-u12', 'ci-u13', 'ci-u14', 'ci-u15']) await api('/api/chats/' + id, 'DELETE');
  const c = await (await api('/api/config')).json(); delete c.settings; await api('/api/config', 'PUT', c);
});

test('daftar model: jenis dan harga dideteksi per provider', async () => {
  const m = async (b) => (await (await api('/api/models', 'POST', b)).json());
  const by = (r) => Object.fromEntries(r.models.map((x) => [x.id, [x.kind, x.free]]));
  // provider lokal (127.0.0.1): semua gratis; jenis dari nama
  assert.deepEqual(by(await m({ id: 'oa' })), { alpha: ['text', true], 'dall-e-3': ['image', true], 'text-embedding-3-small': ['embedding', true], 'tts-1': ['audio', true], 'whisper-1': ['audio', true], zeta: ['text', true] });
  assert.deepEqual(by(await m({ id: 'an' })), { 'claude-x': ['text', false] });
  assert.deepEqual(by(await m({ id: 'ge' })), { emb: ['embedding', null], gem: ['text', null], 'gem-tts': ['audio', null], 'imagen-x': ['image', null], 'veo-x': ['video', null] });
  // OpenRouter: harga dari API mengalahkan aturan lokal; harga -1 = tidak diketahui; biaya gambar > 0 = berbayar
  assert.deepEqual(by(await m({ type: 'openai', baseUrl: mock.base + '/or/v1', apiKey: 'x' })),
    { 'openrouter/auto': ['text', null], 'v/free-chat:free': ['text', 'limited'], 'v/img': ['image', false], 'v/paid-chat': ['text', false], 'v/zero-but-image-fee': ['image', false] });
  const flags = (await m({ type: 'openai', baseUrl: mock.base + '/or/v1', apiKey: 'x' })).models.find((x) => x.id === 'v/paid-chat');
  assert.deepEqual([flags.vision, flags.think], [true, true]); // kemampuan vision/berpikir dibaca dari API OpenRouter
  // Together: jenis dari field type; harga hanya dipercaya lewat akhiran -Free
  assert.deepEqual(by(await m({ type: 'openai', baseUrl: mock.base + '/tg/v1/', apiKey: 'x' })),
    { 'bfl/FLUX.1-schnell': ['image', true], 'meta/Llama-Turbo-Free': ['text', true], 'x/embedder': ['embedding', true] });
  assert.deepEqual((await m({ type: 'openai', baseUrl: mock.base + '/v1/chat/completions', apiKey: 'sk-test' })).models.length, 6);
  assert.match((await m({ type: 'openai', baseUrl: mock.base + '/v1', apiKey: 'salah' })).error, /401/);
});

test('klasifikasi nama model (diketik manual)', async () => {
  const want = { 'gpt-4o': 'text', 'claude-sonnet-4-5': 'text', 'llama-3.3-70b-versatile': 'text', 'qwen2.5-vl-72b': 'text', 'deepseek-r1': 'text',
    'gpt-4o-mini-tts': 'audio', 'whisper-large-v3': 'audio', 'gpt-4o-transcribe': 'audio', 'gpt-4o-realtime-preview': 'audio', 'gemini-2.5-flash-preview-tts': 'audio',
    'dall-e-3': 'image', 'gpt-image-1': 'image', 'imagen-4.0-generate-001': 'image', 'gemini-2.5-flash-image': 'image', 'black-forest-labs/FLUX.1-dev': 'image',
    'text-embedding-3-large': 'embedding', 'BAAI/bge-large-en': 'embedding', 'omni-moderation-latest': 'other', 'sora-2': 'video', 'veo-3.0-generate-001': 'video' };
  const r = await (await api('/api/models', 'POST', { ids: Object.keys(want) })).json();
  assert.deepEqual(Object.fromEntries(r.models.map((x) => [x.id, x.kind])), want);
});

test('gambar: openai (b64 dan url), gemini imagen dan model gambar, anthropic ditolak', async () => {
  const img = async (b) => (await api('/api/image', 'POST', b)).json();
  assert.equal((await img({ provider: 'oa', model: 'dall-e', prompt: 'kucing' })).images[0].data, PNG);
  const u = (await img({ provider: 'oa', model: 'url-model', prompt: 'kucing' })).images[0];
  assert.equal(u.mime, 'image/png'); assert.equal(u.data, PNG);
  assert.equal((await img({ provider: 'ge', model: 'imagen-x', prompt: 'a' })).images[0].data, PNG);
  assert.equal((await img({ provider: 'ge', model: 'gem-image', prompt: 'a' })).images[0].data, PNG);
  assert.match((await img({ provider: 'an', model: 'x', prompt: 'a' })).error, /tidak mendukung/);
  // tanpa /images/generations (gaya OpenRouter): jatuh ke chat dengan modalities
  assert.equal((await img({ provider: 'oa', model: 'chat-image', prompt: 'a' })).images[0].data, PNG);
  assert.deepEqual(mock.log.findLast((r) => r.path === '/v1/chat/completions').json.modalities, ['image', 'text']);
});

test('suara: tts openai, tts gemini jadi WAV, stt openai (multipart) dan gemini', async () => {
  const t1 = await api('/api/tts', 'POST', { provider: 'oa', model: 'tts-1', text: 'halo' });
  assert.equal(t1.headers.get('content-type'), 'audio/mpeg');
  assert.equal(await t1.text(), 'ID3fake');
  const t2 = await api('/api/tts', 'POST', { provider: 'ge', model: 'tts', text: 'halo' });
  const wav = Buffer.from(await t2.arrayBuffer());
  assert.equal(wav.subarray(0, 4).toString(), 'RIFF');
  assert.equal(wav.readUInt32LE(24), 24000);
  assert.equal(wav.length, 144);
  const stt = async (p, model) => (await (await fetch(`${base}/api/stt?provider=${p}&model=${model}`, { method: 'POST', headers: { 'Content-Type': 'audio/wav' }, body: Buffer.from('RIFFxxxx') })).json()).text;
  assert.equal(await stt('oa', 'whisper-1'), 'halo dunia');
  const mp = mock.log.findLast((r) => r.path === '/v1/audio/transcriptions');
  assert.match(mp.headers['content-type'], /multipart\/form-data/);
  assert.match(mp.raw.toString('latin1'), /name="model"\r\n\r\nwhisper-1/);
  assert.match(mp.raw.toString('latin1'), /filename="audio\.wav"/);
  assert.equal(await stt('ge', 'gem'), 'halo gemini');
});

test('suara: audio TTS yang sama hanya dibuat sekali (cache)', async () => {
  const n = () => mock.log.filter((r) => r.path === '/v1/audio/speech').length, a = n();
  const go = (text) => api('/api/tts', 'POST', { provider: 'oa', model: 'tts-1', text });
  const r1 = await go('halo cache'), r2 = await go('halo cache');
  assert.equal(await r2.text(), await r1.text());
  assert.equal(r2.headers.get('content-type'), 'audio/mpeg');
  assert.equal(n(), a + 1);
  await go('teks lain'); assert.equal(n(), a + 2);
});

test('riwayat chat: simpan, daftar, cari isi, ambil, hapus, id berbahaya ditolak', async () => {
  const put = (id, title, content) => api('/api/chats/' + id, 'PUT', { title, updated: Date.now() + id.length, messages: [{ role: 'user', content }] });
  await put('c1', 'Resep nasi', 'cara masak rendang'); await put('c22', 'Kode', 'fungsi sorting');
  let l = await (await api('/api/chats')).json();
  assert.deepEqual(l.map((c) => c.id), ['c22', 'c1']);
  assert.deepEqual((await (await api('/api/chats?q=RENDANG')).json()).map((c) => c.id), ['c1']);
  assert.deepEqual((await (await api('/api/chats?q=kode')).json()).map((c) => c.id), ['c22']);
  assert.equal((await (await api('/api/chats/c1')).json()).messages[0].content, 'cara masak rendang');
  assert.equal((await api('/api/chats/tidak-ada')).status, 404);
  assert.equal((await api('/api/chats/..%2Fconfig', 'PUT', {})).status, 404);
  await api('/api/chats/c1', 'DELETE');
  assert.deepEqual((await (await api('/api/chats')).json()).map((c) => c.id), ['c22']);
  assert.ok(JSON.parse(fs.readFileSync(path.join(DATA, 'index.json'))).c22);
  await api('/api/chats', 'DELETE');
  assert.deepEqual(await (await api('/api/chats')).json(), []);
});

test('logo: daftar berkas logo hanya ekstensi gambar', async () => {
  const d = path.join(ROOT, 'logo'), f = path.join(d, 'zz-test.svg'), x = path.join(d, 'zz-test.txt');
  fs.writeFileSync(f, '<svg xmlns="http://www.w3.org/2000/svg"/>'); fs.writeFileSync(x, 'x');
  try {
    const l = await (await api('/api/logos')).json();
    assert.ok(l.includes('zz-test.svg')); assert.ok(!l.includes('zz-test.txt'));
    assert.equal(await raw({ path: '/logo/zz-test.svg' }), 200); assert.equal(await raw({ path: '/logo/..%2Fpackage.json' }), 404);
  } finally { fs.rmSync(f); fs.rmSync(x); }
});

test('beranda: /api/boot tetap sama selama server hidup (browser memakainya untuk membuka chat baru setelah server dijalankan ulang)', async () => {
  const a = await (await api('/api/boot')).json(), b = await (await api('/api/boot')).json();
  assert.ok(a.boot && a.boot === b.boot);
});
test('keamanan: Host/Origin asing ditolak, path traversal ditolak, file statis jalan', async () => {
  assert.equal(await raw({ path: '/api/config', headers: { Host: 'evil.com' } }), 403);
  assert.equal(await raw({ path: '/api/config', headers: { Origin: 'http://evil.com' } }), 403);
  assert.equal(await raw({ path: '/api/config' }), 200);
  assert.equal(await raw({ path: '/..%2Fpackage.json' }), 404);
  assert.equal(await raw({ path: '/%2e%2e/%2e%2e/etc/passwd' }), 404);
  assert.equal(await raw({ path: '/vendor/' }), 404);
});

test('scan model: kemampuan diverifikasi dari isi jawaban, bahan folder scan/ + tantangan acak, label harga dari bukti', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scan-')); await restart({ UNIVERSE_SCAN_DIR: dir });
  const sc = async (model, kind = 'text') => (await api('/api/scan', 'POST', { provider: 'oa', model, kind })).json();
  let r = await sc('scan-full'); // tanpa bahan: Vision dan Dokumen tetap diuji dengan tantangan acak; suara tidak bisa
  assert.deepEqual([r.ok, r.caps, r.free], [true, ['text', 'vision', 'file'], true]); assert.match(r.missing[0], /suara\.\* belum ada/); assert.equal(r.missing.length, 1);
  fs.writeFileSync(path.join(dir, 'gambar.png'), Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==', 'base64'));
  fs.writeFileSync(path.join(dir, 'suara.wav'), 'RIFFfake');
  fs.writeFileSync(path.join(dir, 'kunci.txt'), 'gambar = kucing\nsuara = halo ai | hello ai\n');
  mock.log.length = 0; r = await sc('scan-full'); assert.deepEqual(r.caps, ['text', 'vision', 'file', 'audio']); assert.equal(r.missing, undefined); // kunci gambar tidak cocok: tantangan yang menentukan
  assert.equal(mock.log.filter((x) => x.json?.model === 'scan-full').length, 5); // teks, gambar, angka, PDF, suara
  assert.ok(r.tests.some((t) => t.n === 'gambar.png' && t.r === 'no') && r.tests.some((t) => t.n === 'gambar angka acak' && t.r === 'yes'));
  fs.writeFileSync(path.join(dir, 'kunci.txt'), 'gambar = red square\nsuara = halo ai\n');
  mock.log.length = 0; await sc('scan-full'); assert.equal(mock.log.filter((x) => x.json?.model === 'scan-full').length, 4); // bahan pengguna lolos: tanpa tantangan
  assert.deepEqual((await sc('scan-think')).caps.slice(0, 2), ['text', 'think']);
  r = await sc('scan-text'); assert.deepEqual([r.caps, r.no], [['text'], ['vision', 'file', 'audio']]); // ditolak = tidak mampu
  r = await sc('scan-deaf'); assert.ok(r.no.includes('audio'));
  mock.log.length = 0; r = await sc('scan-busy'); assert.deepEqual([r.ok, r.free, r.caps], [true, true, ['text']]); // 429 ditunggu lalu diulang; kata "billing" bukan bukti berbayar
  assert.equal((await sc('scan-cost')).cost, 0);
  assert.deepEqual((await sc('scan-lim')).lim, { rpm: 14400, tpm: 6000, tpmLeft: 5900 }); // batas dari header provider
  assert.equal((await sc('scan-text')).lim, undefined);
  assert.deepEqual(await api('/api/models', 'POST', { id: 'oa' }).then((x) => x.json()).then((j) => j.models.find((m) => m.id === 'alpha')), { id: 'alpha', kind: 'text', free: true, ctx: 128000, out: 8192 });
  mock.log.length = 0;
  assert.deepEqual(await sc('scan-paid').then((x) => [x.ok, x.kind, x.free]), [false, 'paid', false]);
  assert.equal(mock.log.filter((x) => x.json?.model === 'scan-paid').length, 1); // gagal pada panggilan pertama: tidak diulang
  assert.deepEqual(await sc('scan-gone').then((x) => [x.ok, x.kind, x.free]), [false, 'gone', null]);
  assert.deepEqual(await sc('scan-terms').then((x) => [x.ok, x.kind, x.free]), [false, 'terms', null]); // perlu persetujuan, bukan berbayar
  assert.equal((await sc('scan-empty')).ok, false);
  assert.deepEqual(await sc('scan-guard').then((x) => [x.ok, x.kind]), [false, 'unsupported']); // bukan model chat
  mock.log.length = 0; assert.equal((await sc('scan-live')).kind, 'unsupported'); assert.equal(mock.log.filter((x) => x.json?.model === 'scan-live').length, 1); // tidak mencoba jalur lain
  assert.deepEqual(await sc('scan-filter').then((x) => [x.caps, x.unknown, x.no]), [['text'], ['vision', 'file', 'audio'], undefined]); // tersaring = belum pasti
  assert.deepEqual(await sc('scan-tts').then((x) => [x.ok, x.caps]), [true, ['tts']]); // bukan model chat: jalur lain dicoba
  assert.deepEqual(await sc('scan-stt').then((x) => [x.ok, x.caps]), [true, ['stt']]);
  assert.deepEqual(await sc('dall-e-3', 'image').then((x) => [x.ok, x.caps]), [true, ['image']]);
  assert.equal((await sc('scan-imgpaid', 'image')).kind, 'paid');
  assert.deepEqual(await sc('tts-1', 'tts').then((x) => [x.ok, x.caps]), [true, ['tts']]);
  assert.deepEqual(await sc('whisper-1', 'stt').then((x) => [x.ok, x.caps]), [true, ['stt']]);
  fs.rmSync(path.join(dir, 'suara.wav'));
  assert.equal((await sc('whisper-1', 'stt')).skipped, true); // tanpa suara.*: dilewati, bukan gagal
  assert.equal((await api('/api/scan', 'POST', { provider: 'oa', model: 'x', kind: 'video' })).ok, false);
  assert.equal((await api('/api/scan', 'POST', { provider: 'oa', model: '' })).ok, false);
  await restart();
});

test('berhenti: proses anak Incode (juga yang belum selesai) ikut mati saat Universe AI menerima SIGTERM', async () => {
  await setIncode({ perms: ALL('allow'), cwd: ws, models: [{ provider: 'oa', model: 'alpha' }] });
  await seed('ci-sg', 'sg');
  agentJob('sg', 'AGENT <tool name="run_command" timeout="60">sh -c "sleep 91 & wait"</tool>').then((r) => r.text()).catch(() => {});
  for (let i = 0; i < 30 && spawnSync('pgrep', ['-f', 'sleep 91']).status !== 0; i++) await new Promise((ok) => setTimeout(ok, 100));
  assert.equal(spawnSync('pgrep', ['-f', 'sleep 91']).status, 0); // prosesnya memang berjalan
  const code = new Promise((ok) => srv.once('exit', (c, s) => ok({ c, s }))); srv.kill('SIGTERM');
  assert.deepEqual(await code, { c: 0, s: null }); // keluar normal, bukan terbunuh sinyal
  for (let i = 0; i < 30 && spawnSync('pgrep', ['-f', 'sleep 91']).status === 0; i++) await new Promise((ok) => setTimeout(ok, 100));
  assert.equal(spawnSync('pgrep', ['-f', 'sleep 91']).status, 1);
  await boot();
});

test('pencarian chat: konten array (multimodal) ditemukan, lampiran tidak ikut tercari', async () => {
  await api('/api/chats/arr1', 'PUT', { id: 'arr1', title: 'Foto', messages: [{ role: 'user', content: [{ type: 'image_url', image_url: { url: 'data:image/png;base64,AAAA' } }, { type: 'text', text: 'Kucing Oranye di sofa' }] }] });
  const find = async (q) => (await (await api('/api/chats?q=' + encodeURIComponent(q))).json()).map((c) => c.id);
  assert.deepEqual(await find('kucing oranye'), ['arr1']);
  assert.deepEqual(await find('aaaa'), [], 'base64 bukan teks'); // lampiran tidak ikut tercari
  await api('/api/chats/arr1', 'DELETE');
});

test('scan di server: hasil per provider lewat endpoint kecil, config ditulis lengkap di akhir (bukan tiap model)', async () => {
  const c0 = await (await api('/api/config')).json(), before = JSON.stringify(c0);
  const c = JSON.parse(before); c.providers.find((p) => p.id === 'oa').models = [{ id: 'alpha' }, { id: 'beta' }, { id: 'gamma' }];
  assert.equal((await api('/api/config', 'PUT', c)).status, 200);
  assert.deepEqual(await (await api('/api/scan/results?provider=oa')).json(), {}); // belum ada hasil
  assert.deepEqual(await (await api('/api/scan/results?provider=tidak-ada')).json(), {});
  assert.equal((await api('/api/scan/start', 'POST', { provider: 'oa', models: ['alpha', 'beta', 'gamma'].map((id) => ({ id, kind: 'text' })) })).status, 200);
  let st; for (let i = 0; i < 100; i++) { st = await (await api('/api/scan/status')).json(); if (!st.running) break; await new Promise((r) => setTimeout(r, 100)); }
  assert.equal(st.running, false); assert.equal(st.done, 3);
  const res = await (await api('/api/scan/results?provider=oa')).json();
  assert.deepEqual(Object.keys(res).sort(), ['alpha', 'beta', 'gamma']); assert.ok(res.alpha.at > 0);
  const disk = JSON.parse(fs.readFileSync(path.join(DATA, 'config.json'))); // penulisan akhir sudah terjadi, jadi restart server tidak kehilangan hasil
  assert.deepEqual(disk.providers.find((p) => p.id === 'oa').models.map((m) => !!m.scan), [true, true, true]);
  c.providers.find((p) => p.id === 'oa').models = c0.providers.find((p) => p.id === 'oa').models || []; await api('/api/config', 'PUT', c); // kembalikan
});

test('developer: log kejadian, laporan respons, ekspor zip; kunci API tidak pernah bocor', async () => {
  const c = await (await api('/api/config')).json();
  const key = 'sk-RAHASIA-uji-1234567890abcdef';
  const c2 = JSON.parse(JSON.stringify(c)); c2.providers.find((p) => p.id === 'oa').apiKey = key; c2.settings.dev = { log: true, content: false };
  assert.equal((await api('/api/config', 'PUT', c2)).status, 200);
  assert.equal((await api('/api/dev/log', 'POST', { events: [{ k: 'click', t: 'tombol uji', note: 'bocor? ' + key }, { k: 'jserr', msg: 'boom' }] })).status, 200);
  await api('/api/chats/dv1', 'PUT', { id: 'dv1', title: 'laporan uji', messages: [{ id: 'u1', role: 'user', content: 'tolong perbaiki menu' }, { id: 'a1', role: 'assistant', content: 'jawaban dengan ' + key, ts: Date.now(), ms: 5, provider: 'oa', model: 'alpha', steps: [{ k: 'tool', name: 'edit_file', status: 'error', args: { path: 'a.css' }, out: 'Format salah' }] }] });
  const info = await (await api('/api/dev/info')).json();
  assert.equal(info.on, true); assert.ok(info.files.length >= 1 && info.total > 0);
  const rep = await api('/api/dev/report?chat=dv1&msg=a1&note=' + encodeURIComponent('menu masih salah'));
  assert.equal(rep.status, 200); assert.match(rep.headers.get('content-disposition'), /laporan-.*\.md/);
  const md = await rep.text();
  for (const s of ['# Laporan respons Universe AI', 'menu masih salah', 'tolong perbaiki menu', 'edit_file', 'Format salah', 'tombol uji']) assert.ok(md.includes(s), 'laporan tanpa: ' + s);
  assert.ok(!md.includes(key), 'kunci API bocor ke laporan');
  assert.equal((await api('/api/dev/report?chat=dv1&msg=tidak-ada')).status, 404);
  assert.equal((await api('/api/dev/report?chat=..%2Fx&msg=a1')).status, 400);
  await api('/api/models', 'POST', { id: 'oa' }); await api('/api/scan', 'POST', { provider: 'oa', model: 'scan-gone' }); await api('/api/tts', 'POST', { provider: 'oa', model: 'tts-1', text: 'catat ' + Date.now() });
  const z = Buffer.from(await (await api('/api/dev/export?chats=1')).arrayBuffer());
  assert.equal(z.slice(0, 2).toString(), 'PK');
  assert.ok(z.includes('scan.json'), 'hasil scan per model ikut diunduh');
  const dir = path.join(DATA, 'dev'); const all = fs.readdirSync(dir).map((f) => fs.readFileSync(path.join(dir, f), 'utf8')).join('');
  assert.ok(all.includes('"k":"http"') && all.includes('tombol uji') && !all.includes(key), 'log harus memuat kejadian dan tanpa kunci');
  for (const k of ['boot', 'out', 'scan', 'media', 'model']) assert.ok(all.includes(`"k":"${k}"`), 'log tanpa: ' + k);
  assert.match(all, /"body":"[^\n]*does not exist/); // badan galat provider utuh
  c2.settings.dev.log = false; await api('/api/config', 'PUT', c2); // dimatikan: tidak ada baris baru
  const n0 = fs.readdirSync(dir).map((f) => fs.statSync(path.join(dir, f)).size).reduce((a, b) => a + b, 0);
  await api('/api/dev/log', 'POST', { events: [{ k: 'click', t: 'harus tidak tercatat' }] }); await api('/api/chats');
  assert.equal(fs.readdirSync(dir).map((f) => fs.statSync(path.join(dir, f)).size).reduce((a, b) => a + b, 0), n0);
  assert.equal((await api('/api/dev/log', 'DELETE')).status, 200); assert.equal((await (await api('/api/dev/info')).json()).files.length, 0);
  await api('/api/chats/dv1', 'DELETE'); await api('/api/config', 'PUT', c); // kembalikan
});

const setQuota = async (rules) => { const c = await (await api('/api/config')).json(); c.providers.find((p) => p.id === 'oa').apiKey = 'sk-test'; /* tes developer sebelumnya meninggalkan key lain */ c.settings = { ...c.settings, quota: { rules, warnPct: 80 } }; assert.equal((await api('/api/config', 'PUT', c)).status, 200); };
const quotaOf = async (id) => (await (await api('/api/quota')).json()).providers.find((p) => p.id === id);

test('kuota: buku pemakaian dari panggilan nyata, aturan buatan pengguna, tanpa angka karangan', async () => {
  const q0 = await quotaOf('oa');
  assert.deepEqual(q0.meters, []); // tanpa aturan dan tanpa header: tidak ada meter karangan
  assert.equal(q0.canBalance, false);
  await setQuota([{ id: 'r1', provider: 'oa', scope: 'provider', unit: 'token', limit: 1000, period: '7d' }, { id: 'r2', provider: 'oa', scope: 'model', model: 'qled', unit: 'request', limit: 4, period: 'hour' }, { id: 'rx', provider: 'oa', unit: 'token', limit: 0, period: 'day' }]);
  const b = (await quotaOf('oa')).meters.find((m) => m.rule === 'r1').used;
  await chat('oa', 'qled', 'hai'); // mock melaporkan usage 7 masuk + 2 keluar
  const q = await quotaOf('oa');
  assert.equal(q.meters.length, 2, 'aturan dengan batas 0 harus diabaikan');
  const r1 = q.meters.find((m) => m.rule === 'r1'), r2 = q.meters.find((m) => m.rule === 'r2');
  assert.equal(r1.used - b, 9); assert.equal(r1.limit, 1000); assert.equal(r1.rolling, true);
  assert.equal(r2.used, 1); assert.equal(r2.left, 3); assert.equal(r2.model, 'qled');
  assert.ok(q.usage.today.in >= 7 && q.models.some((m) => m.model === 'qled'));
  assert.equal(q.live, undefined, 'mock tanpa header x-ratelimit: data live tidak boleh dikarang');
  const f = path.join(DATA, 'usage.jsonl');
  assert.ok(fs.readFileSync(f, 'utf8').split('\n').some((l) => l.includes('"m":"qled"') && l.includes('"i":7')), 'baris buku pemakaian');
  assert.equal(fs.statSync(f).mode & 0o077, 0, 'buku pemakaian hanya milik pemilik');
  assert.equal((await api('/api/quota/refresh', 'POST', { provider: 'tidak-ada' })).status, 400);
  await setQuota([]);
});

test('kuota: penjaga Incode pindah ke cadangan sebelum kuota habis, dan memakai lagi bila batas dinaikkan', async () => {
  await chat('oa', 'qguard', 'hai'); // 9 token tercatat untuk model ini
  await setQuota([{ id: 'g1', provider: 'oa', scope: 'model', model: 'qguard', unit: 'token', limit: 10, period: 'day' }]);
  const models = [{ provider: 'oa', model: 'qguard' }, { provider: 'oa', model: 'gpt-4o-mini' }];
  await setIncode({ perms: ALL('allow'), cwd: ws, models });
  await seed('ci-q1', 'q1');
  const ev = await allEv(await agentJob('q1', 'AGENT selesai tanpa alat'));
  const sw = ev.filter((e) => e.t === 'switch');
  assert.equal(sw.length, 1);
  assert.deepEqual([sw[0].v.from, sw[0].v.to], ['qguard', 'gpt-4o-mini']);
  assert.match(sw[0].v.reason, /^kuota terpakai 90% \(batas 10 token per hari\)$/);
  assert.equal(ev.find((e) => e.t === 'text').v, 'selesai tanpa alat');
  assert.ok(!mock.log.some((r) => r.path === '/v1/chat/completions' && r.json?.model === 'qguard' && JSON.stringify(r.json.messages).includes('AGENT')), 'model yang hampir habis tidak boleh dipanggil lagi');
  // batas dinaikkan: model dicoret karena kuota dipakai lagi tanpa menunggu jeda
  await setQuota([{ id: 'g1', provider: 'oa', scope: 'model', model: 'qguard', unit: 'token', limit: 1000000, period: 'day' }]);
  await seed('ci-q2', 'q2');
  const ev2 = await allEv(await agentJob('q2', 'AGENT selesai tanpa alat'));
  assert.equal(ev2.filter((e) => e.t === 'switch').length, 0);
  assert.equal(ev2.find((e) => e.t === 'use').v.model, 'qguard');
  // penjaga dimatikan: tidak pernah pindah karena kuota
  await chat('oa', 'qoff', 'hai');
  await setQuota([{ id: 'g2', provider: 'oa', scope: 'model', model: 'qoff', unit: 'token', limit: 10, period: 'day' }]);
  await setIncode({ perms: ALL('allow'), cwd: ws, quotaGuard: false, models: [{ provider: 'oa', model: 'qoff' }, { provider: 'oa', model: 'gpt-4o-mini' }] });
  await seed('ci-q3', 'q3');
  const ev3 = await allEv(await agentJob('q3', 'AGENT selesai tanpa alat'));
  assert.equal(ev3.filter((e) => e.t === 'switch').length, 0);
  assert.equal(ev3.find((e) => e.t === 'use').v.model, 'qoff');
  await setQuota([]);
});

// ---------- file manajer & model lokal (llama-server dan pkg tiruan) ----------
const FAKE_LLAMA = `#!/usr/bin/env node
const http = require('http'), port = +process.argv[process.argv.indexOf('--port') + 1];
http.createServer((q, s) => {
  if (q.url === '/health') return s.end('ok');
  let b = ''; q.on('data', (d) => (b += d)); q.on('end', () => {
    if (q.headers.authorization !== 'Bearer ' + process.env.LLAMA_API_KEY) { s.writeHead(401); return s.end('no key'); }
    const j = JSON.parse(b), text = JSON.stringify({ t: j.temperature, sys: j.messages.find((m) => m.role === 'system')?.content, args: process.argv.slice(2, 6), usage: j.stream_options?.include_usage });
    s.writeHead(200, { 'Content-Type': 'text/event-stream' });
    s.end('data: ' + JSON.stringify({ choices: [{ delta: { content: text } }] }) + '\\n\\ndata: [DONE]\\n\\n');
  });
}).listen(port, '127.0.0.1');
`;
const tinyGGUF = () => {
  const parts = [], u32 = (n) => { const b = Buffer.alloc(4); b.writeUInt32LE(n); parts.push(b); }, u64 = (n) => { u32(n); u32(0); };
  const str = (s) => { u64(Buffer.byteLength(s)); parts.push(Buffer.from(s)); };
  parts.push(Buffer.from('GGUF')); u32(3); u64(0); u64(2);
  str('general.architecture'); u32(8); str('gemma3');
  str('gemma3.context_length'); u32(4); u32(2048);
  return Buffer.concat(parts);
};

test('file manajer + model lokal: unduh runtime, tambah GGUF dengan mv, chat, keluarkan', async () => {
  const tmp = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'universe-home-'))), bin = path.join(tmp, 'bin'), home = path.join(tmp, 'home');
  fs.mkdirSync(bin); fs.mkdirSync(home);
  fs.writeFileSync(path.join(bin, 'llama.js'), FAKE_LLAMA);
  fs.writeFileSync(path.join(bin, 'pkg'), '#!/bin/sh\necho "pkg $*"\n[ "$3" = chromium ] && { echo "#!/bin/sh" > "$(dirname "$0")/chromium"; chmod +x "$(dirname "$0")/chromium"; }\n[ "$3" = llama-cpp ] || exit 0\ncp "$(dirname "$0")/llama.js" "$(dirname "$0")/llama-server" && chmod +x "$(dirname "$0")/llama-server"\n', { mode: 0o755 });
  const src = path.join(home, 'Gemma Kecil.gguf'), q = encodeURIComponent;
  fs.writeFileSync(src, tinyGGUF());
  fs.writeFileSync(path.join(home, 'a.html'), '<script>alert(1)</script>');
  await restart({ HOME: home, PATH: bin + ':' + process.env.PATH });
  try {
    const ok = async (p, body) => { const r = await api(p, body ? 'POST' : 'GET', body); const j = await r.json(); assert.equal(r.status, 200, p + ' ' + JSON.stringify(j)); return j; };

    // file manajer
    const ls = await ok('/api/files');
    assert.deepEqual(ls.items.map((i) => i.name), ['a.html', 'Gemma Kecil.gguf']);
    const pv = await api('/api/files/raw?path=' + q(path.join(home, 'a.html')));
    assert.match(pv.headers.get('content-type'), /^text\/plain/);
    assert.match(pv.headers.get('content-security-policy'), /sandbox/);
    await pv.text();
    assert.equal(await raw({ path: '/api/files', headers: { 'sec-fetch-site': 'cross-site' } }), 403);
    assert.equal((await api('/api/files/raw?path=' + q(path.join(DATA, 'config.json')))).status, 400, 'config.json tidak boleh dibaca');
    assert.equal((await api('/api/files/op', 'POST', { op: 'move', src: DATA, dst: home })).status, 400);
    await ok('/api/files/op', { op: 'mkdir', dst: home, name: 'arsip' });
    await ok('/api/files/op', { op: 'copy', src: path.join(home, 'a.html'), dst: path.join(home, 'arsip') });
    assert.equal((await api('/api/files/op', 'POST', { op: 'copy', src: path.join(home, 'a.html'), dst: path.join(home, 'arsip') })).status, 400, 'tidak menimpa');

    // unduh runtime
    assert.equal((await ok('/api/local')).installed, false);
    await ok('/api/local/install', {});
    let st;
    for (let i = 0; i < 50 && !(st = await ok('/api/local')).installed; i++) await new Promise((r) => setTimeout(r, 100));
    assert.equal(st.installed, true);
    assert.equal(st.install.log, undefined); // keluaran perintah tidak dikirim ke GUI

    // pemilih model: hanya folder dan .gguf; pencarian sampai subfolder
    const only = await ok('/api/files?ext=gguf');
    assert.deepEqual(only.items.map((i) => i.name), ['arsip', 'Gemma Kecil.gguf']);
    fs.writeFileSync(path.join(home, 'arsip', 'dalam.gguf'), tinyGGUF());
    fs.symlinkSync(DATA, path.join(home, 'arsip', 'ke-data'));
    const found = await ok('/api/files?ext=gguf&q=A');
    assert.deepEqual(found.items.map((i) => i.rel).sort(), ['Gemma Kecil.gguf', 'arsip/dalam.gguf']);

    // browser headless: paket tetap, nama lain ditolak
    assert.equal((await api('/api/local/install', 'POST', { what: 'rm -rf' })).status, 400);
    await ok('/api/local/install', { what: 'browser' });
    let br;
    for (let i = 0; i < 50 && (br = (await ok('/api/local')).install).running; i++) await new Promise((r) => setTimeout(r, 100));
    assert.equal(br.err, '');
    assert.equal(br.log, undefined);
    assert.equal((await ok('/api/browser')).path, path.join(bin, 'chromium'));

    // tambah model: dipindah, bukan disalin
    const info = await ok('/api/local/check', { path: src });
    assert.deepEqual([info.arch, info.ctx, info.verdict], ['gemma3', 2048, 'sanggup']);
    const add = await ok('/api/local/add', { path: src });
    assert.equal(add.model.id, 'gemma-kecil');
    assert.equal(fs.existsSync(src), false);
    assert.ok(fs.existsSync(path.join(DATA, 'models', 'gemma-kecil.gguf')));
    const cfg = await ok('/api/config');
    assert.ok(cfg.providers.some((p) => p.id === 'local' && p.models[0].id === 'gemma-kecil'));
    assert.equal((await api('/api/config', 'PUT', cfg)).status, 200);
    assert.ok(!JSON.parse(fs.readFileSync(path.join(DATA, 'config.json'))).providers.some((p) => p.id === 'local'), 'provider local tidak disimpan ke config');

    // chat memakai pengaturan per model
    await ok('/api/local/settings', { id: 'gemma-kecil', temp: '0,3', system: 'jawab pendek', ctx: '1024' });
    assert.equal((await api('/api/local/settings', 'POST', { id: 'gemma-kecil', temp: 9 })).status, 400);
    const ev = await chat('local', 'gemma-kecil', 'hai');
    const got = JSON.parse(ev.find((e) => e.t === 'text').v);
    assert.equal(got.t, 0.3);
    assert.equal(got.usage, true, 'token pemakaian model lokal diminta');
    assert.match(got.sys, /jawab pendek/);
    assert.deepEqual(got.args.slice(2), ['-a', 'gemma-kecil']);
    assert.equal((await ok('/api/local')).active, 'gemma-kecil');
    assert.equal((await ok('/api/local')).busy, false, 'tanda sedang dipakai harus dilepas');
    assert.equal((await ok('/api/local/stop', {})).active, '');
    assert.equal((await ok('/api/local/load', { id: 'gemma-kecil' })).active, 'gemma-kecil');

    // keluarkan: file kembali ke asal
    const rm = await ok('/api/local/remove', { id: 'gemma-kecil' });
    assert.equal(rm.movedTo, src);
    assert.ok(fs.existsSync(src));
    assert.equal(rm.provider, null);
  } finally {
    await restart();
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('skrip UI tidak bentrok nama antar file (dimuat berbagi satu lingkup global)', () => {
  const src = [...fs.readFileSync(path.join(ROOT, 'public/index.html'), 'utf8').matchAll(/<script src="(assets\/js\/[^"]+)"/g)];
  assert.ok(src.length >= 5);
  new (require('node:vm').Script)(src.map((m) => fs.readFileSync(path.join(ROOT, 'public', m[1]), 'utf8')).join('\n;\n'));
});

test('obrolan suara: deteksi bicara, potongan kalimat, dan WAV', () => {
  const { makeVad, nextChunk, wavOf } = require('../public/assets/js/voice.js');
  const vad = makeVad(), run = (rms, n) => Array.from({ length: n }, () => vad(rms, 128)).filter(Boolean);
  assert.deepEqual(run(0.03, 80), [], 'bising tetap bukan bicara');
  assert.deepEqual(run(0.2, 1), [], 'satu letupan diabaikan');
  assert.deepEqual(run(0.2, 5), ['start']);
  assert.deepEqual(run(0.002, 7), [], 'jeda pendek belum selesai');
  assert.deepEqual(run(0.002, 3), ['end']);
  assert.deepEqual(run(0.2, 2), ['start'], 'siap untuk ucapan berikutnya');
  assert.equal(nextChunk('Halo. Apa ka', 0, false, 1), 5);
  assert.equal(nextChunk('Halo. Apa ka', 5, false, 1), 5, 'kalimat belum selesai ditunggu');
  assert.equal(nextChunk('Ya. Tentu saja bisa. Lalu', 0, false, 10), 20, 'kalimat pendek digabung');
  assert.equal(nextChunk('```js\nx = 1.\n', 0, false, 1), 0, 'blok kode belum ditutup');
  assert.equal(nextChunk('Halo. Apa ka', 5, true, 160), 12);
  const w = Buffer.from(wavOf([new Float32Array([0, 1]), new Float32Array([-1])]));
  assert.equal(w.length, 50);
  assert.equal(w.toString('ascii', 0, 4), 'RIFF');
  assert.equal(w.readInt16LE(46), 32767);
});

test('pemilih model: tiap keperluan hanya menampilkan model yang mampu', () => {
  const dir = path.join(__dirname, '../public/assets/js/app'); // berurutan sesuai nama, sama dengan index.html
  const src = fs.readdirSync(dir).sort().map((f) => fs.readFileSync(path.join(dir, f), 'utf8')).join('');
  const lines = ['localOK', 'KINDS', 'kindOf', 'gone', 'chatOk', 'has', 'canSee', 'sttLike', 'visionLike'].map((n) => src.match(new RegExp(`^const ${n} = .*$`, 'm'))[0]);
  const rules = src.slice(src.indexOf('const TRUSTED'), src.indexOf('function mediaPick'));
  const list = new Function(`${lines.join('\n')}\n${rules}\nreturn pickList;`)();
  const sc = (...caps) => ({ ok: true, caps }), ids = (what, type, models) => list(what, { type, models }, what)[0].map((m) => m.id);
  const gem = [{ id: 'gemini-x-transcribe', kind: 'audio', scan: sc('stt') }, { id: 'gemini-flash', kind: 'text', scan: sc('text', 'think', 'audio') }, { id: 'gemini-lite', kind: 'text', scan: sc('text') },
    { id: 'gemini-tts', kind: 'audio', scan: sc('tts') }, { id: 'gemini-live', kind: 'text', scan: { ok: false, kind: 'unsupported' } }];
  assert.deepEqual(ids('stt', 'gemini', gem), ['gemini-x-transcribe']);
  assert.deepEqual(ids('stt', 'gemini', gem.slice(1)), ['gemini-flash']); // tanpa model khusus: yang mendengar audio
  assert.deepEqual(ids('tts', 'gemini', gem), ['gemini-tts']);
  assert.deepEqual(ids('text', 'gemini', gem), ['gemini-flash', 'gemini-lite']);
  assert.deepEqual(ids('code', 'gemini', gem), ['gemini-flash']); // Incode: hanya yang berpikir
  assert.deepEqual(ids('code', 'openai', [{ id: 'baru', kind: 'text' }]), ['baru']); // belum discan: tetap bisa dipilih
});

// paling akhir: menyetel ulang server terpisah
test('reset pabrik: semua data hilang, server hidup lagi di port yang sama, folder di luar ~/project utuh', async () => {
  await stop();
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'universe-reset-')), data = path.join(home, 'data');
  const inside = path.join(home, 'project', 'demo'), outside = path.join(home, 'punyaku'), lain = path.join(data, 'catatan-saya.txt');
  for (const d of [inside, outside, path.join(data, 'models')]) fs.mkdirSync(d, { recursive: true });
  fs.writeFileSync(path.join(data, 'models', 'm.gguf'), 'x'); fs.writeFileSync(lain, 'bukan milik Universe AI');
  // pkg/apt tiruan: hanya paket unduhan Universe AI yang boleh dicopot, dan tidak bila ikut menyeret Go
  const bin = path.join(home, 'bin'), calls = path.join(home, 'apt.log'); fs.mkdirSync(bin);
  const fake = (n, body) => fs.writeFileSync(path.join(bin, n), '#!/bin/sh\n' + body, { mode: 0o755 });
  fake('pkg', 'exit 0\n');
  fake('dpkg-query', `printf 'llama-cpp\\tii \\t\\t\\t\\t\\nchromium\\tii \\t\\t\\t\\t\\ngolang\\tii \\t\\t\\t\\t\\nbash\\tii \\t\\t\\t\\t\\n'\n`);
  fake('apt-get', `[ "$1" = -s ] && { echo "Remv $4"; [ "$4" = chromium ] && echo "Remv golang"; exit 0; }\necho "$@" >> ${calls}\n`);
  await boot({ DATA_DIR: data, HOME: home, PATH: bin + ':' + process.env.PATH });
  await api('/api/config', 'PUT', { providers: [{ id: 'oa', type: 'openai', baseUrl: mock.base + '/v1', apiKey: 'sk-RAHASIA' }] });
  fs.writeFileSync(path.join(data, 'projects.json'), JSON.stringify([{ id: 'p1', name: 'demo', path: inside }, { id: 'p2', name: 'punyaku', path: outside }, { id: 'p3', name: 'root', path: home }]));
  assert.deepEqual(await (await api('/api/reset')).json(), { packages: ['llama-cpp'], projects: [inside] });
  assert.equal((await api('/api/reset', 'POST', { confirm: 'ya' })).status, 500);
  assert.ok(fs.existsSync(path.join(data, 'config.json')));
  const oldPort = port;
  assert.equal((await api('/api/reset', 'POST', { confirm: 'RESET', projects: true, packages: true })).status, 200);
  assert.equal(fs.readFileSync(calls, 'utf8'), 'remove -y -- llama-cpp\nclean\n');
  let c;
  for (let i = 0; i < 60 && !c; i++) {
    await new Promise((ok) => setTimeout(ok, 200));
    try { const r = await api('/api/config'); if (r.ok && !fs.existsSync(path.join(data, '.reset'))) { const j = await r.json(); if (!j.providers.length) c = j; } } catch {}
  }
  assert.ok(c, 'server harus hidup lagi tanpa provider');
  assert.equal(port, oldPort);
  for (const gone of [inside, path.join(data, 'models'), path.join(data, 'projects.json')]) assert.ok(!fs.existsSync(gone), gone + ' masih ada');
  assert.ok(fs.existsSync(outside) && fs.existsSync(lain), 'berkas di luar milik Universe AI tidak boleh terhapus');
  assert.ok(!spawnSync('grep', ['-r', 'sk-RAHASIA', data]).stdout.length, 'API key masih tersimpan');
  await stop(); fs.rmSync(home, { recursive: true, force: true });
});

test('pulihkan data: cadangan diunggah, server memulai ulang dengan isi cadangan, program unduhan tidak disentuh', async () => {
  await stop();
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'universe-pulih-')), data = path.join(home, 'data');
  await boot({ DATA_DIR: data, HOME: home });
  const setName = (name) => api('/api/config', 'PUT', { providers: [{ id: 'oa', name, type: 'openai', baseUrl: mock.base + '/v1', apiKey: 'sk-PULIH' }] });
  const names = async () => (await (await api('/api/config')).json()).providers.map((p) => p.name);
  const send = (body, headers = { 'Content-Type': 'application/zip' }) => fetch(base + '/api/restore', { method: 'POST', headers, body });
  fs.mkdirSync(path.join(data, 'runtime'), { recursive: true }); fs.writeFileSync(path.join(data, 'runtime', 'alat'), 'tetap');
  await setName('lama');
  const zip = Buffer.from(await (await fetch(base + '/api/backup')).arrayBuffer());
  await setName('baru');
  assert.equal((await send(zip, { 'Content-Type': 'application/zip', Origin: 'http://jahat.example' })).status, 403);
  assert.equal((await send(zip, { 'Content-Type': 'text/plain' })).status, 403);
  assert.equal((await send(Buffer.from('bukan zip'))).status, 500);
  assert.deepEqual(await names(), ['baru']);
  const oldPort = port, r = await send(zip);
  assert.equal(r.status, 200);
  let got;
  for (let i = 0; i < 60 && got !== 'lama'; i++) {
    await new Promise((ok) => setTimeout(ok, 200));
    try { got = (await names())[0]; } catch {}
  }
  assert.equal(got, 'lama');
  assert.equal(port, oldPort);
  assert.equal(fs.readFileSync(path.join(data, 'runtime', 'alat'), 'utf8'), 'tetap');
  assert.match(fs.readFileSync(path.join(data, '.sebelum-pulih', 'config.json'), 'utf8'), /baru/);
  await stop(); fs.rmSync(home, { recursive: true, force: true });
});
