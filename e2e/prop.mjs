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
  await js(`document.querySelector('.tab[data-view="research"]').click()`); await sleep(1200);
  await js(`document.getElementById('prop-new').click()`); await sleep(400);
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
  if (saved) await api(`/api/prop/profiles/${saved.id}`, { method: "DELETE" });
} catch (err) {
  check("betik", false, err.message);
}
print(b.issues);
b.close();
