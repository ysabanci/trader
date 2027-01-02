// e2e_funded: what comes after a demo has passed, end to end — its funded account opened
// once, what the first payout waits for, one taken, the same figures on every page after
// it, in both languages, and the account closed by its limit with what was paid kept.
import { open, tally, sleep, dealThat, WILD, BASE } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, shot, load, send, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const postJSON = (path, body = {}) => api(path, { method: "POST", body: JSON.stringify(body) });
const view = async () => (await api("/api/demo")).body;
const until = async (read, ok, ms = 5000, every = 150) => { let v; for (const end = Date.now() + ms; Date.now() < end; await sleep(every)) { v = await read().catch(() => null); if (v && ok(v)) break; } return v; };
const go = (path) => js(`import('@/core.js').then((m) => m.goTo(${JSON.stringify(path)}))`);
const text = (sel) => js(`(document.querySelector(${JSON.stringify(sel)})?.innerText || '').replace(/\\s+/g, ' ').trim()`);
const press = (within, word) => js(`[...document.querySelectorAll(${JSON.stringify(within + " button")})].find((x) => x.textContent === ${JSON.stringify(word)})?.click()`);
const near = (a, b) => typeof a === "number" && Math.abs(a - b) < 0.011;
const NUM = `const num = (n) => { const m = n && n.textContent.replace(/−/g, '-').replace(/,/g, '').match(/-?\\d+(\\.\\d+)?/); return m ? Number(m[0]) : null; };`;
const cash = (v) => `${v.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} $`;
const today = new Date(Date.now() + 3 * 3600e3).toISOString().slice(0, 10); // in Istanbul
const TEST = "Breakout 1-Step Turbo 5K", FUNDED = TEST + " · Fonlanmış", START = 5000;
const kv = (name) => `[...document.querySelectorAll('.bk-kv')].find((x) => x.firstChild.textContent === ${JSON.stringify(name)})?.querySelector('b')`;

// What the pages say of the funded account: what it has made, what it holds, and what of
// it is its trader's.
const PAGES = [
  ["/journal", "made", "Journal sekmesi", `[...document.querySelectorAll('#bk-accounts .bk-acct')].find((b) => b.dataset.account === ${JSON.stringify(FUNDED)})?.querySelector('small [data-money]')`],
  ["/journal", "made", "takvimde bugün", `document.querySelector('.cal-d[data-date="${today}"] .cd-pnl')`],
  [`/journal/${today}`, "made", "günün sayfası", `document.querySelector('#dj-kpis .bk-kpi b')`],
  [`/journal/${today}`, "taken", "günde çekilen", kv("Çekilen ödeme")],
  ["/journal/istatistik", "made", "İstatistik K/Z", `document.querySelector('#bk-stats-kpis .bk-kpi b')`],
  ["/journal/istatistik", "balance", "İstatistik bakiyesi", kv("Güncel bakiye")],
  ["/journal/istatistik", "earned", "İstatistik kazancı", `document.querySelector('#bk-funded .pay-value')`],
  ["/journal/istatistik", "paid", "İstatistik'te eline geçen", kv("Eline geçen (1 ödeme)")],
  ["/journal/denemeler", "earned", "Denemeler kazancı", `[...document.querySelectorAll('#tr-kpis .bk-kpi')].find((x) => /Fonlanmıştan kazancın/.test(x.textContent))?.querySelector('b')`],
  ["/pano", "earned", "Pano kazancı", `[...document.querySelectorAll('.home-hero .home-fig')].find((x) => /^Kazancın/.test(x.textContent))?.querySelector('b')`],
  ["/pano", "balance", "Pano bakiyesi", `document.querySelector('.hh-value')`],
  ["/pano", "made", "Pano'da prop hesabı", `[...document.querySelectorAll('.home-card')].find((c) => c.querySelector('h3')?.textContent === 'Prop hesabı')?.querySelector('.standing > b')`],
  ["/pano", "taken", "Pano'da çekilen", `[...document.querySelectorAll('.hh-made .muted')].find((n) => /çekildi/.test(n.textContent))`],
  ["/grafik", "earned", "bölmede kazancın", `document.querySelector('#dd-trial .pay-strip b')`],
  ["/grafik", "taken", "bölmede çekilen", `document.querySelector('#dd-trial .st-worth')`],
];
const everywhere = async (want) => {
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(FUNDED)}))`);
  const said = {};
  let at = "";
  for (const [path, what, name, sel] of PAGES) {
    if (path !== at) { await go(path); at = path; }
    const v = await until(() => js(`(() => { ${NUM} return { v: num(${sel}) }; })()`), (x) => near(x.v, want[what]), 3500);
    if (!near(v?.v, want[what])) said[name] = [v?.v ?? null, want[what]];
  }
  return said;
};

try {
  await load(WILD, "15m", 3000);
  await js(`localStorage.setItem('demo.on','0')`);
  let v = await view();
  for (const p of v.positions) await postJSON(`/api/demo/positions/${p.id}/close`);
  await postJSON("/api/demo/reset", { balance: 100000 });
  if (await js(`document.getElementById('demo-quick').hidden`)) { await js(`document.getElementById('btn-demo').click()`); await sleep(1500); }

  // The firm's programme says how it pays before it is begun.
  await js(`document.getElementById('dd-new').click()`); await sleep(1200);
  const note = await js(`(async () => { const root = document.querySelector('#demo-new'), wait = (ms) => new Promise((r) => setTimeout(r, ms));
    for (const [cls, v] of [['pp-firm', 'Breakout'], ['pp-program', '1-Step Turbo']]) { const n = root.querySelector('.' + cls); n.value = v; n.dispatchEvent(new Event('change', { bubbles: true })); await wait(150); }
    [...root.querySelectorAll('[aria-label="Boyut"] button')].find((x) => /^5K/.test(x.textContent)).click(); await wait(150);
    const fact = (name) => [...root.querySelectorAll('.pp-fact')].find((x) => x.firstChild.textContent === name)?.innerText.replace(/\\s+/g, ' ');
    const out = { pays: fact('Kâr payı'), lends: fact('Kaldıraç') };
    root.querySelector('button.primary').click(); return out; })()`);
  v = await until(view, (x) => x.account.name === TEST);
  check("F1 program nasıl ödediğini ve kaldıracını baştan yazıyor, demo başladı", /^Kâr payı %80 ?istediğin zaman$/.test(note.pays) && /^Kaldıraç .*kripto 1:[\d.]+–1:10$/.test(note.lends) && v.account.name === TEST && v.account.balance === START, JSON.stringify({ note, name: v.account.name }));
  await postJSON("/api/demo/fees", { fees: "none" });
  const won = await dealThat(postJSON, view, true, 455, 145);
  v = await until(view, (x) => x.account.state !== "open", 150e3, 700);
  const over = await until(() => text("#dd-trial"), (x) => /^Geçti/.test(x));
  check("F2 geçince fonlanmış hesabı açılabiliyor", won.status === 200 && v.account.state === "passed" && v.books[TEST].next === "Fonlanmış" && /Fonlanmış hesabı aç/.test(over), `${over} | ${JSON.stringify(v.books[TEST])}`);
  await shot("funded_passed");

  // Opened once, whoever asks again.
  const passed = v.account.id;
  await js(`(() => { const x = [...document.querySelectorAll('#dd-trial button')].find((x) => x.textContent === 'Fonlanmış hesabı aç'); x.click(); x.click(); })()`);
  v = await until(view, (x) => x.account.name === FUNDED);
  const twice = await postJSON("/api/demo/next", { id: passed });
  const fresh = await until(() => text("#dd-trial"), (x) => /Sıradaki ödeme/.test(x));
  check("F3 bir kez açıldı: temiz bakiye, aynı limitler, hedef yok, ödeme kâr bekliyor", v.account.name === FUNDED && v.account.balance === START && v.trial?.maxFloor === 4850 && !v.trial?.progress?.target && !v.books[TEST].next
    && twice.status === 400 && /zaten açıldı/.test(twice.body?.error || "") && /Kazancın 0\.00 \$ Sıradaki ödeme ?kâr en az 62\.50 \$ olunca$/.test(fresh) && !await js(`document.getElementById('dq-buy').disabled`), JSON.stringify({ fresh, twice, account: v.account.name, trial: v.trial }));
  const early = await postJSON("/api/demo/payout", { id: v.account.id, amount: 100 });
  check("F4 kâr yokken sunucu da ödemiyor", early.status === 400 && /koşullar daha tamamlanmadı/.test(early.body?.error || ""), JSON.stringify(early));

  await postJSON("/api/demo/fees", { fees: "none" });
  await dealThat(postJSON, view, true, 200, 145);
  v = await until(view, (x) => !x.positions.length && x.history.length === 1, 150e3, 700);
  const made = v.account.balance - START, share = Math.floor(made * 80 + 1e-6) / 100;
  let strip = await until(() => text("#dd-trial .pay-strip"), (x) => /Ödeme al/.test(x));
  check("F5 kâr gelince payı ve Ödeme al", made > 150 && near(v.books[FUNDED].pays.due.pays, share) && strip === `Kazancın ${cash(v.books[FUNDED].pays.due.pays)} Ödeme al`, JSON.stringify({ made, strip, pays: v.books[FUNDED].pays }));

  // Not over an open position; then the window follows the amount typed.
  const held = await postJSON("/api/demo/orders", { symbol: WILD, side: "long", type: "market", lots: 1 });
  await press("#dd-trial", "Ödeme al");
  const first = await until(() => text("#toast"), (x) => /pozisyon/.test(x));
  const firm = await postJSON("/api/demo/payout", { id: v.account.id, amount: 100 });
  await postJSON(`/api/demo/positions/${held.body.id}/close`);
  check("F6 açık pozisyon varken ödeme yok", /Önce açık pozisyonları kapat/.test(first) && firm.status === 400 && /açık pozisyonları kapat/.test(firm.body?.error || ""), JSON.stringify({ first, firm }));
  v = await until(view, (x) => !x.positions.length);
  const at = v.account.balance, most = at - START;
  await until(() => text("#dd-trial .pay-strip"), (x) => /Ödeme al/.test(x));
  await press("#dd-trial", "Ödeme al");
  await until(() => js(`({ n: document.querySelectorAll('#payout[open]').length })`), (x) => x.n === 1);
  const type = (x) => js(`(() => { const i = document.getElementById('pay-amount'); i.value = '${x}'; i.dispatchEvent(new Event('input', { bubbles: true })); return { lines: [...document.querySelectorAll('#payout .pay-lines .bk-kv')].map((n) => n.innerText.replace(/\\s+/g, ' ').trim()), off: document.querySelector('#payout button.primary').disabled, warn: !document.querySelector('.pay-warn').hidden }; })()`);
  const little = await type(30), much = await type((most + 1).toFixed(2)), asked = await type(150);
  check("F7 pencere tutarı izliyor: firmanın payı, eline geçen, kalan bakiye ve limit; azına ve fazlasına kapalı", little.off && much.off && !asked.off
    && asked.lines.join("|") === `Firmanın payı ${cash(30)}|Eline geçen ${cash(120)}|Ödemeden sonra bakiye ${cash(at - 150)}|Toplam limite kalan ${cash(at - 150 - 4850)}`, JSON.stringify({ little, much, asked }));
  await shot("funded_payout");
  await js(`document.querySelector('#payout button.primary').click()`);
  const paid = await until(() => text("#toast"), (x) => /Ödeme alındı/.test(x));
  v = await until(view, (x) => x.account.taken > 0);
  const pays = v.books[FUNDED].pays, want = { made: most, taken: 150, balance: at - 150, paid: 120, earned: 120 + (pays.due?.pays || 0) };
  check("F8 ödeme bakiyeden indi, kazanca yazıldı", /120\.00 \$ eline geçti/.test(paid) && near(v.account.balance, at - 150) && pays.taken === 150 && pays.paid === 120 && pays.list.length === 1 && v.account.state === "open", JSON.stringify({ paid, account: v.account, pays }));

  // Every page says one thing of it, and none counts it as passed or failed.
  let off = await everywhere(want);
  check("F9 her sayfada aynı: yaptığı, çekilen, bakiye, kazancın", !Object.keys(off).length, JSON.stringify({ want, off }));
  await go("/journal/istatistik"); await sleep(500);
  const card = await text("#bk-funded");
  check("F10 İstatistik'te kazanç bölümü: payı, koşulu, alınan ödeme, kaynağı", /^Fonlanmış hesap kazancı /.test(card) && /Kâr payın %80/.test(card) && /Sıradaki ödeme/.test(card) && /Ödeme Çekilen Eline geçen .* 150\.00 \$ 120\.00 \$/.test(card) && /Ödeme kuralları: intercom\.help/.test(card), card);
  await shot("funded_stats");
  await js(`document.querySelector('#bk-accounts .bk-acct').click()`);
  const all = await until(() => text("#bk-funded"), (x) => /Hesaplar/.test(x));
  check("F11 Toplam'da da aynı kazanç, hesabın adıyla", all.startsWith(`Fonlanmış hesap kazancı ${cash(want.earned)}`) && all.includes(`${FUNDED} ${cash(want.earned)}`), all);
  await go("/journal/denemeler");
  const tiles = () => js(`[...document.querySelectorAll('#tr-kpis .bk-kpi')].map((n) => n.innerText.replace(/\\s+/g, ' ')).join(' | ')`);
  const counts = await until(tiles, (x) => /Fonlanmıştan/.test(x));
  check("F12 Denemeler: bir geçen, kalan yok, biri sürüyor", /^Geçen 1 .*\| Kalan 0 .*\| Süren 1/.test(counts), counts);
  await shot("funded_trials");

  // In English nothing of it is left in Turkish, the server's words included.
  await send("Page.navigate", { url: `${BASE}/journal/istatistik?lang=en` }); await sleep(3000);
  await js(`import('@/book.js').then((m) => m.bookAccount('Breakout 1-Step Turbo 5K · Funded'))`);
  const told = [await until(() => text("#bk-funded"), (x) => /Next payout/.test(x))];
  await go("/journal/denemeler"); told.push(await until(tiles, (x) => /funded/.test(x)));
  await go("/grafik"); told.push(await until(() => text("#dd-trial"), (x) => /earnings/.test(x)));
  check("F13 İngilizce'de aynı rakamlar, Türkçe kalan yok", told.every((x) => x && !/[çğıöşüÇĞİÖŞÜ]/.test(x)) && told[0].startsWith(`Funded account earnings $${cash(want.earned).slice(0, -2)}`) && /Your earnings \$/.test(told[2]), JSON.stringify(told));
  await send("Page.navigate", { url: `${BASE}/grafik?lang=tr` }); await sleep(3000);

  // On a phone the page of positions has it too, and nothing sticks out.
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await js(`document.querySelector('.mn-btn[data-group="positions"]').click()`);
  const phone = await until(() => text(".pz-limits"), (x) => /Kazancın/.test(x));
  const wide = [];
  for (const [name, path] of [["Pozisyonlar", ""], ["İstatistik", "/journal/istatistik"], ["Denemeler", "/journal/denemeler"], ["Pano", "/pano"]]) {
    if (path) { await go(path); await sleep(900); }
    const out = await js(`[...document.querySelectorAll('body *')].filter((n) => n.getClientRects().length && n.getBoundingClientRect().right > innerWidth + 1 && !n.closest('.bk-wide, svg, #bk-accounts, .ticker, [hidden]') && !(() => { for (let p = n.parentElement; p && p !== document.body; p = p.parentElement) if (/auto|scroll|hidden/.test(getComputedStyle(p).overflowX)) return true; })()).slice(0, 3).map((n) => n.className || n.tagName).join()`);
    if (out) wide.push(`${name}: ${out}`);
    await shot(`funded_phone_${name}`);
  }
  check("F14 telefonda kazancın ve taşmayan sayfalar", phone.includes(`Kazancın ${cash(want.earned)}`) && !wide.length, JSON.stringify({ phone, wide }));
  await send("Emulation.clearDeviceMetricsOverride");

  // Its limit closes it. That is no failed test, and what was paid stays paid.
  await go("/grafik"); await sleep(800);
  const lost = await dealThat(postJSON, view, false, 420, 1e6);
  v = await until(view, (x) => x.account.state !== "open", 150e3, 700);
  const end = await until(() => text("#dd-trial"), (x) => /^Kapandı/.test(x));
  check("F15 limit dolunca kapandı, ödenen duruyor", lost.status === 200 && v.account.state === "failed" && v.failed === 0 && v.passed === 1 && /^Kapandı/.test(end) && /Kazancın 120\.00 \$/.test(end), `${end} | ${JSON.stringify(v.account).slice(0, 200)}`);
  await go("/journal/denemeler");
  const closed = await until(tiles, (x) => /Süren 0/.test(x)), word = await js(`[...document.querySelectorAll('.tr-row')].map((r) => r.querySelector('.bk-flag').textContent).join()`);
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(FUNDED)}))`); await go("/journal/istatistik");
  const shut = await until(() => text("#bk-funded"), (x) => /Hesap kapandı/.test(x));
  check("F16 kapanınca Kalan yine 0, kazanç yalnız ödenen", /^Geçen 1 .*\| Kalan 0 .*Fonlanmıştan kazancın 120\.00 \$/.test(closed) && word === "kapandı,geçti" && shut.startsWith("Fonlanmış hesap kazancı 120.00 $ 150.00 $ kârdan sana düşen"), JSON.stringify({ closed, word, shut }));
  await shot("funded_closed");

  // The suites after this one find a free demo, as it did.
  await postJSON("/api/demo/reset", { balance: 100000 });
  check("F17 konsolda hata yok", issues.filter((x) => !/^http 400|status of 400|favicon/.test(x)).length === 0, JSON.stringify(issues.slice(0, 4)));
} catch (e) {
  check("beklenmedik hata", false, e.stack || String(e));
  await shot("funded_error").catch(() => {});
}
print(issues);
b.close();
process.exit(0);
