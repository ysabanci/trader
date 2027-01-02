// rules: the administrator's watch over the ready-made prop programmes — the
// Sistem line, a firm whose page changed, taking its new fee, correcting a
// programme by hand, and what the profile form then offers. The firms' pages
// are the fixture server's, written here from the programmes on offer. Then what is
// known of each firm and what is not, and holding it to the firm's page by hand.
import { open, tally, sleep, faint, BASE } from "./lib.mjs";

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
  const restore = (firm, program) => js(`fetch('/api/admin/prop-rules/program?firm=${firm}&program=' + encodeURIComponent('${program}'), { method: 'DELETE' }).then((r) => r.status)`);
  await restore("FundedNext", "Stellar 2-Step");

  // Firma bilgileri: every firm by its name, with a mark to each kind of information.
  await press("#rules-close");
  await b.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false }); await sleep(300);
  const ff = (firm, sel = "") => `.ff-firm[data-firm="${firm}"] ${sel}`, ofFact = (firm, kind, sel = "") => ff(firm, `[data-kind="${kind}"] ${sel}`);
  const openFacts = async () => { await press("#account-btn"); await sleep(250); await press("#firms-btn"); await until(`document.getElementById('firms-dialog')?.open`); await sleep(200); };
  const facts = () => js(`(() => { const rows = [...document.querySelectorAll('.ff-firm')], marks = (s) => document.querySelectorAll('.ff-firm > summary .ff-mark' + s).length;
    return { names: rows.map((r) => r.dataset.firm), eight: rows.every((r) => r.querySelectorAll('summary .ff-mark').length === 8), lacking: rows.every((r) => r.querySelector('summary .missing')),
      marks: [marks('.found'), marks('.partly'), marks('.missing'), marks('.none'), marks('.seen') + marks('.noted')], key: [...document.querySelectorAll('.ff-key b')].map((x) => Number(x.textContent)),
      chips: [...document.querySelectorAll('.ff-head .tf-chip')].map((x) => x.innerText) }; })()`);
  // fact is one thing known of a firm as it stands unfolded: what it says, its state and its buttons.
  const fact = (firm, kind) => js(`(() => { const x = document.querySelector('${ofFact(firm, kind)}'); return x && { state: x.dataset.state, text: x.querySelector('.ff-said').innerText.replace(/\\s+/g, ' '), acts: [...x.querySelectorAll('.ff-acts button')].map((y) => y.textContent),
    when: x.querySelector('.ff-when')?.textContent || '', links: [...x.querySelectorAll('.ff-from a')].map((a) => a.href), mark: x.querySelector('.ff-mark').className, row: document.querySelector('${ff(firm)}').querySelectorAll('summary .ff-mark')[${JSON.stringify(["rules", "fees", "reset", "markets", "costs", "leverage", "swap", "payout"])}.indexOf('${kind}')].className }; })()`);
  await openFacts();
  let g = await facts();
  const byName = [...g.names].sort((x, y) => (x.toLowerCase() < y.toLowerCase() ? -1 : 1));
  check("R10 Firma bilgileri: bütün firmalar alfabetik, her birinde sekiz işaret, sayılar işaretlerle aynı", g.names.length === all.firms.length && g.names.join() === byName.join() && g.eight && g.marks.join() === g.key.join() && g.key[4] === 0 && g.marks[0] > g.marks[1] && g.marks[2] > 0,
    JSON.stringify(g));
  await shot("firms");
  await js(`document.querySelectorAll('.ff-head .tf-chip')[1].click()`); await sleep(200);
  const few = await facts();
  check("R11 Bulunamayan: yalnız eksiği olan firmalar", few.lacking && few.names.length > 0 && few.names.length < g.names.length && few.chips[1].endsWith(` ${few.names.length}`) && few.key.join() === g.key.join(), JSON.stringify(few));
  await js(`document.querySelectorAll('.ff-head .tf-chip')[0].click()`); await sleep(200);

  // A firm unfolds into what is known, with the page it is from and what is missing.
  await press(ff("TradeDay", "summary")); await sleep(200);
  let m = await fact("TradeDay", "markets");
  const r = await fact("TradeDay", "rules"), none = await fact("TradeDay", "swap"), hour = await fact("TradeDay", "reset");
  check("R12 açılan firma: değer, sayfası ve tarihi; bulunamayanda nedeni ve arama; gerekmeyende düğme yok", r.state === "found" && /hedef 6%/.test(r.text) && /bakıldı: /.test(r.text) && r.links.length === 1 && r.links[0].includes("tradeday.com") && r.acts.join() === "Doğru,Düzelt"
    && m.state === "missing" && /yazmıyor/.test(m.text) && m.links.some((x) => x.startsWith("https://www.google.com/search?q=")) && m.acts.join() === "Ben de bulamadım,Not yaz" && hour.state === "missing" && /varsayılıyor/.test(hour.text) && none.state === "none" && !none.acts.length, JSON.stringify({ r, m, none, hour }));

  // Looked at by hand: it is kept, and can be taken back.
  await press(ofFact("TradeDay", "rules", ".ff-ok")); await sleep(500);
  await press("#firms-close"); await openFacts(); await press(ff("TradeDay", "summary")); await sleep(200);
  const seen = await fact("TradeDay", "rules");
  check("R13 Doğru: işaret ve günü kalıcı, sayaçta", /^elle baktın: \d+ \p{L}+$/u.test(seen.when) && /seen/.test(seen.mark) && /seen/.test(seen.row) && seen.acts.join() === "Geri al" && (await facts()).key[4] === 1, JSON.stringify(seen));
  await press(ofFact("TradeDay", "rules", ".ff-undo")); await sleep(500);
  const undone = await fact("TradeDay", "rules");
  const type = async (text) => { await js(`(() => { const x = document.querySelector('.ff-form textarea'); x.value = ${JSON.stringify(text)}; x.dispatchEvent(new Event('input')); })()`); };
  const keep = async () => { await press(".ff-save"); await sleep(500); };
  await press(ofFact("TradeDay", "markets", ".ff-write")); await sleep(200);
  const focus = await js(`document.activeElement === document.querySelector('.ff-form textarea')`);
  await type("ES, NQ, GC ve CL");
  await press(ofFact("TradeDay", "fees", ".ff-ok")); await sleep(500); // what is typed outlives a mark put beside it
  await press(ofFact("TradeDay", "fees", ".ff-undo")); await sleep(500);
  await keep(); m = await fact("TradeDay", "markets");
  await press(ofFact("TradeDay", "markets", ".ff-write")); await sleep(200);
  const was = await js(`document.querySelector('.ff-form textarea').value`);
  await type("ES, NQ ve GC"); await keep();
  const again = await fact("TradeDay", "markets");
  check("R14 Geri al ve not: yazılır, değişir, satırda da görünür", !/seen/.test(undone.row) && undone.acts.length === 2 && focus && /Notun ?ES, NQ, GC ve CL/.test(m.text) && /noted/.test(m.row) && m.acts.join() === "Değiştir,Sil" && was === "ES, NQ, GC ve CL" && /Notun ?ES, NQ ve GC$/.test(again.text), JSON.stringify({ undone, m, was, again }));

  // Read in every theme, the rules' own page over it included.
  const themes = await js(`${b.MOD("themes.js")}.then((x) => x.THEMES.map((t) => t.id))`), found = {};
  const theme = (id) => js(`${b.MOD("core.js")}.then((x) => x.setTheme('${id}'))`);
  const look = async (name) => { for (const id of themes) { await theme(id); await sleep(60); let out = await faint(js, id === "tradingview"); if (Object.keys(out).length) { await sleep(400); out = await faint(js, id === "tradingview"); } for (const [what, how] of Object.entries(out)) (found[`${name}: ${what}`] ||= []).push(`${id} ${how}`); } await theme("grafit"); };
  await js(`document.querySelector('${ofFact("TradeDay", "reset")}').scrollIntoView({ block: 'center' })`);
  await look("firma bilgileri");

  // An hour the firm does not state is put in where the programmes are put right, and is
  // found from then on: in this one, until the other gets it too.
  await press(ofFact("TradeDay", "reset", ".ff-fix")); await until(`document.getElementById('rules-dialog').open`); await sleep(300);
  await look("kurallar");
  const there = await js(`(() => { const d = document.querySelector('.rl-firm[data-firm="TradeDay"]'), q = d.getBoundingClientRect(), l = d.closest('.rl-list').getBoundingClientRect(); return d.open && q.top >= l.top - 1 && q.top < l.bottom; })()`);
  const putHour = async (i) => { await js(`[...document.querySelectorAll('.rl-firm[data-firm="TradeDay"] button')].filter((x) => x.textContent === 'Düzelt')[${i}].click()`); await sleep(300); await js(`document.querySelector('.rl-edit .rl-time input').value = '18:00'`); await press(".rl-save"); await sleep(600); };
  await putHour(0); await press("#rules-close"); await sleep(900);
  const half = await fact("TradeDay", "reset");
  await press(ofFact("TradeDay", "reset", ".ff-fix")); await until(`document.getElementById('rules-dialog').open`); await sleep(300);
  await putHour(1); await press("#rules-close"); await sleep(900);
  const whole = await fact("TradeDay", "reset");
  check("R15 Düzelt firmanın kurallarını açar; girilen saat listede bulundu olur", there && half.state === "partly" && /varsayılıyor/.test(half.text) && whole.state === "found" && /18:00/.test(whole.text) && !/varsayılıyor/.test(whole.text), JSON.stringify({ there, half, whole }));
  check("R16 iki sayfa da her temada okunuyor", themes.length === 16 && !Object.keys(found).length, JSON.stringify(found).slice(0, 900));

  // On a phone the marks stand under their names, and nothing runs off the side.
  await b.send("Emulation.setDeviceMetricsOverride", { width: 360, height: 780, deviceScaleFactor: 2, mobile: true }); await sleep(500);
  await js(`document.querySelector('${ff("FTMO")}').open = true`); await sleep(200);
  await js(`document.querySelector('${ofFact("FTMO", "swap", ".ff-rates")}').open = true`); await sleep(200);
  const small = await js(`(() => { const d = document.getElementById('firms-dialog'), l = d.querySelector('.ff-list'), mid = (x) => { const q = x.getBoundingClientRect(); return q.left + q.width / 2; };
    const names = [...d.querySelectorAll('.ff-cols i')].map(mid), marks = [...d.querySelectorAll('.ff-firm > summary')].map((s) => [...s.querySelectorAll('.ff-mark')].map(mid));
    return { dialog: d.scrollWidth - d.clientWidth, list: l.scrollWidth - l.clientWidth, off: Math.max(...marks.flatMap((row) => row.map((x, i) => Math.abs(x - names[i])))), cut: [...d.querySelectorAll('.ff-firm > summary > b')].filter((x) => x.scrollWidth > x.clientWidth + 1).length,
      out: [...l.querySelectorAll('*')].filter((x) => x.getClientRects().length && x.getBoundingClientRect().right > innerWidth + 1).map((x) => x.className || x.tagName).slice(0, 5) }; })()`);
  await js(`document.querySelector('${ff("FTMO")}').scrollIntoView({ block: 'center' })`); await shot("firms_phone");
  check("R17 telefonda işaretler adlarının altında, taşma yok", small.dialog <= 0 && small.list <= 0 && small.off < 2 && !small.cut && !small.out.length, JSON.stringify(small));
  await press(ofFact("TradeDay", "markets", ".ff-undo")); await sleep(400);
  const clean = await fact("TradeDay", "markets");
  check("R18 Sil notu kaldırır", !/noted|seen/.test(clean.row) && !/Notun/.test(clean.text) && (await facts()).key[4] === 0, JSON.stringify(clean));
  for (const program of ["Intraday", "End of Day"]) await restore("TradeDay", program);
} catch (err) {
  check("betik", false, err.message);
}
print(b.issues);
b.close();
