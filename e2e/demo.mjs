// e2e_demo: the demo account in the browser — the switch, the sell/buy
// buttons, the ticket, a market position with its lines, dragging its stop,
// the right-click limit, dragging that order, cancelling and closing, and
// the journal record.
import { open, tally, sleep, closing, answer } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, send, shot, MOD, load, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);

try {
  await load("binance:BTCUSDT", "15m", 6000);

  // A clean account: close what is open, then reset.
  let v = (await api("/api/demo")).body;
  for (const p of v?.positions || []) await api(`/api/demo/positions/${p.id}/close`, { method: "POST", body: "{}" });
  const rs = await api("/api/demo/reset", { method: "POST", body: JSON.stringify({ balance: 100000 }) });
  check("D1 hesap 100.000 ile sıfırlandı", rs.status === 200 && rs.body.balance === 100000, JSON.stringify(rs.body).slice(0, 120));

  await js(`localStorage.setItem('demo.on','0')`);
  await js(`document.getElementById('btn-demo').click()`); await sleep(1200);
  const shown = await js(`({ dock: !document.getElementById('demo-dock').hidden, quick: !document.getElementById('demo-quick').hidden,
    bid: document.getElementById('dq-bid').textContent, ask: document.getElementById('dq-ask').textContent,
    figs: document.getElementById('dd-figs').textContent.replace(/\\s+/g,' ').trim() })`);
  check("D2 panel ve AL/SAT görünüyor", shown.dock && shown.quick, JSON.stringify(shown));
  check("D3 AL/SAT fiyatlı", /\d/.test(shown.bid) && /\d/.test(shown.ask), `${shown.bid} / ${shown.ask}`);
  check("D4 bakiye satırı", /Bakiye 100[.,]000/.test(shown.figs), shown.figs);

  // The ticket: buy 0.1 with a stop 600 below and a target 1200 above.
  await js(`document.getElementById('dq-buy').click()`); await sleep(500);
  const ask = await js(`(${MOD("core.js")}).then((m) => { const q = m.quotes.get('binance:BTCUSDT'); return q.ask > 0 ? q.ask : q.price; })`);
  await js(`(() => { const t = document.getElementById('demo-ticket');
    const set = (id, v) => { const i = t.querySelector(id); i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); };
    set('#dt-lots', '0.1'); set('#dt-stop', '${Math.round(ask - 600)}'); set('#dt-target', '${Math.round(ask + 1200)}'); })()`);
  await sleep(700);
  const tk = await js(`({ go: document.getElementById('dt-go').textContent, read: document.getElementById('dt-read').textContent })`);
  check("D5 bilet: AL 0.1 piyasa", /AL 0\.1 · piyasa/.test(tk.go), tk.go);
  check("D6 bilet: SL ve TP'de tutar, R", /SL'de −\d/.test(tk.read) && /TP'de \+\d/.test(tk.read) && /R (1\.9|2\.[01])/.test(tk.read), tk.read);
  // One percent of 100,000 is 1,000 $, some 600 $ away: about 1.66 lots, never more
  // than the risk. Lots typed after it let go of the percent and show their own.
  const sized = await js(`(async () => { const t = document.getElementById('demo-ticket'), wait = () => new Promise((r) => setTimeout(r, 300));
    const set = (id, v) => { const i = t.querySelector(id); i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); };
    const own = t.querySelector('#dt-risk').value; set('#dt-risk', '1'); await wait();
    const out = { own, lots: Number(t.querySelector('#dt-lots').value), read: t.querySelector('#dt-read').textContent, kept: localStorage.getItem('demo.risk') };
    set('#dt-lots', '0.1'); await wait();
    return { ...out, back: t.querySelector('#dt-risk').value, left: localStorage.getItem('demo.risk') }; })()`);
  check("D6b risk yazınca lot stop'tan: %1 bakiyenin yüzde birini aşmıyor; lot yazınca risk ona göre", /^0\.0[5-7]$/.test(sized.own) && sized.lots > 1.4 && sized.lots < 1.9
    && /SL'de −(9[789]\d|1,000)[.\d]* \$ \((0\.9[789]|1\.00)%\)/.test(sized.read) && sized.kept === "1" && /^0\.0[5-7]$/.test(sized.back) && sized.left === null, JSON.stringify(sized));
  // At 1:10 a bitcoin takes a tenth of its price: the ticket says how many 100,000 $
  // carries, sizes a risk no larger than that, and does not send more.
  const carried = 100000 / (ask / 10), near = (n) => Math.abs(n - carried) < carried * 0.02;
  const held = await js(`(async () => { const t = document.getElementById('demo-ticket'), $ = (id) => t.querySelector(id), wait = () => new Promise((r) => setTimeout(r, 300)), out = {};
    const set = (id, v) => { $(id).value = v; $(id).dispatchEvent(new Event('input', { bubbles: true })); };
    const now = () => ({ lots: Number($('#dt-lots').value), most: $('#dt-most').textContent, tip: $('#dt-most').title, read: $('#dt-read').textContent, off: $('#dt-go').disabled });
    set('#dt-lots', '100'); await wait(); out.typed = now();
    set('#dt-risk', '50'); await wait(); out.sized = now();
    set('#dt-risk', ''); set('#dt-lots', '0.1'); await wait(); out.back = now(); return out; })()`);
  const top = (x) => parseFloat(x.most.replace("en çok ", ""));
  check("D6c kaldıracın yetmediği lot gönderilmiyor; riskten gelen lot teminatta duruyor; fiş en çoğunu yazıyor",
    held.typed.off && near(top(held.typed)) && /teminat yetmiyor: en çok [\d.]+ lot açılabilir/.test(held.typed.read) && /Kaldıraç 1:10$/.test(held.typed.tip)
      && !held.sized.off && near(held.sized.lots) && /teminat en çok [\d.]+ lota yetiyor, risk \d+\.\d\d% olur/.test(held.sized.read) && !held.back.off && !/teminat yet/.test(held.back.read),
    JSON.stringify({ carried, held }));
  await shot("demo_ticket");
  await js(`document.getElementById('dt-go').click()`); await sleep(1500);
  v = (await api("/api/demo")).body;
  const pos = v.positions[0];
  check("D7 pozisyon açıldı", v.positions.length === 1 && pos.side === "long" && pos.lots === 0.1, JSON.stringify(pos || {}).slice(0, 160));
  const rows = await js(`document.querySelectorAll('#dd-body .dd-card').length`);
  check("D8 panelde bir satır", rows === 1, String(rows));
  // Number boxes show 0.1, not the browser language's 0,1: no native number
  // box is left — those drawn later into the card (SL, TP) as well as the
  // lot by SAT / AL — and a comma typed becomes the decimal point.
  const boxes = await js(`(() => {
    const lot = document.getElementById('dq-lots');
    const was = lot.value; lot.focus(); lot.value = '0,5'; lot.dispatchEvent(new Event('input', { bubbles: true }));
    const typed = lot.value; lot.value = was; lot.blur();
    return { native: document.querySelectorAll('input[type="number"]').length, card: document.querySelectorAll('#dd-body input[data-num]').length,
      lot: lot.type + ' ' + lot.inputMode + ' ' + was, typed };
  })()`);
  check("D8b sayı kutuları 0.1 yazıyor, virgül noktaya dönüyor", boxes.native === 0 && boxes.card === 2 && /^text decimal 0\.1$/.test(boxes.lot) && boxes.typed === "0.5", JSON.stringify(boxes));
  await sleep(800);
  await shot("demo_position");

  // The position's lines sit wherever the market puts the price in the bars
  // on screen: at a fresh high the entry was 93 px under the chart's top and
  // a point 120 px above it fell on the toolbar. Room above and below the
  // bars keeps the lines, and the points the steps below use, on the plot.
  await js(`(${MOD("chart.js")}).then((m) => m.chartState().chart.priceScale('right').applyOptions({ scaleMargins: { top: 0.3, bottom: 0.3 } }))`);
  await sleep(500);
  // Then held still, so the line stays where it is measured.
  await js(`(${MOD("chart.js")}).then((m) => m.chartState().chart.priceScale('right').applyOptions({ autoScale: false }))`);

  // Drag the stop 40 px down on the chart, pressing only once the demo layer
  // has the line under the point (its own hit test, as the hover tip asks
  // it). Twice in CI the press missed the line — no stop reached the server —
  // and the drag panned the chart instead (D9, then D9b on the panned scale);
  // if the line is never there, what lies under the point is reported.
  const measure = () => js(`(${MOD("chart.js")}).then((m) => { const s = m.chartState(); const r = document.getElementById('chart-stage').getBoundingClientRect();
    return { left: r.left, top: r.top, ySL: s.main.priceToCoordinate(${pos.stop}), yE: s.main.priceToCoordinate(${pos.entry}) }; })`);
  const mouse = (type, x, y, extra = {}) => send("Input.dispatchMouseEvent", { type, x, y, button: "left", buttons: type === "mouseReleased" ? 0 : 1, clickCount: 1, ...extra });
  let geo = await measure();
  const X = geo.left + 400;
  let offered = false, missed = "";
  for (let i = 0; i < 10 && !offered; i++) {
    geo = await measure();
    const at = await js(`(${MOD("demo.js")}).then((d) => { const e = document.elementFromPoint(${X}, ${geo.top + geo.ySL});
      return { tip: d.demoTipAt(400, ${geo.ySL}), inStage: document.getElementById('chart-stage').contains(e), el: e ? e.tagName + '.' + e.className : '' }; })`);
    offered = /^Stop loss/.test(at.tip || "");
    if (!offered) { missed = JSON.stringify({ ...at, ySL: Math.round(geo.ySL) }); await sleep(150); }
  }
  await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: X, y: geo.top + geo.ySL });
  await mouse("mousePressed", X, geo.top + geo.ySL);
  for (let i = 1; i <= 8; i++) { await mouse("mouseMoved", X, geo.top + geo.ySL + i * 5); await sleep(30); }
  await mouse("mouseReleased", X, geo.top + geo.ySL + 40);
  await sleep(1500);
  v = (await api("/api/demo")).body;
  const moved = v.positions[0]?.stop;
  check("D9 SL sürüklenince aşağı taşındı", moved < pos.stop && moved > pos.stop - 2000, `${pos.stop} → ${moved} · ${offered ? "çizgi tutuldu" : "çizgi tutulmadı " + missed}`);

  // Right-click above the price: a sat limit at that price. The point is a
  // price — 300 over the bid, under the target — not a fixed pixel offset,
  // and it must lie on the plot.
  const yAbove = await js(`Promise.all([${MOD("chart.js")}, ${MOD("core.js")}]).then(([m, c]) => { const q = c.quotes.get('binance:BTCUSDT');
    return m.chartState().main.priceToCoordinate((q.bid > 0 ? q.bid : q.price) + 300); })`);
  check("D9b sağ tık noktası grafiğin içinde, girişin üstünde", yAbove > 20 && yAbove < geo.yE, `${Math.round(yAbove)} px · giriş ${Math.round(geo.yE)} px`);
  await send("Input.dispatchMouseEvent", { type: "mousePressed", x: X, y: geo.top + yAbove, button: "right", buttons: 2, clickCount: 1 });
  await send("Input.dispatchMouseEvent", { type: "mouseReleased", x: X, y: geo.top + yAbove, button: "right", buttons: 0, clickCount: 1 });
  await sleep(600);
  const menu = await js(`[...document.querySelectorAll('.draw-ctx button')].map((b) => b.textContent)`);
  check("D10 sağ tık menüsünde Sat limit", menu.some((t) => /^Sat limit/.test(t)), JSON.stringify(menu));
  await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => /^Sat limit/.test(b.textContent)).click()`); await sleep(600);
  const tk2 = await js(`document.getElementById('dt-go')?.textContent || ''`);
  check("D11 bilet sat limit fiyatlı", /^Sat limit 0\.1 @ \d/.test(tk2), tk2);
  await js(`document.getElementById('dt-go').click()`); await sleep(1500);
  v = (await api("/api/demo")).body;
  const ord = v.orders[0];
  check("D12 bekleyen emir", v.orders.length === 1 && ord.type === "limit" && ord.side === "short", JSON.stringify(ord || {}).slice(0, 140));

  // Drag the order 30 px up.
  const yO = await js(`(${MOD("chart.js")}).then((m) => m.chartState().main.priceToCoordinate(${ord.price}))`);
  await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: X, y: geo.top + yO });
  await mouse("mousePressed", X, geo.top + yO);
  for (let i = 1; i <= 6; i++) { await mouse("mouseMoved", X, geo.top + yO - i * 5); await sleep(30); }
  await mouse("mouseReleased", X, geo.top + yO - 30);
  await sleep(1500);
  v = (await api("/api/demo")).body;
  check("D13 emir sürüklenince yukarı taşındı", v.orders[0]?.price > ord.price, `${ord.price} → ${v.orders[0]?.price}`);
  await shot("demo_order");

  // The orders tab and its cancel.
  await js(`document.querySelector('.dd-tab[data-tab="orders"]').click()`); await sleep(300);
  await js(`document.querySelector('#dd-body [data-cancel]').click()`); await sleep(1200);
  v = (await api("/api/demo")).body;
  check("D14 emir iptal edildi", v.orders.length === 0, String(v.orders.length));

  // Half of it first, then the rest, from the positions tab.
  await js(`document.querySelector('.dd-tab[data-tab="positions"]').click()`); await sleep(300);
  const acts = await js(`[...document.querySelectorAll('#dd-body .dd-act button')].map((b) => b.textContent)`);
  check("D14b kartta BE · ½ · Kapat", acts.join(",") === "BE,½,Kapat", JSON.stringify(acts));
  await js(`document.querySelector('#dd-body [data-half]').click()`); await sleep(400);
  const askedHalf = await closing(js);
  await answer(js); await sleep(1300);
  v = (await api("/api/demo")).body;
  const half = v.positions[0];
  check("D14c ½ yarısını kapattı, K/Z bakiyede", half && Math.abs(half.lots - 0.05) < 1e-9 && Math.abs(half.closedLots - 0.05) < 1e-9
    && Math.abs(v.account.balance - (100000 + (half.realized || 0))) < 0.01, JSON.stringify(half || {}).slice(0, 200));
  await js(`document.querySelector('#dd-body [data-close]').click()`); await sleep(400);
  const askedAll = await closing(js);
  await shot("demo_close");
  await answer(js, false); await sleep(900);
  const spared = (await api("/api/demo")).body.positions.length;
  await js(`document.querySelector('#dd-body [data-close]').click()`); await sleep(400);
  for (const type of ["keyDown", "keyUp"]) await send("Input.dispatchKeyEvent", { type, key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, text: type === "keyDown" ? "\r" : undefined });
  await sleep(1300);
  check("D14d kapatmadan önce soruyor: ne kapanacağı ve K/Z'si; Vazgeç'te pozisyon duruyor, Enter kapatıyor",
    askedHalf?.title === "Yarısı kapatılsın mı?" && /Long 0\.05 lot$/.test(askedHalf.what) && askedAll?.title === "Pozisyon kapatılsın mı?" && /Long 0\.05 lot$/.test(askedAll.what)
      && /^[+−]?[\d,.]+ \$$/.test(askedAll.makes) && spared === 1 && !(await closing(js)), JSON.stringify({ askedHalf, askedAll, spared }));
  v = (await api("/api/demo")).body;
  const h = v.history[0];
  check("D15 pozisyon kapandı, geçmişte", v.positions.length === 0 && h?.outcome === "manual", JSON.stringify(h || {}).slice(0, 140));
  check("D16 bakiye kâr/zarar kadar değişti", Math.abs(v.account.balance - (100000 + h.pnl)) < 0.01, `${v.account.balance} / ${h?.pnl}`);
  const j = (await api("/api/journal")).body;
  const jr = j.find((t) => t.source === "demo");
  check("D17 günlükte demo kaydı", jr && jr.outcome === "manual" && jr.lots === 0.1 && jr.stopPrice === pos.stop, JSON.stringify(jr || {}).slice(0, 160));
  check("D17b geçmişte tüm lot, kısmi, ortalama çıkış", h && Math.abs(h.lots - 0.1) < 1e-9 && Math.abs(h.closedLots - 0.05) < 1e-9 && jr && Math.abs(jr.exitPrice - h.exit) < 1e-6,
    JSON.stringify({ lots: h?.lots, closed: h?.closedLots, exit: h?.exit, jexit: jr?.exitPrice }));
  check("D17c MAE/MFE günlükte (long: en kötü ≤ en iyi)", jr && jr.maePrice > 0 && jr.mfePrice >= jr.maePrice && jr.maePrice === h.mae && jr.mfePrice === h.mfe,
    JSON.stringify({ mae: jr?.maePrice, mfe: jr?.mfePrice }));
  await js(`document.querySelector('.dd-tab[data-tab="history"]').click()`); await sleep(400);
  await shot("demo_history");

  // A machine that sleeps leaves the stream dead without an error, while the
  // server closes the position: the row on screen is old. Its close answers
  // 409 and the list is reread, not left to be clicked again; and on waking
  // (the page's clock jumps), what changed meanwhile shows without a click.
  // The page is reloaded with EventSource wrapped, so a test can end the
  // stream the way sleep does: closed, no error.
  await send("Page.addScriptToEvaluateOnNewDocument", { source: `(() => { const ES = window.EventSource; window.__es = [];
    window.EventSource = class extends ES { constructor(...a) { super(...a); window.__es.push(this); } }; })()` });
  await send("Page.reload"); await sleep(5000);
  await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(1500);
  await js(`document.querySelector('.dd-tab[data-tab="positions"]').click()`); await sleep(300);
  const bid = await js(`(${MOD("core.js")}).then((m) => m.quotes.get('binance:BTCUSDT').price)`);
  const placeBuy = () => api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1, stop: Math.round(bid - 2000), target: Math.round(bid + 4000) }) });
  const pb = await placeBuy(); await sleep(1500);
  const cards = () => js(`document.querySelectorAll('#dd-body .dd-card').length`);
  check("D19a yeni pozisyon panelde", pb.status === 200 && (await cards()) === 1, JSON.stringify({ status: pb.status, cards: await cards() }));
  await js(`window.__es.at(-1).close()`); // asleep
  v = (await api("/api/demo")).body;
  await api(`/api/demo/positions/${v.positions[0].id}/close`, { method: "POST", body: "{}" }); await sleep(1500);
  const stale = await cards();
  await js(`document.querySelector('#dd-body [data-close]')?.click()`); await sleep(400);
  await answer(js); await sleep(1300);
  check("D19b akış yokken sunucuda kapanan satır: Kapat 409 alıp listeyi yeniliyor", stale === 1 && (await cards()) === 0, JSON.stringify({ stale, after: await cards() }));
  const pb2 = await placeBuy(); await sleep(1000);
  const before = await cards();
  await js(`(() => { const real = Date.now.bind(Date); window.__now = real; Date.now = () => real() + 60_000; })()`); // wakes
  await sleep(18000);
  await js(`Date.now = window.__now`);
  check("D19c uyanınca akış yeniden açılıyor, kaçan değişiklik kendiliğinden görünüyor",
    pb2.status === 200 && before === 0 && (await cards()) === 1 && (await js(`window.__es.length`)) >= 2,
    JSON.stringify({ before, after: await cards(), streams: await js(`window.__es.length`) }));
  v = (await api("/api/demo")).body;
  for (const p of v?.positions || []) await api(`/api/demo/positions/${p.id}/close`, { method: "POST", body: "{}" });
  await sleep(1200);

  // One-click: ⚡ asks first; "Vazgeç" leaves it off and SAT still opens the
  // ticket. Once on, SAT deals at market with the bar's lots, no ticket.
  await js(`localStorage.removeItem('demo.oneclick'); localStorage.removeItem('demo.oneclick.asked')`);
  await js(`document.getElementById('dq-oneclick').click()`); await sleep(300);
  const asked = await js(`document.querySelector('.ask-dlg')?.open ? document.querySelector('.ask-dlg h3').textContent : ''`);
  await js(`document.querySelector('.ask-dlg button[value="cancel"]').click()`); await sleep(300);
  const stillOff = await js(`!document.getElementById('dq-oneclick').classList.contains('on')`);
  await js(`document.getElementById('dq-oneclick').click()`); await sleep(300);
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`); await sleep(300);
  const armed = await js(`({ on: document.getElementById('dq-oneclick').classList.contains('on'), armed: document.getElementById('demo-quick').classList.contains('armed') })`);
  // Armed, the lots' worth shows under the box; past the margin, the most there can be,
  // and a click is refused.
  const setLots = (v) => js(`(() => { const i = document.getElementById('dq-lots'); i.value = '${v}'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  const worth = () => js(`(() => { const v = document.getElementById('dq-value'); return { shown: !v.hidden, text: v.textContent, over: v.classList.contains('over'), title: v.title }; })()`);
  await setLots(100); await sleep(1200);
  const big = await worth();
  await js(`document.getElementById('dq-sell').click()`); await sleep(900);
  const no = { toast: await js(`document.getElementById('toast').textContent`), open: (await api("/api/demo")).body.positions.length };
  await setLots(0.2); await sleep(300);
  const small = await worth();
  check("D20a tek tık açıkken lotun $ değeri: 100 lotta yerine en çok kaç lot, tıklayınca açılmıyor; 0.2 lot normal",
    big.shown && /^en çok 1\d\.\d+$/.test(big.text) && big.over && !no.open && /teminat yetmiyor: 100 lot 1:10 kaldıraçla/.test(no.toast) && small.shown && /^≈[\d.,]+[KM]? \$$/.test(small.text) && !small.over && /bakiyeye oranı %\d+/.test(small.title),
    JSON.stringify({ big, no, small }));
  await js(`document.getElementById('dq-sell').click()`); await sleep(1500);
  v = (await api("/api/demo")).body;
  const qp = v.positions[0];
  const ticketOpen = await js(`!!document.getElementById('demo-ticket')`);
  await shot("demo_oneclick");
  check("D20 tek tık: ilk açılışta soruyor, vazgeçince kapalı; açıkken SAT fişsiz 0.2 lot piyasadan sattı",
    /Tek tıkla işlem/.test(asked) && stillOff && armed.on && armed.armed && v.positions.length === 1 && qp?.side === "short" && Math.abs(qp.lots - 0.2) < 1e-9 && !qp.stop && !ticketOpen,
    JSON.stringify({ asked, stillOff, armed, n: v.positions.length, side: qp?.side, lots: qp?.lots, ticketOpen }));
  // Off again: no question the second time, and SAT opens the ticket.
  await js(`document.getElementById('dq-oneclick').click()`); await sleep(300);
  await js(`document.getElementById('dq-oneclick').click()`); await sleep(300);
  const noAsk = await js(`!document.querySelector('.ask-dlg')?.open && document.getElementById('dq-oneclick').classList.contains('on')`);
  await js(`document.getElementById('dq-oneclick').click()`); await sleep(300);
  await js(`document.getElementById('dq-sell').click()`); await sleep(500);
  const ticketBack = await js(`!!document.getElementById('demo-ticket')`);
  const worthOff = await worth();
  check("D21 ikinci açılışta sormuyor; kapatınca SAT yine fiş açıyor, $ değeri gizli", noAsk && ticketBack && !worthOff.shown, JSON.stringify({ noAsk, ticketBack, worthOff }));
  await js(`document.querySelector('#demo-ticket [data-act="close"]')?.click()`);
  for (const p of v?.positions || []) await api(`/api/demo/positions/${p.id}/close`, { method: "POST", body: "{}" });
  await sleep(1200);

  {
    // The firm's commission: nobody's until one is chosen, then FTMO's 0.065% of
    // a coin's worth — in the ticket before the trade, and off the balance after.
    const feeButton = () => js(`document.getElementById('dd-fees').textContent`);
    const pickFirm = async (value) => { await js(`(() => { const s = document.getElementById('df-firm'); s.value = ${JSON.stringify(value)}; s.dispatchEvent(new Event('change')); })()`); await sleep(500); };
    const unset = await feeButton();
    await js(`document.getElementById('dd-fees').click()`);
    for (let i = 0; i < 30 && !(await js(`document.querySelectorAll('#df-firm optgroup').length`)); i++) await sleep(150);
    const offered = await js(`[...document.querySelectorAll('#df-firm optgroup')].map((g) => [...g.children].map((o) => o.textContent))`);
    const sorted = offered.every((g) => g.every((x, i) => !i || g[i - 1].toLowerCase() <= x.toLowerCase()));
    const ftmo = await js(`[...document.querySelectorAll('#df-firm option')].find((o) => o.textContent === 'FTMO').value`);
    await pickFirm(ftmo);
    const said = await js(`({ button: document.getElementById('dd-fees').textContent, about: document.querySelector('.df-about').innerText })`);
    await shot("demo_fees");
    check("D22 komisyon seçilene kadar yok; firmalar ada göre sıralı; seçince düğme ve açıklama firmayı söylüyor",
      unset === "Komisyon yok" && offered.length === 2 && offered[0].length > 30 && sorted && said.button === "Komisyon: FTMO" && /forex\s+lot başına 5 \$[^]*kripto\s+%0\.065/.test(said.about)
        && /Kaldıraç \(FTMO\): forex 1:66\.67–1:100, metal 1:50, [^]*kripto 1:3\.33\./.test(said.about),
      JSON.stringify({ unset, n: offered.map((g) => g.length), sorted, said }));
    await js(`document.querySelector('#demo-fees .pop-head button').click()`);
    await js(`document.getElementById('dq-buy').click()`); await sleep(500);
    await js(`(() => { const i = document.querySelector('#demo-ticket #dt-lots'); i.value = '0.1'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`); await sleep(700);
    const quoted = await js(`document.getElementById('dt-read').textContent`);
    await js(`document.getElementById('dt-go').click()`); await sleep(1500);
    v = (await api("/api/demo")).body;
    const paid = v.positions[0], start = v.account.balance, due = paid ? paid.entry * 0.1 * 0.00065 : 0;
    await js(`document.querySelector('.dd-tab[data-tab="positions"]').click()`); await sleep(300);
    const onCard = await js(`document.querySelector('.dd-card')?.innerText.replace(/\\s+/g, ' ') || ''`);
    // Two nights pass: what they took is on the card and off the position's result.
    const worth = () => js(`parseFloat(document.querySelector('.dd-card [data-float]').textContent.replace('−', '-').replace(/[^\\d.-]/g, ''))`);
    const night = await js(`import('@/demo.js').then((d) => { const p = d.demoView().positions[0]; p.nights = 2; return p.swap * p.lots; })`);
    const card = () => js(`document.querySelector('.dd-card')?.innerText.replace(/\\s+/g, ' ') || ''`);
    for (let i = 0; i < 40 && !/Swap/.test(await card()); i++) await sleep(150); // it is drawn with the next price
    const held = await card(), after = await worth();
    check("D23b gecelik swap fişte önceden yazıyor; geceye kalan pozisyonun kartında Swap var ve K/Z'sinden düşmüş",
      /geceye kalırsa −\d+\.\d\d \$/.test(quoted) && night < 0 && Math.abs(night + paid.entry * 0.1 * 0.3 / 360) < 0.001 && !/Swap/.test(onCard)
        && held.includes(`Swap −${(-night * 2).toFixed(2)} $`) && after < night * 1.5, JSON.stringify({ quoted, night, held, after }));
    await api(`/api/demo/positions/${paid?.id}/close`, { method: "POST", body: "{}" }); await sleep(900);
    v = (await api("/api/demo")).body;
    const past = v.history[0], move = past ? (past.exit - past.entry) * 0.1 : 0;
    check("D23 komisyon fişte önceden yazıyor, pozisyonun kartında duruyor, kapanınca bakiyeden düşmüş",
      /komisyon \d/.test(quoted) && Math.abs(paid.fee * 0.1 - due) < 0.001 && /Komisyon \d/.test(onCard) && Math.abs(past.pnl - (move - due)) < 0.011 && Math.abs(v.account.balance - start - past.pnl) < 0.011,
      JSON.stringify({ quoted, onCard, fee: paid?.fee, due, pnl: past?.pnl, move }));
    await js(`document.getElementById('dd-fees').click()`); for (let i = 0; i < 30 && !(await js(`document.querySelectorAll('#df-firm optgroup').length`)); i++) await sleep(150);
    const kept = await js(`document.getElementById('df-firm').value`);
    // A firm that sells an account without swap has a switch for it.
    const about = () => js(`({ text: document.querySelector('.df-about').innerText.replace(/\\s+/g, ' '), shown: !document.querySelector('.df-free').hidden, on: document.getElementById('df-swapfree').checked })`);
    const own = await about();
    await pickFirm(await js(`[...document.querySelectorAll('#df-firm option')].find((o) => o.textContent.startsWith('BrightFunded')).value`));
    const sold = await about();
    await js(`document.getElementById('df-swapfree').click()`); await sleep(700);
    const without = await about(), bare = (await api("/api/demo")).body.fees;
    check("D24b swapsız hesap satan firmada anahtarı var, açınca oran kalmıyor",
      /Gecelik swap: alıyor; kendi oranlarıyla\./.test(own.text) && !own.shown && sold.shown && !sold.on && without.on && /swapsız hesap, kesilmiyor/.test(without.text) && bare.swapFree === true && !bare.rates,
      JSON.stringify({ own, sold, without, bare: Object.keys(bare) }));
    await js(`document.getElementById('df-swapfree').click()`); await sleep(500);
    await pickFirm("none");
    const free = await feeButton();
    await js(`document.querySelector('#demo-fees .pop-head button').click()`);
    check("D24 seçim hatırlanıyor, komisyonsuza dönülebiliyor", kept === ftmo && free === "Komisyon yok", JSON.stringify({ kept, ftmo, free }));
  }

  // Two changes a moment apart: the page is told of the second while its read
  // for the first is on its way, and that answer is from before it.
  {
    const px = await js(`import('@/chart.js').then((m) => m.chartState().candles.at(-1).close)`);
    const missed = await js(`(async () => {
      const send = (path, body, method = 'POST') => fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then((r) => r.json().catch(() => null)), wait = (ms) => new Promise((r) => setTimeout(r, ms));
      const demo = await import('@/demo.js'), out = [];
      for (let i = 0; i < 6; i++) {
        const a = await send('/api/demo/orders', { symbol: 'binance:BTCUSDT', side: 'long', type: 'market', lots: 0.01, price: 0, stop: 0, target: 0 });
        const o = await send('/api/demo/orders', { symbol: 'binance:BTCUSDT', side: 'long', type: 'limit', lots: 0.01, price: ${Math.round(px * 0.98)}, stop: 0, target: 0 });
        await wait(700);
        if (!demo.demoView().orders.some((x) => x.id === o.id)) out.push(o.id);
        await send('/api/demo/orders/' + o.id, {}, 'DELETE'); await send('/api/demo/positions/' + a.id + '/close', {}); await wait(200);
      }
      return out; })()`);
    check("D25 art arda iki işlemden ikincisi de ekranda", missed.length === 0, `${missed.length} / 6`);
  }

  // The rows are written with every price. The button under the pointer has to be
  // the same one after it: with a new one its tip went and came, and a press that
  // lasted over a price hit nothing.
  {
    const px = await js(`import('@/core.js').then((m) => m.quotes.get('binance:BTCUSDT').price)`);
    const made = (await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.4, price: 0, stop: Math.round(px * 0.97), target: Math.round(px * 1.05) }) })).body;
    await js(`document.querySelector('#demo-dock [data-tab="positions"]').click()`); await sleep(1500);
    const over = async (what) => { const at = await js(`(() => { const n = document.querySelector('#dd-body [data-row] ${what}'); n.scrollIntoView({ block: 'nearest' }); window.__held = n; const r = n.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
      await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: at[0], y: at[1] }); return at; };
    await over(`[data-be="${made.id}"]`); await sleep(700);
    const read = () => js(`document.querySelector('#dd-body [data-float="${made.id}"]').textContent`);
    const was = await read();
    const tip = await js(`(async () => { const t = document.querySelector('.tip'); let gone = 0; for (let i = 0; i < 80; i++) { if (t.hidden) gone++; await new Promise((r) => setTimeout(r, 50)); }
      return { gone, text: t.textContent, same: __held.isConnected, titled: __held.hasAttribute('title') }; })()`);
    const now = await read();
    check("D26 BE'nin açıklaması fiyat değişirken yerinde duruyor, düğme aynı düğme", tip.gone === 0 && /başabaşa/.test(tip.text) && tip.same && !tip.titled && was !== now, JSON.stringify({ ...tip, was, now }));
    // Neither do the top bar's own come and go, whose words change every second.
    const steady = {};
    for (const id of ["guard-pill", "cal-pill"]) {
      const spot = await js(`(() => { const n = document.getElementById('${id}'); if (!n || n.hidden) return null; const r = n.getBoundingClientRect(); return r.width ? [r.left + r.width / 2, r.top + r.height / 2] : null; })()`);
      if (!spot) continue;
      await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: spot[0], y: spot[1] }); await sleep(700);
      steady[id] = await js(`(async () => { const t = document.querySelector('.tip'); let gone = 0; for (let i = 0; i < 60; i++) { if (t.hidden) gone++; await new Promise((r) => setTimeout(r, 50)); } return gone; })()`);
    }
    check("D26c üst çubuktaki göstergelerin açıklaması da yerinde duruyor", Object.keys(steady).length > 0 && Object.values(steady).every((n) => n === 0), JSON.stringify(steady));
    const at = await over(`[data-half="${made.id}"]`);
    await send("Input.dispatchMouseEvent", { type: "mousePressed", x: at[0], y: at[1], button: "left", buttons: 1, clickCount: 1 }); await sleep(2200);
    await send("Input.dispatchMouseEvent", { type: "mouseReleased", x: at[0], y: at[1], button: "left", buttons: 0, clickCount: 1 }); await sleep(400);
    await answer(js); await sleep(1300);
    const left = (await api("/api/demo")).body.positions.find((p) => p.id === made.id);
    const stop = Math.round(px * 0.96);
    await api(`/api/demo/positions/${made.id}`, { method: "POST", body: JSON.stringify({ stop, target: left?.target }) }); await sleep(1500);
    const box = await js(`document.querySelector('#dd-body .dd-lv[data-pos="${made.id}"][data-lv="stop"]').value`);
    check("D26b fiyat değişirken basılı tutulan ½ işliyor; başka yerden taşınan stop satırda", Math.abs((left?.lots ?? 0) - 0.2) < 1e-9 && Number(box) === stop, JSON.stringify({ lots: left?.lots, box, stop }));

    // What moves the stop by itself: two chips on the card while there is an SL. On,
    // each says how, the line's tip too; the target moves without the stop, and with the
    // SL both are gone.
    const chips = () => js(`[...document.querySelectorAll('#dd-body .dd-chip')].map((b) => b.getAttribute('aria-pressed') + ' ' + b.textContent)`);
    const press = (what) => js(`document.querySelector('#dd-body [data-follow="${what}"]').click()`), held = async () => (await api("/api/demo")).body.positions.find((p) => p.id === made.id);
    await api(`/api/demo/positions/${made.id}`, { method: "POST", body: JSON.stringify({ stop: Math.round(px) - 600 }) }); await sleep(1300); // near enough for its line to be on the chart
    const idle = await chips();
    await press("trail"); await sleep(1200);
    await press("even"); await sleep(1200);
    const lit = await chips(), set = await held();
    const said2 = await js(`import('@/demo.js').then((d) => d.demoHits().find((h) => h.kind === 'stop' && h.act === 'drag')?.tip || '')`);
    await shot("demo_follow");
    await api(`/api/demo/positions/${made.id}`, { method: "POST", body: JSON.stringify({ target: Math.round(px * 1.06) }) });
    const apart = await held();
    await press("trail"); await sleep(1200);
    await press("even"); await sleep(1200);
    const dark = await chips(), quietly = await held();
    check("D28 takip eden stop ve 1R'de başabaş: kartta iki düğme, uzaklığı ve fiyatı yazıyor, basınca kapanıyor",
      idle.join("|") === "false Takip eden stop|false 1R'de başabaş" && /^true Takip eden stop [\d,.]+ geriden\|true 1R'de başabaş [\d,.]+ olunca$/.test(lit.join("|"))
        && set.trail > 0 && set.evenAt > set.entry && /geriden takip ediyor/.test(said2) && dark.join("|") === idle.join("|") && !quietly.trail && !quietly.evenAt, JSON.stringify({ idle, lit, set: { trail: set.trail, evenAt: set.evenAt, stop: set.stop }, said2, dark }));
    check("D28b hedef tek başına taşınıyor, stop ve uzaklığı yerinde", apart.target === Math.round(px * 1.06) && apart.stop >= set.stop && apart.trail === set.trail && apart.evenAt === set.evenAt, JSON.stringify(apart));
    await api(`/api/demo/positions/${made.id}`, { method: "POST", body: JSON.stringify({ stop: 0 }) }); await sleep(1300);
    check("D28c SL yokken düğmeler yok", (await chips()).length === 0, JSON.stringify(await chips()));
    await api(`/api/demo/positions/${made.id}`, { method: "POST", body: JSON.stringify({ stop }) }); await sleep(1000);

    // The label's ✕ on the chart is 18 px from its ½. A press asks; the second half
    // of a double click is no answer, wherever the question opened. Told not to ask
    // again, a close no longer does, and the panel says so and takes it back.
    const click = async ([x, y], n = 1) => { for (const [type, buttons] of [["mousePressed", 1], ["mouseReleased", 0]]) await send("Input.dispatchMouseEvent", { type, x, y, button: "left", buttons, clickCount: n }); };
    const middle = (sel) => js(`(() => { const r = document.querySelector('${sel}').getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
    const there = async (id) => (await api("/api/demo")).body.positions.some((p) => p.id === id), quiet = () => js(`!document.getElementById('dd-asks').hidden`);
    const cross = await js(`import('@/demo.js').then((d) => { const s = document.getElementById('chart-stage').getBoundingClientRect(), h = d.demoHits().find((h) => h.act === 'close'); return h ? [s.left + h.x + h.w / 2, s.top + h.y + h.h / 2] : null; })`);
    if (cross) await click(cross);
    await sleep(300);
    const asked = await closing(js);
    if (asked) await click(await middle('.ask-dlg button[value="ok"]'), 2);
    await sleep(700);
    const twice = { asked: !!(await closing(js)), open: await there(made.id), quiet: await quiet() };
    await js(`document.querySelector('.ask-dlg[open] .ask-never input')?.click()`);
    if (twice.asked) await click(await middle('.ask-dlg button[value="ok"]'));
    await sleep(1300);
    check("D27 grafikteki ✕ soruyor; çift tıkın ikinci yarısı cevap sayılmıyor, tek tık kapatıyor",
      !!cross && /Long 0\.2 lot$/.test(asked?.what) && twice.asked && twice.open && !twice.quiet && !(await there(made.id)), JSON.stringify({ cross, asked, twice }));
    const next = (await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1, price: 0, stop: 0, target: 0 }) })).body;
    await sleep(1500);
    const said = await quiet();
    await js(`document.querySelector('#dd-body [data-close="${next.id}"]').click()`); await sleep(1300);
    const unasked = { asked: !!(await closing(js)), open: await there(next.id) };
    await js(`document.getElementById('dd-asks').click()`); await sleep(300);
    const again = { quiet: await quiet(), kept: await js(`localStorage.getItem('demo.closeask')`) };
    check("D27b Bir daha sorma: sonraki kapanış sormuyor, panel söylüyor; yazıya basınca yine soracak",
      said && !unasked.asked && !unasked.open && !again.quiet && again.kept === null, JSON.stringify({ said, unasked, again }));
  }

  // Everything at once, after one question with what it makes together.
  {
    const start = (await api("/api/demo")).body.positions.length;
    for (const lots of [0.1, 0.2]) await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots, price: 0, stop: 0, target: 0 }) });
    await sleep(1500);
    await js(`document.querySelector('#dd-body [data-all]').click()`); await sleep(400);
    const asked = await closing(js);
    await shot("demo_close_all");
    await answer(js); await sleep(1500);
    const gone = { open: (await api("/api/demo")).body.positions.length, button: await js(`!!document.querySelector('#dd-body [data-all]')`), toast: await js(`document.getElementById('toast').textContent`) };
    check("D28 Hepsini kapat: tek soru, toplam K/Z, hepsi kapanıyor", start === 0 && asked?.title === "2 pozisyon kapatılsın mı?" && asked.what === "BTCUSDT" && /^[+−]?[\d,.]+ \$$/.test(asked.makes)
      && gone.open === 0 && !gone.button && /^2 pozisyon kapandı: [+−]?[\d,.]+ \$$/.test(gone.toast), JSON.stringify({ start, asked, gone }));
  }

  // A position drawing's order: at market where its entry is the price of now, on
  // the waiting side anywhere else.
  {
    const box = (side, at) => js(`(async () => { const d = await import('@/demo.js'), { quotes } = await import('@/core.js'), px = quotes.get('binance:BTCUSDT').price;
      await d.tradeBox('${side}', [px * ${at}, px * ${at} * ${side === "long" ? 0.99 : 1.01}, px * ${at} * ${side === "long" ? 1.02 : 0.98}], document.getElementById('dq-buy'));
      await new Promise((r) => setTimeout(r, 300)); const t = document.getElementById('demo-ticket'), v = (id) => Number(t.querySelector(id).value);
      const out = { side: t.querySelector('.dt-side.on').dataset.side, type: t.querySelector('.dt-types .on').dataset.type, price: v('#dt-price') / px, stop: v('#dt-stop') / px, target: v('#dt-target') / px };
      t.querySelector('[data-act="close"]').click(); return out; })()`);
    const now = await box("long", 1), low = await box("long", 0.97), high = await box("short", 0.97);
    const near = (a, b) => Math.abs(a - b) < 0.002;
    check("D29 kutudan emir: giriş fiyattaysa piyasa, altta al limit, sat stop; SL ve TP kutudan", now.type === "market" && now.side === "long" && near(now.stop, 0.99) && near(now.target, 1.02)
      && low.type === "limit" && near(low.price, 0.97) && near(low.stop, 0.97 * 0.99) && high.side === "short" && high.type === "stop" && near(high.target, 0.97 * 0.98), JSON.stringify({ now, low, high }));
  }

  // Off again: the panel goes, the chart has its room back.
  await js(`document.getElementById('dd-close').click()`); await sleep(500);
  const off = await js(`({ dock: document.getElementById('demo-dock').hidden, quick: document.getElementById('demo-quick').hidden })`);
  check("D18 kapatınca panel ve düğmeler gizli", off.dock && off.quick, JSON.stringify(off));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
