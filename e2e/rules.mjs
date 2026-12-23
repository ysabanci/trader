// rules: the administrator's watch over the ready-made prop programmes — the
// Sistem line, a firm whose page changed, taking its new fee, correcting a
// programme by hand, and what the profile form then offers. The firms' pages
// are the fixture server's, written here from the programmes on offer.
import { open, tally, sleep, BASE } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19460, width: 1280, height: 900 });
const { js, shot } = b;
const FIX = BASE.replace(/:(\d+)$/, (_, p) => `:${Number(p) + 1}`) + "/pages/";
const presets = () => js(`fetch('/api/prop/presets').then((r) => r.json())`);
const until = async (expr, ms = 15000) => { for (let t = 0; t < ms; t += 250) { if (await js(expr)) return true; await sleep(250); } return false; };

// put writes a firm's pages: its fees as data, and a rule.
const put = async (list, firm, { swap = {}, daily = "5%" } = {}) => {
  const own = list.filter((p) => p.firm === firm), fees = [...new Set(own.flatMap((p) => p.sizes.map((s) => s.fee)).filter(Boolean))];
  const html = fees.map((f) => `<script>{"price":${swap[f] ?? f}}</script>`).join("") + `<table><tr><td>Maximum Daily Loss</td><td>${daily}</td></tr><tr><td>Max Loss</td><td>10%</td></tr><tr><td>Consistency</td><td>None</td></tr></table>`;
  for (const url of pages[firm]) await fetch(FIX + url.replace("https://", ""), { method: "PUT", body: html });
};
let pages = {};
const row = (firm) => js(`(() => { const d = document.querySelector('.rl-firm[data-firm="${firm}"]'); return d ? { state: d.dataset.state, open: d.open, at: [...d.parentNode.children].indexOf(d), said: d.querySelector('.said').textContent,
  fees: [...d.querySelectorAll('.rl-fee')].map((x) => x.innerText.replace(/\\s+/g, ' ')), lines: [...d.querySelectorAll('.rl-lines li')].map((x) => x.textContent), edited: [...d.querySelectorAll('.rl-edited')].length } : null; })()`);
const press = (sel) => js(`(() => { const x = document.querySelector(${JSON.stringify(sel)}); x?.click(); return !!x; })()`);
const inFirm = (firm, sel) => `.rl-firm[data-firm="${firm}"] ${sel}`;

try {
  const list = await presets();
  await js(`document.getElementById('account-btn').click()`); await sleep(300);
  await js(`document.getElementById('system-btn').click()`); await sleep(900);
  const line = await js(`(() => { const r = document.querySelector('#sys-list tr[data-key="prop-rules"]'); return r && { name: r.querySelector('.name').textContent, btn: r.querySelector('button')?.textContent }; })()`);
  check("R1 Sistem'de Prop firma kuralları satırı ve Aç düğmesi", line && line.name === "Prop firma kuralları" && line.btn === "Aç", JSON.stringify(line));
  await press('#sys-list tr[data-key="prop-rules"] button');
  await until(`!!document.querySelector('.rl-firm')`);
  const all = await js(`fetch('/api/admin/prop-rules').then((r) => r.json())`);
  pages = Object.fromEntries(all.firms.map((f) => [f.firm, f.pages]));
  const manual = all.firms.filter((f) => f.manual).map((f) => f.firm);
  for (const f of all.firms) if (!f.manual) await put(list, f.firm);
  await press("#rules-check");
  check("R2 hepsi okununca sayfasıyla aynı; geri çeviren siteler elle", await until(`document.getElementById('rules-check').textContent === 'Hepsini oku' && document.querySelectorAll('.rl-firm[data-state="same"]').length === ${all.firms.length - manual.length}`, 30000)
    && (await js(`document.querySelectorAll('.rl-firm[data-state="manual"]').length`)) === manual.length && manual.includes("Breakout"), JSON.stringify({ manual, summary: await js(`document.getElementById('rules-summary').textContent`) }));

  // FundedNext changes a fee and a rule: it comes first, unfolded, and says
  // both; its new fee is a press away.
  await put(list, "FundedNext", { swap: { 549.99: 529.99 }, daily: "4%" });
  await press(inFirm("FundedNext", ".rl-read"));
  await until(`document.querySelector('${inFirm("FundedNext", ".rl-fee")}')`);
  let f = await row("FundedNext");
  check("R3 sayfası değişen firma başta ve açık: eski ücret, yenisi ve değişen kural", f.state === "changed" && f.at === 0 && f.open && f.fees.join() === "Stellar 2-Step 100K 549.99 $ 529.99 $ yap"
    && f.lines.includes("− maximum daily loss: 5%") && f.lines.includes("+ maximum daily loss: 4%"), JSON.stringify(f));
  await shot("rules_changed");
  const warned = (await presets()).find((p) => p.firm === "FundedNext");
  await press(inFirm("FundedNext", ".rl-take")); await sleep(700);
  f = await row("FundedNext");
  const taken = (await presets()).find((p) => p.program === "Stellar 2-Step");
  check("R4 yeni ücret tek basışta programa geçer; kural değişikliği beklemeye devam eder", warned.changed && f.state === "changed" && !f.fees.length && f.edited === 1 && taken.sizes.find((s) => s.initialBalance === 100000).fee === 529.99, JSON.stringify({ f, fee: taken.sizes.map((s) => s.fee) }));
  await press(inFirm("FundedNext", ".rl-ok"));
  check("R5 Sayılar doğru: firma sayfasıyla aynı sayılır, uyarı kalkar", await until(`document.querySelector('.rl-firm[data-firm="FundedNext"]').dataset.state === 'same'`) && !(await presets()).find((p) => p.firm === "FundedNext").changed);

  // By hand: a wrong number is refused in place, a right one is kept.
  await js(`(() => { const d = document.querySelector('.rl-firm[data-firm="Topstep"]'); d.open = true; [...d.querySelectorAll('button')].find((x) => x.textContent === 'Düzelt').click(); })()`); await sleep(300);
  const fill = (n, i, v) => js(`(() => { const x = document.querySelectorAll('.rl-edit .rl-table')[${n}].querySelectorAll('.rl-rows input')[${i}]; x.value = '${v}'; })()`);
  await fill(0, 3, 140); await press(".rl-save"); await sleep(500);
  const refused = await js(`(() => { const e = document.querySelector('.rl-edit .dlg-error'); return e && !e.hidden ? e.textContent : ''; })()`);
  await fill(0, 3, 4); await fill(0, 1, 59); await shot("rules_edit"); await press(".rl-save"); await sleep(700);
  const top = (await presets()).find((p) => p.firm === "Topstep");
  check("R6 elle düzeltme: olmayacak sayı yerinde reddedilir, doğrusu hemen sunulur", /toplam zarar yüzdesi/.test(refused) && !(await js(`!!document.querySelector('.rl-edit')`)) && top.sizes[0].fee === 59 && top.sizes[0].maxLossPct === 4 && top.sizes.length === 3, JSON.stringify({ refused, sizes: top.sizes }));
  await js(`[...document.querySelectorAll('.rl-firm[data-firm="Topstep"] button')].find((x) => x.textContent === 'İlk haline dön').click()`); await sleep(400);
  await press('.ask-dlg button[value="ok"]'); await sleep(700);
  check("R7 İlk haline dön düzeltmeyi geri alır", (await presets()).find((p) => p.firm === "Topstep").sizes[0].fee === 49 && !(await row("Topstep")).edited);

  // The line is read again when the page over it goes, and the form offers
  // the corrected fee.
  await press("#rules-close"); await sleep(700);
  const after = await js(`(() => { const r = document.querySelector('#sys-list tr[data-key="prop-rules"]'); return { state: r.dataset.state, said: r.querySelector('.said').textContent }; })()`);
  await press("#sys-close"); await sleep(200);
  await js(`document.getElementById('guard-pill').click()`); await sleep(500);
  await until(`document.querySelectorAll('#guard-pop .pp-firm optgroup').length > 0`);
  for (const [cls, v] of [["pp-firm", "FundedNext"], ["pp-program", "Stellar 2-Step"]]) await js(`(() => { const s = document.querySelector('#guard-pop .${cls}'); s.value = '${v}'; s.dispatchEvent(new Event('change')); })()`);
  await js(`[...document.querySelectorAll('#guard-pop .pp [aria-label="Boyut"] button')].find((x) => x.textContent.startsWith('100K')).click()`); await sleep(200);
  const form = await js(`({ on: [...document.querySelectorAll('#guard-pop .pp .on')].map((x) => x.innerText.replace(/\\s+/g, ' ')).join(), note: document.querySelector('#guard-pop .pp-note').textContent })`);
  check("R8 Sistem satırı tazelenir; Prop paneli düzeltilen ücreti gösterir", after.state === "ok" && /firma aynı/.test(after.said) && form.on === "Faz 1,100K 529.99 $" && !/eskimiş/.test(form.note), JSON.stringify({ after, form }));
  // On a phone nothing of it runs off the side, the form that corrects a
  // programme included.
  await js(`document.getElementById('guard-pill').click()`);
  await b.send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(400);
  await js(`${b.MOD("proprules.js")}.then((m) => m.openPropRules())`);
  await until(`document.getElementById('rules-dialog').open`);
  await js(`(() => { const d = document.querySelector('.rl-firm[data-firm="FundedNext"]'); d.open = true; [...d.querySelectorAll('button')].find((x) => x.textContent === 'Düzelt').click(); })()`); await sleep(400);
  const wide = await js(`(() => { const d = document.getElementById('rules-dialog'), l = d.querySelector('.rl-list'), out = [...l.querySelectorAll('*')].filter((x) => x.getClientRects().length && x.getBoundingClientRect().right > innerWidth + 1).map((x) => x.className || x.tagName); return { dialog: d.scrollWidth - d.clientWidth, list: l.scrollWidth - l.clientWidth, out: [...new Set(out)].slice(0, 5) }; })()`);
  await shot("rules_phone");
  check("R9 telefonda taşma yok, düzeltme formu dahil", wide.dialog <= 0 && wide.list <= 0 && !wide.out.length, JSON.stringify(wide));
  // The suites after this one find the programmes as they were.
  await js(`fetch('/api/admin/prop-rules/program?firm=FundedNext&program=' + encodeURIComponent('Stellar 2-Step'), { method: 'DELETE' }).then((r) => r.status)`);
} catch (err) {
  check("betik", false, err.message);
}
print(b.issues);
b.close();
