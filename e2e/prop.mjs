// prop: the prop profile dialog — a firm picked from the list fills the
// profile and folds its rules behind a one-line summary; own rules open them;
// the summary follows the fields; the note waits behind a link.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19310, width: 1280, height: 900 });
const js = b.js;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const state = () => js(`({ more: document.getElementById('prop-more').open, name: document.getElementById('prop-name').value,
  sum: [...document.querySelectorAll('#prop-sum .pc-rule')].map((r) => r.textContent), note: !document.getElementById('prop-note-row').hidden,
  presetNote: !document.getElementById('prop-preset-note').hidden, open: document.getElementById('prop-dialog').open })`);

try {
  // Profiles live in the prop panel: the top bar's pill opens it, and with
  // no profile yet it offers to add one.
  for (const p of (await api("/api/prop/profiles")).body || []) await api(`/api/prop/profiles/${p.id}`, { method: "DELETE" });
  await js(`location.reload()`); await sleep(3000);
  await js(`document.getElementById('guard-pill').click()`); await sleep(600);
  const offer = await js(`[...document.querySelectorAll('#guard-pop button')].map((b) => b.textContent)`);
  check("P0 Prop paneli profil yokken + Yeni profil sunuyor", offer.includes("+ Yeni profil"), JSON.stringify(offer));
  await js(`[...document.querySelectorAll('#guard-pop button')].find((b) => b.textContent === '+ Yeni profil').click()`); await sleep(400);
  let s = await state();
  check("P1 yeni profil: kendi kurallarım, alanlar açık, özet varsayılan kurallar, not gizli", s.open && s.more && s.sum.length === 3 && !s.note && !s.presetNote, JSON.stringify(s));

  const first = await js(`(() => { const sel = document.getElementById('prop-preset'); sel.value = '0'; sel.dispatchEvent(new Event('change')); return sel.options[1].textContent; })()`);
  await sleep(200);
  s = await state();
  check("P2 hazır profil: ad doldu, alanlar katlandı, özet ve kaynak notu görünüyor", s.name === first && !s.more && s.sum.some((t) => t.startsWith("Hedef")) && s.presetNote, JSON.stringify({ first, ...s }));
  await b.shot("prop_dialog_preset");

  await js(`(() => { document.getElementById('prop-more').open = true; const t = document.getElementById('prop-target'); t.value = '8'; t.dispatchEvent(new Event('input', { bubbles: true })); })()`); await sleep(150);
  s = await state();
  check("P3 alan değişince özet güncellenir", s.sum.some((t) => /^Hedef\s*8%$/.test(t)), JSON.stringify(s.sum));

  await js(`document.getElementById('prop-note-add').click()`); await sleep(100);
  s = await state();
  check("P4 + Not ekle notu açar", s.note && (await js(`document.getElementById('prop-note-add').hidden`)), JSON.stringify(s));

  await js(`document.getElementById('prop-name').value = 'E2E prop'; document.getElementById('prop-save').click()`); await sleep(1200);
  const list = (await api("/api/prop/profiles")).body || [];
  const saved = list.find((p) => p.name === "E2E prop");
  check("P5 kaydedildi: pencere kapandı, hedef 8, öteki kurallar hazır profilden", !(await state()).open && saved && saved.profitTargetPct === 8 && saved.dailyLossPct > 0, JSON.stringify(saved || list.map((p) => p.name)));
  // Back in the panel, the new profile is the one picked; Düzenle opens it
  // with Sil, which removes it.
  const picked = await js(`(() => { const s = document.getElementById('guard-profile'); return s ? s.options[s.selectedIndex].textContent : null; })()`);
  check("P6 panelde yeni profil seçili", picked && picked.includes("E2E prop"), String(picked));
  await js(`[...document.querySelectorAll('#guard-pop button')].find((b) => b.textContent === 'Düzenle').click()`); await sleep(400);
  const del = await js(`!document.getElementById('prop-delete').hidden && document.getElementById('prop-name').value`);
  // The page asks in its own dialog, not the browser's confirm.
  await js(`window.confirm = () => { throw new Error('confirm çağrıldı'); }; document.getElementById('prop-delete').click()`); await sleep(400);
  const asked = await js(`(() => { const d = document.querySelector('.ask-dlg'); return d && d.open ? d.querySelector('h3').textContent : null; })()`);
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`); await sleep(1200);
  check("P7a silme uygulamanın kendi penceresinde soruluyor", asked === "Profil silinsin mi?", String(asked));
  const left = ((await api("/api/prop/profiles")).body || []).filter((p) => p.name === "E2E prop").length;
  check("P7 Düzenle → Sil profili siler", del === "E2E prop" && left === 0 && !(await state()).open, JSON.stringify({ del, left }));
} catch (err) {
  check("betik", false, err.message);
}
print(b.issues);
b.close();
