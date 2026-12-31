// journal_calendar: the Journal's month and a day's page — each day what it
// made with its flags, the week's total, the month's strip; a day opens its
// page, fitting the screen, its trades as cards that save as the sheet does;
// a new trade lands on that day; and the workbook downloads.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, send, shot, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
// Türkiye time → the instant the journal stores.
const at = (date, time) => new Date(Date.parse(`${date}T${time}:00Z`) - 3 * 3600e3).toISOString();
const july = (t) => t.book !== "backtest" && t.entryTime >= "2026-06-30T21:00:00Z" && t.entryTime < "2026-07-31T21:00:00Z";
const ours = async () => ((await api("/api/journal")).body || []).filter(july);
const text = (sel) => js(`document.querySelector(${JSON.stringify(sel)})?.textContent.trim() ?? null`);
const kpis = () => js(`[...document.querySelectorAll('#bk-body .bk-kpi')].map((k) => k.querySelector('span').textContent + '=' + k.querySelector('b').textContent + (k.querySelector('small') ? ' (' + k.querySelector('small').textContent + ')' : ''))`);
const cell = (date) => js(`(() => { const c = document.querySelector('.cal-d[data-date="${date}"]'); return c ? { cls: c.className, pnl: c.querySelector('.cd-pnl')?.textContent || '', sub: c.querySelector('.cd-sub')?.textContent || '', flags: c.querySelector('.cd-flags').textContent } : null; })()`);
const fits = () => js(`(() => { const body = document.getElementById('bk-body'); const r = body.getBoundingClientRect(); return { sideways: body.scrollWidth - body.clientWidth, bottom: Math.round(r.bottom), vh: innerHeight }; })()`);

try {
  for (const t of await ours()) await api(`/api/journal/${t.id}`, { method: "DELETE" });
  const before = (await api("/api/book/settings")).body;
  const limit = before.startBalance * before.dailyLimit;
  const mk = (date, time, pnl, extra = {}) => api("/api/journal", { method: "POST", body: JSON.stringify({
    symbol: "BTCUSDT", side: "long", entryTime: at(date, time), entryPrice: 100, stopPrice: 99, riskUsd: 10, pnl, account: "E2E", ...extra }) });
  await mk("2026-07-07", "10:00", 20);
  await mk("2026-07-07", "15:00", -10, { rulesOk: "Hayır" });
  await mk("2026-07-09", "11:00", 30, { lesson: "sabırlı bekledim" });
  await mk("2026-07-14", "16:00", -(limit + 100));

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1200);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(400);
  // The Journal opens on the account last traded (another suite's, here);
  // this one's trades are E2E's.
  await js(`document.querySelector('#bk-accounts [data-account="E2E"]').click()`); await sleep(400);
  await js(`document.querySelector('#bk-mode button[data-mode="calendar"]').click()`); await sleep(600);
  // To July 2026.
  for (let i = 0; i < 24 && (await text(".cal-title")) !== "Temmuz 2026"; i++) {
    await js(`document.querySelector('.cal-nav[aria-label="Önceki ay"]').click()`); await sleep(150);
  }
  const heads = await js(`[...document.querySelectorAll('.cal-dow')].map((d) => d.textContent).join(',')`);
  check("C1 Temmuz 2026 takvimi, Pzt–Paz + Hafta", (await text(".cal-title")) === "Temmuz 2026" && heads === "Pzt,Sal,Çar,Per,Cum,Cmt,Paz,Hafta", heads);

  const total = 20 - 10 + 30 - (limit + 100);
  const k = await kpis();
  const usd = (v) => `${v > 0 ? "+" : "−"}${Math.abs(v).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} $`;
  check("C2 ay şeridi: K/Z, kazanma oranı 50%, en iyi/kötü gün", k[0] === `Ay K/Z=${usd(total)}` && k[2].startsWith("Kazanma oranı=50% (4 işlem · 2K / 2Z") &&
    k[3].startsWith("En iyi gün=+30.00 $") && k[4].startsWith(`En kötü gün=${usd(-(limit + 100))}`), JSON.stringify(k));

  const d7 = await cell("2026-07-07"), d9 = await cell("2026-07-09"), d14 = await cell("2026-07-14");
  check("C3 gün hücreleri: K/Z, R, işlem; ! kural, ✎ not", d7.pnl === "+10.00 $" && d7.sub === "+1.00R · 2 işlem" && d7.flags.includes("!") && /\bpos\b/.test(d7.cls) && d9.flags.includes("✎"),
    JSON.stringify({ d7, d9 }));
  check("C4 günlük limiti aşan gün kırmızı çerçeveli", /\bbreach\b/.test(d14.cls) && /\bneg\b/.test(d14.cls), JSON.stringify(d14));
  const week = await js(`[...document.querySelectorAll('.cal-w')].map((w) => w.textContent)`);
  check("C5 hafta toplamı (6–12 Temmuz): +40.00 $", week.some((w) => w.startsWith("+40.00 $") && w.includes("3 işlem")), JSON.stringify(week));
  const marks = await js(`(() => {
    const m = (n) => n ? getComputedStyle(n, '::before').content : 'yok';
    const k = [...document.querySelectorAll('#bk-body .bk-kpi > b')];
    return { best: m(k[3]), worst: m(k[4]), rate: m(k[2]), d7: m(document.querySelector('.cal-d[data-date="2026-07-07"] .cd-pnl')),
      d14: m(document.querySelector('.cal-d[data-date="2026-07-14"] .cd-pnl')), tip: k[2].getAttribute('title') || k[2].dataset.tip || '' };
  })()`);
  check("C14 yön renkle birlikte ▲/▼ ile de veriliyor; değer formülünü söylüyor",
    marks.best.includes("▲") && marks.worst.includes("▼") && marks.d7.includes("▲") && marks.d14.includes("▼") && marks.rate === "none" && marks.tip.includes("kazanç ÷ (kazanç + zarar)"),
    JSON.stringify(marks));
  let f = await fits();
  check("C6 takvim ekrana sığıyor, yana kaymıyor", f.sideways <= 0 && f.bottom <= f.vh, JSON.stringify(f));
  await shot("journal_calendar");

  // The day's page.
  await js(`document.querySelector('.cal-d[data-date="2026-07-07"]').click()`); await sleep(600);
  const cards = await js(`document.querySelectorAll('#bk-body .dj-card').length`);
  let dk = await kpis();
  check("C7 gün sayfası: başlık, 2 kart, günün K/Z ve işlemleri", (await text(".cal-title")) === "7 Temmuz 2026 Salı" && cards === 2 &&
    dk[0] === "Günün K/Z=+10.00 $" && dk[2] === "İşlemler=2 (1K / 1Z)", `${await text(".cal-title")} · ${cards} · ${JSON.stringify(dk)}`);
  const alarm = await js(`!!document.querySelectorAll('#bk-body .dj-card')[1].querySelector('.dj-f[data-k="rulesOk"].bk-alarm')`);
  f = await fits();
  check("C8 gün sayfası yana kaymıyor, ekrana sığıyor; kural bozulan alan işaretli", f.sideways <= 0 && f.bottom <= f.vh && alarm, JSON.stringify({ ...f, alarm }));
  await shot("journal_day");

  // A card saves as the sheet does, and the day's strip follows.
  // A saved trade reads first; Düzenle makes it the form.
  const readFirst = await js(`(() => { const c = document.querySelectorAll('#bk-body .dj-card')[1]; return { read: c.classList.contains('dj-read'), inputs: c.querySelectorAll('input, select').length, edit: c.querySelector('.dj-edit')?.textContent }; })()`);
  check("C8b gün kartı okuma modunda açılır, Düzenle düğmesi var", readFirst.read && readFirst.inputs === 0 && readFirst.edit === "Düzenle", JSON.stringify(readFirst));
  await js(`document.querySelectorAll('#bk-body .dj-card')[1].querySelector('.dj-edit').click()`); await sleep(300);
  await js(`(() => { const i = document.querySelectorAll('#bk-body .dj-card')[1].querySelector('.dj-f[data-k="pnl"] input'); i.value = '-5'; i.dispatchEvent(new Event('change', { bubbles: true })); })()`);
  await sleep(900);
  dk = await kpis();
  const saved = (await ours()).find((t) => t.rulesOk === "Hayır");
  check("C9 kartta K/Z değişti: kaydedildi, gün +15.00 $", saved?.pnl === -5 && dk[0] === "Günün K/Z=+15.00 $", `${saved?.pnl} · ${dk[0]}`);
  await js(`document.querySelectorAll('#bk-body .dj-card')[1].querySelector('.dj-edit').click()`); await sleep(300);
  const back = await js(`(() => { const c = document.querySelectorAll('#bk-body .dj-card')[1]; return { read: c.classList.contains('dj-read'), alarm: !!c.querySelector('.dj-f[data-k="rulesOk"].bk-alarm') }; })()`);
  check("C9b Bitti okuma moduna döndürür", back.read && back.alarm, JSON.stringify(back));

  // A new trade on this day.
  await js(`document.getElementById('bk-new').click()`); await sleep(500);
  const draftDate = await js(`document.querySelector('#bk-body .dj-card.bk-draft [data-k="date"] input')?.value`);
  const fill = async (k, v) => { await js(`(() => { const i = document.querySelector('#bk-body .dj-card.bk-draft [data-k="${k}"] input, #bk-body .dj-card.bk-draft [data-k="${k}"] select'); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(400); };
  await fill("symbol", "ETHUSDT"); await fill("side", "Short"); await fill("entryPrice", "2500");
  await sleep(600);
  const eth = (await ours()).find((t) => t.symbol === "ETHUSDT");
  const cards3 = await js(`document.querySelectorAll('#bk-body .dj-card:not(.bk-draft)').length`);
  check("C10 + İşlem bu güne taslak açtı, kaydedildi", draftDate === "2026-07-07" && eth && eth.entryTime.startsWith("2026-07-0") && cards3 === 3, `${draftDate} · ${eth?.entryTime} · ${cards3}`);

  await js(`document.querySelector('.cal-nav[aria-label="Önceki gün"]').click()`); await sleep(400);
  const prev = await text(".cal-title");
  await js(`[...document.querySelectorAll('#bk-body .dj-head button')].find((x) => x.textContent.startsWith('← Takvim')).click()`); await sleep(500);
  check("C11 önceki gün ve takvime dönüş", prev === "6 Temmuz 2026 Pazartesi" && (await text(".cal-title")) === "Temmuz 2026", `${prev} · ${await text(".cal-title")}`);

  // The workbook.
  const x = await js(`fetch('/api/book/export').then(async (r) => { const b = new Uint8Array(await r.arrayBuffer()); return { s: r.status, type: r.headers.get('content-type'), cd: r.headers.get('content-disposition'), pk: b[0] === 0x50 && b[1] === 0x4b, n: b.length }; })`);
  check("C12 Excel'e aktar: xlsx dosyası iniyor", x.s === 200 && x.pk && /spreadsheetml/.test(x.type) && /Trade_Journal_\d{4}-\d{2}-\d{2}\.xlsx/.test(x.cd) && x.n > 1000, JSON.stringify(x));
  // The head at a laptop's width: one line for every label, the Excel
  // workbook behind one button, no count over the month.
  await send("Emulation.setDeviceMetricsOverride", { width: 900, height: 800, deviceScaleFactor: 2, mobile: false }); await sleep(600);
  const head = await js(`(() => {
    // Lines of text: the text's own boxes, tops more than 4 px apart (a bordered neighbour sits a pixel lower
    // on the same line). Only text: a fixed-height button's box starts above its centred label.
    const lines = (n) => {
      const tops = [];
      const w = document.createTreeWalker(n, NodeFilter.SHOW_TEXT);
      for (let t = w.nextNode(); t; t = w.nextNode()) {
        if (!t.textContent.trim()) continue;
        const r = document.createRange(); r.selectNodeContents(t);
        for (const x of r.getClientRects()) if (x.width > 1) tops.push(x.top);
      }
      tops.sort((a, b) => a - b);
      return tops.filter((t, i) => i === 0 || t - tops[i - 1] > 4).length;
    };
    const items = [...document.querySelectorAll('.bk-head .bk-tab, .bk-head .panel-tools > *')].filter((n) => !n.hidden && n.offsetParent && n.tagName !== 'SELECT');
    return { two: items.filter((n) => lines(n) > 1).map((n) => n.textContent.trim()), count: document.getElementById('bk-count').hidden, excel: !document.getElementById('bk-excel').hidden };
  })()`);
  check("C13 başlık sade (900 px): Excel tek düğme, sayaç takvimde yok, hiçbir etiket iki satır değil", head.excel && head.count && head.two.length === 0, JSON.stringify(head));
  await js(`(() => { for (const n of document.querySelectorAll("*")) if (n.scrollTop) n.scrollTop = 0; scrollTo(0, 0); })()`); await sleep(200);
  await shot("journal_head_900");

  // İstatistik opens on the balance chart: three trading days, a column each
  // (two up, the 14th down through the daily limit), the limits named.
  await js(`document.querySelector('#bk-accounts [data-account="E2E"]').click()`); await sleep(400);
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(700);
  const bc = await js(`(() => { const c = document.querySelector('.bc-card'); if (!c) return null;
    return { svg: !!c.querySelector('svg.bc-svg'), up: c.querySelectorAll('.bc-up').length, down: c.querySelectorAll('.bc-down').length,
      refs: [...c.querySelectorAll('.bc-ref-t')].map((t) => t.textContent), first: c.querySelector('.bc-card .bc-host') !== null && c === document.querySelector('.bk-stats').firstElementChild }; })()`);
  check("C15 istatistikte bakiye grafiği: 3 gün, 2 yukarı 1 aşağı sütun, limitler adlı", bc && bc.svg && bc.first && bc.up === 2 && bc.down === 1 &&
    ["Başlangıç", "Günlük limit", "Drawdown limiti"].every((r) => bc.refs.includes(r)), JSON.stringify(bc));
  const tipText = await js(`(() => { const h = document.querySelector('.bc-card .bc-hit'); const r = h.getBoundingClientRect();
    h.dispatchEvent(new PointerEvent('pointermove', { clientX: r.right - 3, clientY: r.top + 40, bubbles: true }));
    const t = document.querySelector('.bc-card .bc-tip'); return t.hidden ? '' : t.textContent; })()`);
  check("C16 üzerine gelince son günün kutusu: tarih, bakiye, günün kaybı, DD", /14 Temmuz 2026/.test(tipText) && /Bakiye/.test(tipText) && /Gün −/.test(tipText) && /Drawdown −\d/.test(tipText), tipText);
  await shot("journal_balance_chart");

  // Pano is the way in: the trades that ended last, each to its card, and a day of
  // the balance line to its page. This account's is the last trade of all, for once.
  {
    const now = Date.now(), iso = (ms) => new Date(ms).toISOString(), made = [];
    const add = async (o) => { const r = await api("/api/journal", { method: "POST", body: JSON.stringify({ symbol: "ETHUSDT", side: "short", entryPrice: 100, stopPrice: 101, account: "E2E", ...o }) }); made.push(r.body.id ?? r.body.trade?.id); };
    await add({ entryTime: iso(now - 30 * 3600e3), exitTime: iso(now - 60e3), exitPrice: 95, outcome: "manual", pnl: 250 });
    await add({ entryTime: iso(now - 50 * 60e3), exitTime: iso(now - 40 * 60e3), exitPrice: 101, outcome: "stop", pnl: -40 });
    await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(2500);
    const pano = await js(`(() => { const c = [...document.querySelectorAll('.home-card')].find((x) => x.querySelector('h3').textContent === 'Son işlemler');
      return { rows: [...c.querySelectorAll('.home-row')].map((r) => r.innerText.replace(/\\s+/g, ' ')), whose: document.querySelector('.hh-name').textContent,
        today: [...document.querySelectorAll('.home-fig')].find((x) => x.textContent.startsWith('Bugün')).querySelector('b').textContent }; })()`);
    await shot("pano_last");
    const over = new Date(now - 60e3 + 3 * 3600e3).getUTCDate() === new Date(now + 3 * 3600e3).getUTCDate();
    check("C18 Pano'da son biten önce; Bugün kapanışa göre, dünden kalanı da sayıyor", pano.whose === "E2E" && /^Short ETHUSDT \d\d:\d\d \+250\.00 \$$/.test(pano.rows[0]) && /−40\.00 \$$/.test(pano.rows[1]) && pano.rows.length >= 2 && pano.rows.length <= 5
      && (!over || /^(\+210|\+250)\.00 \$$/.test(pano.today)), JSON.stringify(pano));
    await js(`[...document.querySelectorAll('.home-card')].find((x) => x.querySelector('h3').textContent === 'Son işlemler').querySelector('.home-link').click()`); await sleep(1200);
    const card = await js(`({ path: location.pathname, acct: document.querySelector('#bk-accounts .on')?.dataset.account, sel: document.querySelector('#bk-list-body tr.sel')?.innerText.replace(/\\s+/g, ' ') })`);
    check("C19 satır Journal'daki kartını açıyor, o hesapta", card.path === `/journal/liste/${made[0]}` && card.acct === "E2E" && /ETHUSDT/.test(card.sel || ""), JSON.stringify(card));
    await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(1500);
    await js(`document.querySelector('.hh-ranges [data-range=""]').click()`); await sleep(600);
    const spot = await js(`(() => { const r = document.querySelector('.hh-line .bc-hit').getBoundingClientRect(); return [r.right - 6, r.top + r.height / 2]; })()`);
    await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: spot[0], y: spot[1] }); await sleep(300);
    const tip = await js(`({ text: document.querySelector('.hh-line .bc-tip').innerText.replace(/\\s+/g, ' '), hand: document.querySelector('.hh-line .bc-hit').style.cursor })`);
    for (const [type, buttons] of [["mousePressed", 1], ["mouseReleased", 0]]) await send("Input.dispatchMouseEvent", { type, x: spot[0], y: spot[1], button: "left", buttons, clickCount: 1 });
    await sleep(1200);
    const day = await js(`({ path: location.pathname, cards: document.querySelectorAll('.dj-card').length })`);
    check("C20 çizgide bir güne basmak o günün sayfasını açıyor; ipucu söylüyor", /işlemleri aç ›$/.test(tip.text) && tip.hand === "pointer" && /^\/journal\/\d{4}-\d\d-\d\d$/.test(day.path) && day.cards > 0, JSON.stringify({ tip, day }));
    for (const id of made) await api(`/api/journal/${id}`, { method: "DELETE" });
    await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(600);
  }

  // A day whose only trade is still open has no result, not a zero one.
  await api("/api/journal", { method: "POST", body: JSON.stringify({ symbol: "BTCUSDT", side: "long", entryTime: at("2026-07-21", "10:00"), entryPrice: 100, stopPrice: 99, outcome: "open", account: "E2E" }) });
  await js(`import('@/book.js').then((m) => m.loadBook())`); await sleep(600);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(400);
  for (let i = 0; i < 24 && (await text(".cal-title")) !== "Temmuz 2026"; i++) {
    await js(`document.querySelector('.cal-nav[aria-label="Önceki ay"]')?.click()`); await sleep(150);
  }
  const d21 = await cell("2026-07-21");
  check("C17 yalnız açık işlemi olan gün 'açık' yazıyor, 0R değil", d21?.pnl === "açık" && d21.sub === "1 işlem", JSON.stringify(d21));
} catch (err) {
  check("betik", false, err.message);
} finally {
  for (const t of await ours().catch(() => [])) await api(`/api/journal/${t.id}`, { method: "DELETE" });
}
print(issues);
b.close();
