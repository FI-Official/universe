'use strict';
// Provider tiruan (OpenAI, Anthropic, Gemini) untuk pengujian. Bukan bagian dari aplikasi.
const http = require('node:http');
function pngIdat(b) { const o = []; for (let i = 8; i < b.length;) { const n = b.readUInt32BE(i); if (b.toString('latin1', i + 4, i + 8) === 'IDAT') o.push(b.subarray(i + 8, i + 8 + n)); i += 12 + n; } return o; }
const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg==';
// Balasan Markdown lengkap + payload XSS untuk menguji renderer.
const MD = `<think>Saya **berpikir** dulu.</think>
# Judul

Teks **tebal**, *miring*, \`kode\` dan [tautan](https://example.com).

- satu
- [x] selesai

| Nama | Nilai |
|:--|--:|
| a | 1<br>2 |

\`\`\`python
def f(x):
    # komentar
    return "hi" + 1
\`\`\`

<img src=x onerror="window.__xss=1">

<script>window.__xss=2</script>

[jahat](javascript:window.__xss=3)

![jauh](https://evil.example/x.png)
`;

// Membaca angka dari PNG tantangan Scan (abu-abu 8 bit, font 5x7 berskala 14, tepi 40).
const FONT = [[14, 17, 19, 21, 25, 17, 14], [4, 12, 4, 4, 4, 4, 14], [14, 17, 1, 2, 4, 8, 31], [31, 2, 4, 2, 1, 17, 14], [2, 6, 10, 18, 31, 2, 2], [31, 16, 30, 1, 1, 17, 14], [6, 8, 16, 30, 17, 17, 14], [31, 1, 2, 4, 8, 8, 8], [14, 17, 17, 14, 17, 17, 14], [14, 17, 17, 15, 1, 2, 12]];
function readDigits(url) {
  const b = Buffer.from(url.split(',')[1], 'base64');
  if (b.length < 33 || b.readUInt32BE(16) < 100 || b[25] !== 0) return '';
  const w = b.readUInt32BE(16), h = b.readUInt32BE(20), idat = [];
  for (let i = 8; i < b.length; i += 12 + b.readUInt32BE(i)) if (b.toString('latin1', i + 4, i + 8) === 'IDAT') idat.push(b.subarray(i + 8, i + 8 + b.readUInt32BE(i)));
  const raw = require('zlib').inflateSync(Buffer.concat(idat)), px = Buffer.alloc(w * h);
  for (let y = 0; y < h; y++) {
    const f = raw[y * (w + 1)];
    for (let x = 0; x < w; x++) {
      const a = x ? px[y * w + x - 1] : 0, up = y ? px[(y - 1) * w + x] : 0, c = x && y ? px[(y - 1) * w + x - 1] : 0, pp = a + up - c;
      const [da, du, dc] = [a, up, c].map((v) => Math.abs(pp - v));
      px[y * w + x] = raw[y * (w + 1) + 1 + x] + [0, a, up, (a + up) >> 1, da <= du && da <= dc ? a : du <= dc ? up : c][f];
    }
  }
  let out = '';
  for (let n = 0; n < (w - 80 + 14) / 84; n++) out += FONT.findIndex((g) => g.every((row, y) => [0, 1, 2, 3, 4].every((x) => (px[(47 + y * 14) * w + 47 + (n * 6 + x) * 14] === 0) === !!(row & (16 >> x)))));
  return out;
}

function startMock() {
  const log = []; let flaky = 0;
  const srv = http.createServer(async (req, res) => {
    const chunks = [];
    for await (const c of req) chunks.push(c);
    const raw = Buffer.concat(chunks), u = new URL(req.url, 'http://x');
    const rec = { method: req.method, path: u.pathname, search: u.search, headers: req.headers, raw, closed: false };
    try { rec.json = JSON.parse(raw); } catch {}
    log.push(rec);
    res.on('close', () => { rec.closed = true; });
    if (rec.json?.model === 'low') { res.setHeader('x-ratelimit-limit-tokens', '6000'); res.setHeader('x-ratelimit-remaining-tokens', '100'); } // sisa token hampir habis
    if (rec.json?.model === 'scan-lim') { res.setHeader('x-ratelimit-limit-tokens', '6000'); res.setHeader('x-ratelimit-remaining-tokens', '5900'); res.setHeader('x-ratelimit-limit-requests', '14400'); }
    const json = (o, code = 200) => { res.writeHead(code, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(o)); };
    const sse = (events, slow) => {
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.write(': ping\n\n');
      for (const e of events) res.write(`data: ${typeof e === 'string' ? e : JSON.stringify(e)}\n\n`);
      if (slow) { const t = setInterval(() => res.write('data: {"choices":[{"delta":{"content":"."}}]}\n\n'), 30); res.on('close', () => clearInterval(t)); }
      else res.end();
    };
    const last = JSON.stringify(rec.json?.messages?.at(-1) || rec.json?.contents?.at(-1) || '');
    const p = u.pathname;

    // ---- OpenAI-compatible ----
    if (p === '/v1/models') return req.headers.authorization === 'Bearer sk-test' ? json({ data: ['zeta', 'alpha', 'dall-e-3', 'tts-1', 'whisper-1', 'text-embedding-3-small'].map((id) => ({ id, ...(id === 'alpha' && { context_window: 128000, max_completion_tokens: 8192 }) })) }) : json({ error: { message: 'bad key' } }, 401);
    // Bentuk respons OpenRouter (harga per token sebagai string + modalitas keluaran) dan Together (array + type).
    if (p === '/or/v1/models') {
      const m = (id, pricing, out = ['text']) => ({ id, pricing, architecture: { output_modalities: out, input_modalities: ['text', 'image'] }, supported_parameters: ['reasoning'] });
      return json({ data: [m('v/free-chat:free', { prompt: '0', completion: '0', image: '0', request: '0' }), m('v/paid-chat', { prompt: '0.000001', completion: '0.000002' }),
        m('v/img', { prompt: '0.0000003', completion: '0.0000025', image: '0.04' }, ['image', 'text']), m('openrouter/auto', { prompt: '-1', completion: '-1' }),
        m('v/zero-but-image-fee', { prompt: '0', completion: '0', image: '0.01' }, ['image'])] });
    }
    if (p === '/tg/v1/models') return json([{ id: 'meta/Llama-Turbo-Free', type: 'chat', pricing: { input: 0, output: 0 } }, { id: 'bfl/FLUX.1-schnell', type: 'image', pricing: { input: 0, output: 0 } }, { id: 'x/embedder', type: 'embedding' }]);
    if (p === '/v1/chat/completions') {
      if (req.headers.authorization !== 'Bearer sk-test') return json({ error: { message: 'bad key' } }, 401);
      if (last.includes('FAIL') && !String(rec.json.model).startsWith('scan-')) return json({ error: { message: 'boom' } }, 500);
      if (rec.json.model === 'qmodel') return json({ error: { message: 'You exceeded your current quota' } }, 429); // kuota habis: Incode harus pindah model
      const md = rec.json.model, lc = String(rec.json.messages?.at(-1)?.content ?? '');
      if (md.startsWith('scan-')) { // model uji Scan: full (semua bisa), think, text (teks saja), paid/gone/terms/empty (gagal), busy (429 sekali), deaf (suara diterima tapi tak didengar), tts/stt (bukan model chat)
        const parts = [].concat(rec.json.messages.at(-1).content), reply = (t, extra = {}, usage = {}) => json({ choices: [{ message: { content: t, ...extra } }], usage: { prompt_tokens: 1, completion_tokens: 1, ...usage } });
        if (md === 'scan-paid') return json({ error: { message: 'Insufficient credits' } }, 402);
        if (md === 'scan-gone') return json({ error: { message: 'The model `scan-gone` does not exist' } }, 404);
        if (md === 'scan-terms') return json({ error: { message: 'The model requires terms acceptance. Please accept the terms.' } }, 400);
        if (md === 'scan-tts' || md === 'scan-stt') return json({ error: { message: 'The model does not support chat completions' } }, 400);
        if (md === 'scan-empty') return reply('');
        if (md === 'scan-guard') return reply('0.00021'); // pengklasifikasi: menjawab skor
        if (md === 'scan-live') return json({ error: { message: 'This model only supports real-time bidirectional streaming via WebSocket (bidiGenerateContent).' } }, 400);
        if (md === 'scan-busy' && log.filter((x) => x.json?.model === md).length === 1) return json({ error: { message: 'Rate limit reached. Please try again in 100ms. Upgrade to Dev Tier at https://x/settings/billing' } }, 429);
        const img = parts.find((x) => x.type === 'image_url'), doc = parts.find((x) => x.type === 'file'), au = parts.find((x) => x.type === 'input_audio');
        if (img || doc || au) {
          if (md === 'scan-text' || md === 'scan-busy') return json({ error: { message: 'input type is not supported' } }, 400);
          if (md === 'scan-filter') return json({ error: { message: 'input rejected by content safety screening' } }, 422);
          if (au) return reply(md === 'scan-deaf' ? 'I cannot hear audio.' : 'Halo AI.');
          if (img) return reply(readDigits(img.image_url.url) || 'A red square');
          return reply(String(Buffer.from(doc.file.file_data.split(',')[1], 'base64').toString('latin1').match(/KODE (\d+)/)?.[1] ?? '?'));
        }
        return md === 'scan-think' ? reply('391', { reasoning_content: 'hmm' }) : reply('391', {}, md === 'scan-cost' ? { cost: 0 } : {});
      }
      if (md === 'deep') return void setTimeout(() => sse([{ choices: [{ delta: { content: 'Selesai berpikir.' } }] }, '[DONE]']), 3500); // berpikir diam-diam lalu jawaban tiba-tiba
      if (md === 'deep-vis') { res.writeHead(200, { 'Content-Type': 'text/event-stream' }); res.write('data: {"choices":[{"delta":{"reasoning_content":"Menimbang opsi A dan B. "}}]}\n\n'); return void setTimeout(() => { res.write('data: {"choices":[{"delta":{"content":"Jawaban akhir."}}]}\n\ndata: [DONE]\n\n'); res.end(); }, 3000); }
      if (md === 'badreq') return json({ error: { message: 'Invalid parameter: foo' } }, 400);
      if (md === 'nosys' && rec.json.messages[0].role === 'system') return json({ error: { message: 'Developer instruction is not enabled for this model' } }, 400);
      if (md === 'empty') return sse(['[DONE]']);
      if (md === 'promise') return sse([{ choices: [{ delta: { content: 'Saya akan melihat isi direktori proyek terlebih dahulu.' } }] }, '[DONE]']); // hanya janji, tanpa blok alat
      if (md === 'planfix') return sse([{ choices: [{ delta: { content: lc.includes('neither questions') ? 'Paham.\n<choices><q text="Gaya apa?"><o rec="1">Gelap minimal</o><o>Terang</o></q></choices>' : 'Baca dulu file lalu saya tulis ulang.' } }] }, '[DONE]']); // mode rencana: awalnya tanpa pilihan, benar setelah diminta
      if (md === 'promise2') return sse([{ choices: [{ delta: { content: lc.includes('<tool_result name="list_dir"') ? 'Baca dulu file itu, lalu saya tulis ulang.' : lc.includes('<tool_result') ? 'Selesai.' : lc.includes('Jangan hanya') ? '<tool name="write_file" path="p2.txt">ok</tool>' : '<tool name="list_dir" path="." />' } }] }, '[DONE]']); // janji setelah alat jalan, lalu menurut
      if (md === 'emptyr') return sse([{ choices: [{ delta: { content: '' } }] }, '[DONE]']); // jawaban kosong
      if (md === 'eye') return json({ choices: [{ message: { content: 'EYE_SAW logo biru' } }] }); // model Vision
      if (md === 'fmtr') return json({ choices: [{ message: { content: '**Hasil rapi** ' + (lc.includes('rp14.txt') ? 'rp14.txt diubah' : '') } }] }); // model Pemformat
      if (md === 'streamerr') return sse([{ error: { message: 'Provider returned error' } }]);
      if (md === 'hang') { res.writeHead(200, { 'Content-Type': 'text/event-stream' }); res.write(': ping\n\n'); return; } // tidak pernah mengirim data
      if (md === 'onlythink') { res.writeHead(200, { 'Content-Type': 'text/event-stream' }); const iv = setInterval(() => res.write('data: {"choices":[{"delta":{"reasoning_content":"hmm "}}]}\n\n'), 100); res.on('close', () => clearInterval(iv)); return; } // berpikir terus tanpa pernah menjawab
      if (md === 'flaky' && (flaky++ < 1)) return json({ error: { message: 'Too Many Requests' } }, 429); // batas sementara: sekali, lalu normal
      if (md === 'busy' || md === 'busy2') return json({ error: { message: 'Too Many Requests' } }, 429); // selalu kena batas sementara
      if (md === 'q2' && lc.includes('<tool_result')) return json({ error: { message: 'You exceeded your current quota' } }, 402); // bekerja dulu, lalu kuota habis di tengah tugas
      if (lc.includes('AGENT ')) return sse([{ choices: [{ delta: { content: lc.slice(lc.indexOf('AGENT ') + 6).split('\n\n[SERAH-TERIMA]')[0] } }] }, '[DONE]']); // Incode: balasan model = teks setelah "AGENT " (blok alat)
      if (lc.includes('<tool_result')) return sse([{ choices: [{ delta: { content: 'Beres.' } }] }, '[DONE]']);
      if (JSON.stringify(rec.json.messages[0]).includes('maintain long-term memory')) return json({ choices: [{ message: { content: 'Ini hasilnya: ["Pengguna suka kopi"]' } }] });
      if (rec.json.modalities) return json({ choices: [{ message: { content: 'ini', images: [{ image_url: { url: 'data:image/png;base64,' + PNG } }] } }] });
      if (!rec.json.stream) return json({ choices: [{ message: { content: 'Halo non-stream' } }], usage: { prompt_tokens: 3, completion_tokens: 4 } });
      const c = (d) => ({ choices: [{ delta: d }] });
      if (last.includes('SLOW')) return sse([c({ content: 'Ha' })], true); // menggantung sampai klien memutus (tanpa [DONE])
      if (last.includes('LONGSTREAM')) { // jawaban panjang yang mengalir terus (uji scroll saat proses)
        res.writeHead(200, { 'Content-Type': 'text/event-stream' });
        let i = 0; const t = setInterval(() => { if (i < 400) res.write(`data: ${JSON.stringify(c({ content: `Baris ke-${i++} dari jawaban yang panjang, cukup panjang agar melipat.\n\n` }))}\n\n`); else { clearInterval(t); res.end('data: [DONE]\n\n'); } }, 40);
        res.on('close', () => clearInterval(t)); return;
      }
      if (last.includes('CODING')) { // pikiran, lalu kode yang mengalir pelan, lalu penutup
        res.writeHead(200, { 'Content-Type': 'text/event-stream' });
        const parts = [c({ reasoning_content: 'Menyusun rencana. ' }), c({ content: 'Berikut programnya:\n\n```py' }), c({ content: 'thon\nprint("hai")\n' }), c({ content: '```\n\nSelesai.' })];
        let i = 0; const t = setInterval(() => { if (i < parts.length) res.write(`data: ${JSON.stringify(parts[i++])}\n\n`); else { clearInterval(t); res.end('data: [DONE]\n\n'); } }, 500);
        res.on('close', () => clearInterval(t)); return;
      }
      if (last.includes('MARKDOWN')) return sse([...MD.match(/[\s\S]{1,37}/g).map((x) => c({ content: x })), '[DONE]']);
      return sse([c({ reasoning_content: 'pikir' }), c({ content: 'Ha' }), c({ content: 'lo' }), { choices: [], usage: { prompt_tokens: 7, completion_tokens: 2 } }, c({ images: [{ image_url: { url: 'data:image/png;base64,' + PNG } }] }), '[DONE]'], last.includes('SLOW'));
    }
    if (p === '/v1/images/generations' && rec.json.model === 'chat-image') return json({ error: 'no such endpoint' }, 404);
    if (p === '/v1/images/generations' && rec.json.model === 'scan-imgpaid') return json({ error: { message: 'Insufficient credits' } }, 402);
    if (p === '/v1/images/generations') return json({ data: [rec.json.model === 'url-model' ? { url: `http://127.0.0.1:${srv.address().port}/img.png` } : { b64_json: PNG }] });
    if (p === '/img.png') { res.writeHead(200, { 'Content-Type': 'image/png' }); return res.end(Buffer.from(PNG, 'base64')); }
    if (p === '/v1/audio/speech' && /^scan-(?!tts)/.test(rec.json.model)) return json({ error: { message: 'not a speech model' } }, 400);
    if (p === '/v1/audio/speech') { res.writeHead(200, { 'Content-Type': 'audio/mpeg' }); return res.end(Buffer.from('ID3fake')); }
    if (p === '/v1/audio/transcriptions') return /name="model"\r\n\r\nscan-(?!stt)/.test(String(rec.raw)) ? json({ error: { message: 'not a transcription model' } }, 400) : json({ text: 'halo dunia' });

    // ---- Anthropic ----
    if (p === '/anthropic/v1/models') return json({ data: [{ id: 'claude-x' }] });
    if (p === '/anthropic/v1/messages') {
      if (req.headers['x-api-key'] !== 'sk-ant' || !req.headers['anthropic-version']) return json({ error: { message: 'bad key' } }, 401);
      if (!rec.json.stream) return json({ type: 'message', content: [{ type: 'text', text: 'Halo A' }], usage: { input_tokens: 1, output_tokens: 2 } });
      return sse([{ type: 'message_start', message: { usage: { input_tokens: 7 } } }, { type: 'content_block_delta', delta: { type: 'thinking_delta', thinking: 'pikir' } },
        { type: 'content_block_delta', delta: { type: 'text_delta', text: 'Ha' } }, { type: 'content_block_delta', delta: { type: 'text_delta', text: 'lo' } },
        { type: 'message_delta', usage: { output_tokens: 5 } }, { type: 'error', error: { message: 'overloaded' } }]);
    }

    // ---- Gemini ----
    if (p === '/gemini/models') return json({ models: [['gem', 'generateContent'], ['imagen-x', 'predict'], ['emb', 'embedContent'], ['veo-x', 'predictLongRunning'], ['gem-tts', 'generateContent']].map(([n, m]) => ({ name: 'models/' + n, supportedGenerationMethods: [m] })) });
    const g = /^\/gemini\/models\/([^:]+):(\w+)$/.exec(p);
    if (g) {
      if (req.headers['x-goog-api-key'] !== 'g-key') return json({ error: { message: 'bad key' } }, 403);
      const mod = rec.json?.generationConfig?.responseModalities || [];
      if (g[1] === 'gemini-2.5-nothink' && rec.json?.generationConfig?.thinkingConfig) return json({ error: { message: 'Thinking is not supported for this model' } }, 400);
      const parts = (x) => ({ candidates: [{ content: { parts: x } }] });
      if (g[2] === 'predict') return json({ predictions: [{ bytesBase64Encoded: PNG, mimeType: 'image/png' }] });
      if (mod[0] === 'AUDIO') return json(parts([{ inlineData: { mimeType: 'audio/L16;codec=pcm;rate=24000', data: Buffer.alloc(100).toString('base64') } }]));
      if (mod.includes('IMAGE')) return json(parts([{ text: 'ini' }, { inlineData: { mimeType: 'image/png', data: PNG } }]));
      if (last.includes('inlineData')) return json(parts([{ text: 'halo gemini' }]));
      if (last.includes('BLOCK')) return sse([{ promptFeedback: { blockReason: 'SAFETY' } }]);
      if (g[2] === 'generateContent') return json({ ...parts([{ text: 'Halo G' }]), usageMetadata: { promptTokenCount: 1, candidatesTokenCount: 2 } });
      return sse([parts([{ text: 'pikir', thought: true }]), parts([{ text: 'Ge' }]), { ...parts([{ text: 'mini' }]), usageMetadata: { promptTokenCount: 6, candidatesTokenCount: 3 } }]);
    }
    json({ error: 'not found ' + p }, 404);
  });
  return new Promise((ok) => srv.listen(0, '127.0.0.1', () => ok({ srv, log, base: `http://127.0.0.1:${srv.address().port}`, close: () => { srv.closeAllConnections(); srv.close(); } })));
}
module.exports = { startMock, PNG };
