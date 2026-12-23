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

  const pickFirm = (name) => js(`(() => { const sel = document.getElementById('prop-preset'); const o = [...sel.options].find((x) => x.textContent === ${JSON.stringify(name)}); if (!o) return false; sel.value = o.value; sel.dispatchEvent(new Event('change')); return true; })()`);
  const chip = async (row, text) => { await js(`[...document.querySelectorAll('#prop-pick [aria-label="${row}"] button')].find((x) => x.textContent.startsWith(${JSON.stringify(text)}))?.click()`); await sleep(120); };
  const rules = () => js(`({ name: document.getElementById('prop-name').value, balance: document.getElementById('prop-balance').value, target: document.getElementById('prop-target').value, daily: document.getElementById('prop-daily').value,
    max: document.getElementById('prop-max').value, reset: document.getElementById('prop-reset').value, zone: document.getElementById('prop-zone').value, mode: document.getElementById('prop-mode').value, pauses: document.getElementById('prop-pauses').checked, ofday: document.getElementById('prop-ofday').checked,
    on: [...document.querySelectorAll('#prop-pick .on')].map((x) => x.innerText.replace(/\\s+/g, ' ')), note: document.getElementById('prop-preset-note').textContent, link: document.querySelector('#prop-preset-note a')?.href || '' })`);
  const firms = await js(`[...document.querySelectorAll('#prop-preset optgroup')].map((g) => g.label + ' ' + g.children.length)`);
  check("P2a firmalar kendi başlığı altında, programlarıyla", firms.length === 20 && firms[0].startsWith("FTMO ") && firms.every((f) => / [1-9]\d*$/.test(f)), firms.join(", "));
  await pickFirm("FundedNext Stellar 2-Step"); await sleep(200);
  s = await state();
  let r = await rules();
  check("P2 hazır program: 100K Faz 1 ve ücretiyle dolar, alanlar katlanır, özet ve kaynak görünür", s.name === "FundedNext Stellar 2-Step 100K · Faz 1" && !s.more && s.sum.some((t) => t.startsWith("Hedef")) && s.presetNote && r.on.join() === "Faz 1,100K 549.99 $" && /549\.99 \$, tek sefer/.test(r.note) && /23 Aralık 2026/.test(r.note) && r.link.startsWith("https://fundednext.com/"), JSON.stringify({ ...s, ...r }));
  await chip("Aşama", "Faz 2"); await chip("Boyut", "25K");
  r = await rules();
  check("P2b aşama ve boyut hedefi, bakiyeyi ve adı değiştirir", r.name === "FundedNext Stellar 2-Step 25K · Faz 2" && r.target === "5" && r.balance === "25000" && r.on.join() === "Faz 2,25K 199.99 $", JSON.stringify(r));
  // Rules that differ by size, a day that turns at half past, a limit that
  // only stops the day, and a site whose numbers came from a copy.
  await pickFirm("The5ers High Stakes"); await sleep(120); const large = await rules(); await chip("Boyut", "25K"); const small = await rules();
  await pickFirm("Breakout 1-Step Classic"); await sleep(120); const brk = await rules();
  await pickFirm("The5ers Hyper Growth"); await sleep(120); const hyper = await rules();
  check("P2c boyuta göre limit, 00:30 sıfırlama, günü durduran limit, kopyadan okunan site", large.daily + "/" + large.max === "4/8" && small.daily + "/" + small.max === "5/10" && brk.reset === "00:30" && brk.zone === "UTC" && brk.ofday && /arama motorundaki kopyasından/.test(brk.note) && hyper.pauses && !brk.pauses, JSON.stringify({ large, small, brk, hyper }));
  await pickFirm("FundedNext Stellar 2-Step"); await sleep(200);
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
  check("P5 kaydedildi: pencere kapandı, hedef 8, öteki kurallar hazır profilden", !(await state()).open && saved && saved.profitTargetPct === 8 && saved.dailyLossPct === 5 && saved.resetHour === 17 && saved.resetZone === "America/New_York", JSON.stringify(saved || list.map((p) => p.name)));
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
