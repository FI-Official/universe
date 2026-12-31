// Menyusun pesan AI dari event stream {t, v, at}. Dipakai browser dan server supaya hasilnya identik,
// baik saat browser menonton langsung maupun saat server menyimpan hasil sendiri.
function fold(m, e) {
  const { t, v, at } = e;
  if (t === 'text') { m.content = (m.content || '') + v; m.tx ??= at; }
  else if (t === 'think') { m.think = (m.think || '') + v; m.tk ??= at; }
  else if (t === 'image') (m.files ||= []).push({ name: `gambar-${(m.files?.length || 0) + 1}.png`, mime: v.mime, data: v.data });
  else if (t === 'usage') m.usage = { ...m.usage, ...v };
  else if (t === 'error') m.error = v;
  else if (t === 'say') { const s = (m.steps ||= []), l = s.at(-1); if (l?.k === 'say') l.text += v; else s.push({ k: 'say', text: v }); } // teks model per giliran (Incode)
  else if (t === 'tool') { const s = (m.steps ||= []), i = s.findIndex((x) => x.id === v.id); if (i < 0) s.push({ k: 'tool', ...v }); else Object.assign(s[i], v); }
  else if (t === 'switch') { (m.steps ||= []).push({ k: 'switch', ...v }); m.provider = v.provider; m.model = v.model; }
  else if (t === 'handoff' || t === 'vision' || t === 'format' || t === 'wait' || t === 'skip' || t === 'verify' || t === 'compact') (m.steps ||= []).push({ k: t, ...v }); // peristiwa Incode: serah-terima, menunggu pulih, pemeriksaan hasil, pemadatan riwayat
  else if (t === 'use') { m.provider = v.provider; m.model = v.model; }
  else if (t === 'report') m.report = v;
  else if (t === 'raw') m.raw = v;
  else if (t === 'end') m.ms = v;
}
if (typeof module === 'object') module.exports = fold;
