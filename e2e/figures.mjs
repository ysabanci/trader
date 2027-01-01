// e2e_figures: one demo, one figure. After every step — trades closed, a part taken, a
// trade deleted from the Journal, the demo started over — Pano, the Journal's tab,
// calendar, day, list and statistics say what the demo itself has made; a trade held
// overnight stands on the day it closed, and nothing written by hand mixes with a demo.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, shot, load, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const postJSON = (path, body = {}) => api(path, { method: "POST", body: JSON.stringify(body) });
const view = async () => (await api("/api/demo")).body;
const go = (path) => js(`import('@/core.js').then((m) => m.goTo(${JSON.stringify(path)}))`);
const near = (a, b) => typeof a === "number" && Math.abs(a - b) < 0.011;
const until = async (read, ok, ms = 5000) => { let v; for (const end = Date.now() + ms; Date.now() < end; await sleep(120)) { v = await read().catch(() => null); if (v && ok(v)) break; } return v; };
const N = `const num = (n) => { const m = n && n.textContent.replace(/−/g, '-').replace(/,/g, '').match(/-?\\d+(\\.\\d+)?/); return m ? Number(m[0]) : null; };`;
const SYM = "binance:BTCUSDT";
const day = (d = 0) => new Date(Date.now() + 3 * 3600e3 + d * 86400e3).toISOString().slice(0, 10); // in Istanbul

// What a page says the account has made today, each read where it is written.
const PAGES = {
  "Journal sekmesi": ["/journal", (a) => `num([...document.querySelectorAll('#bk-accounts .bk-acct')].find((b) => b.dataset.account === ${a})?.querySelector('small [data-money]'))`],
  "takvimde bugün": ["/journal", () => `num(document.querySelector('.cal-d[data-date="${day()}"] .cd-pnl'))`],
  "ayın toplamı": ["/journal", () => `num(document.querySelector('.cal .bk-kpi b'))`],
  "günün sayfası": [`/journal/${day()}`, () => `num(document.querySelector('#dj-kpis .bk-kpi b'))`],
  "listenin toplamı": ["/journal/liste", () => `(() => { const at = [...document.querySelectorAll('.bk-list thead th')].findIndex((x) => x.textContent === 'K/Z');
    return [...[...document.querySelectorAll('#bk-list-body tr.bk-row')].map((r) => r.children[at]), ...document.querySelectorAll('#bk-list-gone td[data-c="pnl"]')].reduce((s, n) => s + (num(n) || 0), 0); })()`],
  "İstatistik K/Z": ["/journal/istatistik", () => `num(document.querySelector('#bk-stats-kpis .bk-kpi b'))`],
  "İstatistik bakiyesi": ["/journal/istatistik", () => `num([...document.querySelectorAll('.bk-kv')].find((x) => x.firstChild.textContent === 'Güncel bakiye')?.querySelector('b'))`],
};
// everywhere is the pages that do not say want, with what they say: each is given as
// long as it takes to be drawn.
async function everywhere(account, start, want) {
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(account)}))`);
  const said = {};
  let at = "";
  for (const [name, [path, read]] of Object.entries(PAGES)) {
    if (path !== at) { await go(path); at = path; }
    const base = name === "İstatistik bakiyesi" ? start : 0;
    const v = await until(() => js(`(() => { ${N} return { v: ${read(JSON.stringify(account))} }; })()`), (x) => near(x.v, want + base), 3500);
    if (!near(v?.v, want + base)) said[name] = v?.v ?? null;
  }
  return said;
}
// pano is what it says of the demo in front: its worth without what is open, today's, and
// where its line ends.
const pano = async (ok) => { await go("/pano"); return until(() => js(`(() => { ${N} const fig = (k) => num([...document.querySelectorAll('.home-hero .home-fig')].find((x) => x.textContent.startsWith(k))?.querySelector('b'));
  return { name: document.querySelector('.hh-name')?.textContent, worth: num(document.querySelector('.hh-value')), open: fig('Açık K/Z'), today: fig('Bugün'), line: document.querySelector('.hh-line [aria-label]')?.getAttribute('aria-label') }; })()`), ok); };

try {
  await load(SYM, "15m", 3000);
  let v = await view();
  for (const o of v.pending || []) await api(`/api/demo/orders/${o.id}`, { method: "DELETE" });
  for (const p of v.positions) await postJSON(`/api/demo/positions/${p.id}/close`);
  await postJSON("/api/demo/reset", { balance: 20000 });
  v = await view();
  const START = 20000, name = v.account.name, id = v.account.id;
  const deal = async (side, lots) => (await postJSON("/api/demo/orders", { symbol: SYM, side, type: "market", lots })).body;
  // A trade closed where it was opened has made nothing to compare: the price moves first.
  const moves = (from) => until(async () => ({ by: Math.abs((await api(`/api/quote?symbol=${SYM}`)).body.price - from) }), (x) => x.by > 5, 20e3);

  // Two trades over, and half of a third.
  const [a1, a2, a3] = [await deal("long", 0.4), await deal("short", 0.3), await deal("long", 0.2)];
  await moves(a1.entry);
  await postJSON(`/api/demo/positions/${a1.id}/close`); await moves(a2.entry); await postJSON(`/api/demo/positions/${a2.id}/close`);
  await postJSON(`/api/demo/positions/${a3.id}/close`, { lots: 0.1 });
  v = await view();
  let made = v.account.balance - START;
  check("F1 iki kapanan ve yarısı alınan işlem: bakiye değişti, biri açık", Math.abs(made) > 0.5 && v.positions.length === 1, JSON.stringify(v.account).slice(0, 160));
  let off = await everywhere(name, START, made);
  check("F2 her sayfa demonun yaptığını yazıyor", !Object.keys(off).length, JSON.stringify({ made, off }));
  await go(`/journal/${day()}`);
  const part = await until(() => js(`[...document.querySelectorAll('.bk-gone')].map((n) => n.innerText.replace(/\\s+/g, ' ')).join(' | ')`), (x) => /alınan/.test(x));
  check("F3 açık işlemden alınan kısım günde ayrı satır", /^Açık işlemden alınan kısım [+−]?\d/.test(part), part);
  const flat = (x) => Math.abs(x.worth - x.open - START - made) < 0.05;
  let p = await pano((x) => near(x.today, made) && flat(x));
  check("F4 Pano: bugün, bakiye", near(p.today, made) && flat(p), JSON.stringify({ made, p }));

  // One deleted from the Journal: gone from the list, its money still in every sum, at
  // once and after the server has it.
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(name)}))`); await go("/journal/liste");
  const rows = () => js(`document.querySelectorAll('#bk-list-body tr.bk-row').length`);
  await until(async () => ({ n: await rows() }), (x) => x.n === 3);
  await js(`[...document.querySelectorAll('#bk-list-body tr.bk-row')].at(-1).click()`); await sleep(300);
  await js(`document.querySelector('#bk-panel .bk-del').click()`); await sleep(300);
  const cut = await js(`({ rows: document.querySelectorAll('#bk-list-body tr.bk-row').length, line: document.querySelector('#bk-list-gone')?.innerText.replace(/\\s+/g, ' '), toast: document.getElementById('toast').textContent })`);
  check("F5 silinen işlem listeden çıktı, parası tek satırda", cut.rows === 2 && /Journal'dan silinen 1 işlem [+−]\d/.test(cut.line) && /demonun bakiyesi aynı/.test(cut.toast), JSON.stringify(cut));
  await shot("figures_list");
  await sleep(5400);
  const kept = (await api("/api/journal")).body.filter((t) => t.account === name);
  check("F6 sunucuda da silindi, toplamı duruyor", kept.filter((t) => !t.gone).length === 2 && near(kept.reduce((s, t) => s + (t.pnl || 0), 0), made), JSON.stringify(kept.map((t) => [t.gone, t.pnl])));
  off = await everywhere(name, START, made);
  check("F7 silinenden sonra da her sayfa aynı", !Object.keys(off).length, JSON.stringify({ made, off }));

  // The rest of the third closed: its part is the trade's own now.
  await postJSON(`/api/demo/positions/${a3.id}/close`);
  made = (await view()).account.balance - START;
  off = await everywhere(name, START, made);
  p = await pano((x) => near(x.worth, START + made) && /→/.test(x.line || "")); // the line is drawn a moment after the page
  check("F8 hepsi kapanınca her sayfa, Pano'nun çizgisi de aynı", !Object.keys(off).length && near(p.worth, START + made) && near(p.today, made) && p.line?.replace(/,/g, "").includes(`→ ${(START + made).toFixed(2)}`), JSON.stringify({ made, off, p }));

  // Written by hand under a demo's name it is an account of its own; held overnight it
  // stands on the day it closed.
  const at = (d, h) => `${day(d)}T${h}:00:00+03:00`;
  const hand = await postJSON("/api/journal", { symbol: "EURUSD", side: "long", entryTime: at(-2, "22"), entryPrice: 1.1, exitTime: at(-1, "09"), exitPrice: 1.12, outcome: "manual", lots: 1, pnl: 77, account: name });
  check("F9 elle yazılan işlem demoya karışmıyor", hand.body.account === `${name} (Journal)`, JSON.stringify(hand.body).slice(0, 160));
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(name + " (Journal)")}))`); await go("/journal/liste");
  const night = await until(() => js(`(() => { const r = document.querySelectorAll('#bk-list-body tr.bk-row'), d = r[0].children[0]; return { n: r.length, date: d.textContent, tip: d.title || d.dataset.tip || '' }; })()`), (x) => x.n === 1);
  await go(`/journal/${day(-1)}`);
  const closed = await until(() => js(`(() => { ${N} return { v: num(document.querySelector('#dj-kpis .bk-kpi b')), cards: document.querySelectorAll('.dj-card').length }; })()`), (x) => x.v === 77);
  await go(`/journal/${day(-2)}`); await sleep(300);
  const opened = await js(`document.querySelectorAll('.dj-card').length`);
  check("F10 geceye taşınan işlem kapandığı günde, açılışı ipucunda", closed.v === 77 && closed.cards === 1 && opened === 0 && / 09:00$/.test(night.date) && /^Açılış .* 22:00$/.test(night.tip), JSON.stringify({ night, closed, opened }));
  off = await everywhere(name, START, made);
  check("F11 demonun rakamları elle yazılandan etkilenmedi", !Object.keys(off).length, JSON.stringify({ made, off }));

  // Started over: a demo with a name and a balance of its own, beside the old one's.
  const again = await postJSON("/api/demo/reset", { balance: 5000 });
  const one = await deal("long", 0.05); await moves(one.entry); await postJSON(`/api/demo/positions/${one.id}/close`);
  v = await view();
  const fresh = v.account.balance - 5000;
  check("F12 baştan başlayan demo ayrı adla", again.status === 200 && v.account.id !== id && v.account.name !== name && /^Demo #\d+$/.test(v.account.name), v.account.name);
  p = await pano((x) => near(x.worth, 5000 + fresh));
  check("F13 Pano yalnız yenisini sayıyor ve adını yazıyor", near(p.worth, 5000 + fresh) && near(p.today, fresh) && p.name === v.account.name.replace("Demo", "Serbest demo"), JSON.stringify({ fresh, p }));
  const both = [await everywhere(v.account.name, 5000, fresh), await everywhere(name, START, made)];
  check("F14 eskisi ve yenisi kendi rakamlarıyla", both.every((x) => !Object.keys(x).length), JSON.stringify({ fresh, made, both }));
  await go("/journal"); await sleep(400);
  const tabs = await js(`(() => { ${N} const t = [...document.querySelectorAll('#bk-accounts .bk-acct')]; const of = (b) => num(b.querySelector('small [data-money]')) || 0; return { total: of(t[0]), sum: t.slice(1).reduce((s, b) => s + of(b), 0), names: t.map((b) => b.innerText.replace(/\\s+/g, ' ').trim()) }; })()`);
  const nameless = (await api("/api/journal")).body.filter((t) => !t.account && t.book !== "backtest").reduce((s, t) => s + (t.pnl || 0), 0);
  check("F15 Toplam, hesapların toplamı", Math.abs(tabs.total - tabs.sum - nameless) < 0.03, JSON.stringify(tabs));
  await shot("figures_tabs");
  // An ended demo leaves the Journal with the last trade kept of it, and Toplam with it.
  await js(`import('@/book.js').then((m) => m.bookAccount(${JSON.stringify(name)}))`); await go("/journal/liste");
  const drop = async (n) => { await until(async () => ({ n: await rows() }), (x) => x.n === n); await js(`document.querySelector('#bk-list-body tr.bk-row').click()`); await sleep(200); await js(`document.querySelector('#bk-panel .bk-del').click()`); await sleep(200); };
  const now = () => js(`(() => { ${N} return { toast: document.getElementById('toast').textContent, total: num(document.querySelector('#bk-accounts .bk-acct small [data-money]')), lines: document.querySelectorAll('#bk-list-gone tr').length }; })()`);
  await drop(2); await drop(1);
  const out = await now();
  await js(`document.querySelector('#toast button').click()`); await sleep(300);
  const back = await now();
  await drop(1); await sleep(5400);
  const rest = (await api("/api/journal")).body.filter((t) => t.account === name).length;
  check("F15b biten demo son işlemiyle Journal'dan çıkıyor, Geri al geri getiriyor", /Journal'dan çıktı/.test(out.toast) && !out.lines && Math.abs(out.total - (tabs.total - made)) < 0.02 && back.lines === 1 && near(back.total, tabs.total) && rest === 0, JSON.stringify({ out, back, rest, tabs: tabs.total, made }));
  await api(`/api/journal/${hand.body.id}`, { method: "DELETE" });
  // The suites after this one find a free demo, as it did.
  await postJSON("/api/demo/reset", { balance: 100000 });
  check("F16 konsolda hata yok", !issues.filter((x) => !/favicon/.test(x)).length, JSON.stringify(issues.slice(0, 3)));
} catch (e) {
  check("beklenmedik hata", false, e.stack || String(e));
  await shot("figures_error").catch(() => {});
}
print(issues);
b.close();
process.exit(0);
