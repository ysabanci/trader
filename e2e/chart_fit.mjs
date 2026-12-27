// e2e_chart_fit: the chart in little room — a small window, a pane open beside
// it, a stop and a target a few pixels from the entry, panes under the prices —
// with nothing lying over anything else and nothing left past the edge.
import { open, tally, sleep, BASE } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1280, height: 800 });
const { js, shot, load, send, issues, MOD } = b;
const S = (body) => js(`${MOD("chart.js")}.then(async (M) => { const S = M.chartState(); const ts = S.chart.timeScale(); ${body} })`);
const post = (path, body) => js(`fetch(${JSON.stringify(path)}, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: ${JSON.stringify(JSON.stringify(body))} }).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const SYM = "binance:BTCUSDT";

// at opens the chart afresh in a window of that size.
async function at(width, height, { mobile = false, ...keep } = {}) {
  await send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 2, mobile });
  await send("Emulation.setTouchEmulationEnabled", { enabled: mobile });
  await js(`(() => { for (const [k, v] of Object.entries(${JSON.stringify(keep)})) localStorage.setItem(k, v); })()`);
  await send("Page.navigate", { url: `${BASE}/grafik?t=${Date.now()}` });
  await sleep(4500);
}

// fit is what of the two bars is past the chart's edge, and what of the bar's
// figures lies over the session table, its chip or the price axis.
const fit = () => S(`
  const box = (n) => n.getBoundingClientRect(), area = document.querySelector('.chart-area'), a = box(area);
  const out = [...area.querySelectorAll('.chart-toolbar > *, .chart-toolbar button, .chart-status > *, .chart-status button')]
    .filter((n) => n.offsetWidth && !n.matches('.spacer') && (box(n).right > a.right + 0.5 || box(n).left < a.left - 0.5)).map((n) => n.id || n.className);
  const words = [...document.querySelectorAll('#legend-main .row > *')].filter((n) => n.offsetWidth).map(box), t = document.querySelector('.kl-table'), tb = t && !t.hidden ? box(t) : null;
  const over = words.filter((w) => (tb && w.right > tb.left && w.left < tb.right && w.bottom > tb.top && w.top < tb.bottom) || w.right > box(S.layer.stage).left + ts.width()).length;
  return { chart: Math.round(a.width), out, over, words: words.length, table: !!tb };`);

try {
  await load(SYM, "15m", 4000);
  const px = await js(`fetch('/api/quote?symbol=${SYM}').then((r) => r.json()).then((q) => q.price)`);
  await post("/api/demo/reset", { balance: 100000 });
  const o = await post("/api/demo/orders", { symbol: SYM, side: "long", type: "market", lots: 0.05, stop: Math.round(px * 0.9985), target: Math.round(px * 1.0012) });
  await post("/api/demo/orders", { symbol: SYM, side: "long", type: "limit", lots: 0.05, price: Math.round(px * 0.9978) });

  // Every control in reach at the sizes a window is given beside another.
  const sizes = [[747, 773, "demo"], [747, 773, ""], [900, 760, "demo"], [1000, 760, "demo"], [1100, 760, "alerts"], [1280, 800, "demo"]];
  const seen = [];
  for (const [w, h, pane] of sizes) { await at(w, h, { "demo.on": "1", "side.pane": pane }); seen.push({ w, pane, ...(await fit()) }); if (w === 747 && pane) await shot("fit_747"); }
  check("F1 dar pencerede de iki çubuğun bütün düğmeleri görünür", seen.every((s) => !s.out.length), JSON.stringify(seen.map((s) => [s.w, s.pane, s.chart, s.out])));
  check("F2 A Y D K satırı seans tablosuna, İstatistik'e ve eksene binmiyor", seen.every((s) => s.over === 0 && s.words > 1 && s.table), JSON.stringify(seen.map((s) => [s.w, s.pane, s.over, s.words])));

  // The timeframe in use stands for them all, and opens them.
  await at(747, 773, { "side.pane": "demo" });
  const folded = await js(`[...document.querySelectorAll('#tf-group .tf')].filter((n) => n.offsetWidth).map((n) => n.textContent || '▾').join()`);
  await js(`document.querySelector('#tf-group .tf.on').click()`); await sleep(400);
  const list = await js(`[...document.querySelectorAll('.rail-menu button .kbd')].map((n) => n.textContent)`);
  await js(`[...document.querySelectorAll('.rail-menu button')].find((n) => n.querySelector('.kbd')?.textContent === '5m').click()`); await sleep(2500);
  const five = await S(`return { iv: S.interval, on: document.querySelector('#tf-group .tf.on').textContent };`);
  check("F3 periyotlar tek düğmede, basınca hepsi açılıyor ve seçiliyor", folded === "15m,▾" && ["1m", "5m", "1h", "4h", "1d"].every((x) => list.includes(x)) && five.iv === "5m" && five.on === "5m", JSON.stringify({ folded, list, five }));
  await S(`await M.loadSymbol('${SYM}', '15m');`); await sleep(2000);

  // The stop, the entry, the target and an order within a few pixels: each
  // label and each price on the axis is read, and the last price keeps its place.
  const marks = () => js(`Promise.all([${MOD("demo.js")}, ${MOD("chart.js")}]).then(([d, c]) => { const S = c.chartState(); return {
    hits: d.demoHits().map(({ x, y, w, h, text, act, kind }) => ({ x, y, w, h, text, act, kind })), tags: S.layer.tagged, last: S.main.priceToCoordinate(S.candles.at(-1).close), h: S.layer.plot().h }; })`);
  await at(1280, 800, { "side.pane": "" });
  let m = await marks();
  const rows = [...new Set(m.hits.map((x) => x.y))].sort((a, b) => a - b), apart = (list) => list.every((x, i) => !i || x[0] >= list[i - 1][1] - 0.01);
  check("F4 yakın SL, TP, giriş ve emir etiketleri üst üste binmiyor", o.status === 200 && rows.length === 4 && rows.every((y, i) => !i || y - rows[i - 1] >= 18) && m.hits.filter((x) => x.text === "✕").length === 4, JSON.stringify({ rows, n: m.hits.length }));
  const held = m.tags.some(([from]) => Math.abs(from + 9 - m.last) < 1.5);
  check("F5 eksende beş fiyat ayrı ayrı, son fiyat yerinde", m.tags.length === 5 && apart([...m.tags].sort((a, b) => a[0] - b[0])) && (held || m.last > m.h - 80), JSON.stringify({ tags: m.tags, last: m.last }));

  // A label standing beside its line takes the line along from where it is.
  const stage = await js(`(() => { const r = document.getElementById('chart-stage').getBoundingClientRect(); return [r.left, r.top]; })()`);
  const sl = m.hits.find((x) => x.kind === "stop" && x.act === "drag"), before = (await js(`fetch('/api/demo').then((r) => r.json())`)).positions[0].stop;
  const from = await S(`return S.main.priceToCoordinate(${before});`), want = await S(`return S.main.coordinateToPrice(${from} + 40);`);
  const mouse = (type, x, y, more = {}) => send("Input.dispatchMouseEvent", { type, x: stage[0] + x, y: stage[1] + y, button: "left", clickCount: 1, ...more });
  const mx = sl.x + 6, my = sl.y + 9;
  await mouse("mouseMoved", mx, my, { button: "none", clickCount: 0 }); await mouse("mousePressed", mx, my, { buttons: 1 });
  for (let i = 1; i <= 8; i++) { await mouse("mouseMoved", mx, my + i * 5, { buttons: 1 }); await sleep(30); }
  await mouse("mouseReleased", mx, my + 40); await sleep(1500);
  const moved = (await js(`fetch('/api/demo').then((r) => r.json())`)).positions[0].stop, step = Math.abs(want - before) / 40;
  check("F6 kaymış etiketten sürükleyince SL 40 piksel iniyor, sıçramıyor", Math.abs(moved - want) <= step * 2.5, JSON.stringify({ before, want, moved, label: sl.y + 9, line: from }));

  // The crosshair's own price is not under the tags.
  m = await marks();
  await mouse("mouseMoved", 400, m.last + 4, { button: "none", clickCount: 0 }); await sleep(500);
  const bare = await S(`const o = S.layer.canvas, k = o.width / o.getBoundingClientRect().width; const at = (y) => o.getContext('2d').getImageData(Math.round((ts.width() + 30) * k), Math.round(y * k), 1, 1).data[3];
    return { cross: S.layer.cross, there: at(S.layer.cross), tag: at(S.layer.tagged.find(([a, b]) => b < S.layer.cross - 12 || a > S.layer.cross + 12)?.[0] + 4) };`);
  check("F7 imlecin fiyatı etiketlerin altında kalmıyor", bare.cross !== null && bare.there === 0 && bare.tag === 255, JSON.stringify(bare));
  await mouse("mouseMoved", 400, -30, { button: "none", clickCount: 0 });

  // With the prices at the top of the chart the labels stand under SAT / AL and
  // the legend, and an alert's under the session table, not behind them.
  // Far enough not to go off before it is looked at: it would leave the chart.
  const alarm = await post("/api/alerts", { symbol: SYM, kind: "price", cond: "cross", price: Math.round(px * 1.0015) });
  await at(1280, 800, { "side.pane": "" });
  const high = await S(`const e = S.candles.at(-1).close; const ps = S.chart.priceScale('right'); ps.applyOptions({ autoScale: false }); ps.setVisibleRange({ from: e * 0.95, to: e * 1.002 }); S.layer.redraw(); await new Promise((r) => setTimeout(r, 400)); S.layer.redraw();
    const st = S.layer.stage.getBoundingClientRect(), rel = (n) => { const r = n.getBoundingClientRect(); return { x: r.left - st.left, y: r.top - st.top, r: r.right - st.left, b: r.bottom - st.top }; };
    const d = await ${MOD("demo.js")}, a = await ${MOD("alerts.js")}, over = [...document.querySelectorAll('#demo-quick, #legend-main .row > *, .ind-row, .kl-table')].filter((n) => n.offsetWidth).map(rel);
    const marks = [...d.demoHits(), ...a.alertHits()], under = marks.filter((m) => over.some((o) => m.x < o.r && m.x + m.w > o.x && m.y < o.b - 1 && m.y + m.h > o.y));
    const y = S.main.priceToCoordinate(e); ps.applyOptions({ autoScale: true }); return { y, n: marks.length, alerts: a.alertHits().length, under: under.map((m) => [m.text, Math.round(m.x), Math.round(m.y)]), low: Math.max(...marks.map((m) => m.y + m.h)), h: S.layer.plot().h };`);
  check("F7b fiyat tepedeyken etiketler SAT/AL'ın, göstergelerin ve tablonun altında değil", alarm.status === 200 && high.y < 80 && high.n >= 10 && high.alerts === 2 && !high.under.length && high.low <= high.h, JSON.stringify(high));
  await js(`fetch('/api/alerts/${alarm.body?.id}', { method: 'DELETE' })`);

  // With panes under the prices the hours to come stay on the time axis.
  await at(1280, 800, { "side.pane": "", "indicators.v2": JSON.stringify([{ type: "ema", params: { length: 20 } }, { type: "rsi", params: {} }, { type: "macd", params: {} }]) });
  const hours = await S(`const o = S.layer.canvas, k = o.width / o.getBoundingClientRect().width, W = Math.round((ts.width() - 4) * k), x0 = Math.round((ts.logicalToCoordinate(S.candles.length - 1) + 40) * k);
    const ink = (from, to) => { const d = o.getContext('2d').getImageData(x0, Math.round(from * k), W - x0, Math.round((to - from) * k)).data; let n = 0; for (let i = 3; i < d.length; i += 4) if (d[i] > 60) n++; return n; };
    const H = S.layer.h, pane = S.layer.plot().h; return { pane, H, axis: ink(H - ts.height(), H), below: ink(pane + 2, H - ts.height() - 2), vals: [...document.querySelectorAll('#ind-legend .ind-vals span')].map((n) => n.textContent) };`);
  check("F8 RSI ve MACD altındayken gelecek saatler zaman ekseninde, panellerin üstünde değil", hours.pane < hours.H - 150 && hours.axis > 80 && hours.below === 0, JSON.stringify(hours));
  check("F9 gösterge değeri fiyat gibi yazılıyor", hours.vals.some((v) => /^\d{2,3},\d{3}\.\d\d$/.test(v)), JSON.stringify(hours.vals));
  await shot("fit_panes");
  // An indicator's own panel: its nine colours, and the line in the one picked.
  const tuned = await S(`document.querySelector('#ind-legend .ind-row[data-id] .ind-name').click(); await new Promise((r) => setTimeout(r, 300));
    const all = [...document.querySelectorAll('.ind-settings .swatches button')]; all[4]?.click(); await new Promise((r) => setTimeout(r, 200));
    return { n: all.length, picked: all[4]?.title, on: document.querySelector('.ind-settings .swatches button.on')?.title, own: Object.values(S.ind.list[0].colors || {}) };`);
  check("F9b gösterge ayarları açılıyor, seçilen renk çizgiye geçiyor", tuned.n === 9 && !!tuned.picked && tuned.on === tuned.picked && tuned.own.includes(tuned.picked), JSON.stringify(tuned));
  await js(`localStorage.setItem('indicators.v2', '[]')`);

  // One clock a page, both on the chart's zone, which it opens.
  const chart = await js(`({ top: !!document.getElementById('top-clock').offsetWidth, own: document.getElementById('chart-clock').textContent })`);
  await js(`(() => { const s = document.getElementById('tz-select'); s.value = '540'; s.dispatchEvent(new Event('change')); })()`); await sleep(1200);
  const tokyo = await js(`document.getElementById('chart-clock').textContent`);
  await js(`document.querySelector('.tab[data-view="home"]').click()`); await sleep(1500);
  const pano = await js(`({ shown: !!document.getElementById('top-clock').offsetWidth, text: document.getElementById('top-clock').textContent })`);
  check("F10 sayfada tek saat, ikisi de grafiğin diliminde", !chart.top && /UTC\+3$/.test(chart.own) && /UTC\+9$/.test(tokyo) && pano.shown && /UTC\+9$/.test(pano.text), JSON.stringify({ chart, tokyo, pano }));
  await js(`localStorage.setItem('tz', '180')`);

  // A phone: every timeframe in view, and an alert whose line runs behind
  // SAT / AL has its label under them, where it can be read and pressed.
  await at(390, 844, { mobile: true, "side.pane": "", "demo.on": "1" });
  const tf = await js(`(() => { const g = document.getElementById('tf-group'); return { w: g.clientWidth, all: g.scrollWidth, bar: document.querySelector('.lg-bar').offsetWidth > 0 }; })()`);
  const behind = await js(`import('@/chart.js').then((m) => { const q = document.getElementById('demo-quick').getBoundingClientRect(), s = document.getElementById('chart-stage').getBoundingClientRect(); return { price: m.chartState().main.coordinateToPrice((q.top + q.bottom) / 2 - s.top), bottom: q.bottom - s.top }; })`);
  const one = await post("/api/alerts", { symbol: SYM, kind: "price", cond: "cross", price: behind.price });
  await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(700);
  const lab = await js(`import('@/alerts.js').then((m) => m.alertHits().filter((h) => h.id === ${one.body?.id}).map((h) => ({ act: h.act, y: h.y })))`);
  check("F11 telefonda periyotlar sığıyor; SAT / AL'ın arkasından geçen alarmın etiketi onun altında ve düğmesiz", tf.all <= tf.w + 1 && tf.bar && lab.length === 1 && lab[0].act === "edit" && lab[0].y >= behind.bottom, JSON.stringify({ tf, behind, lab }));
  await js(`fetch('/api/alerts?id=${one.body?.id}', { method: 'DELETE' })`);

  for (const p of (await js(`fetch('/api/demo').then((r) => r.json())`)).positions) await post(`/api/demo/positions/${p.id}/close`, {});
  await post("/api/demo/reset", { balance: 100000 });
  check("F12 konsolda hata yok", issues.filter((x) => !/^http 400|status of 400|favicon/.test(x)).length === 0, JSON.stringify(issues.slice(0, 4)));
} catch (e) {
  check("beklenmedik hata", false, e.stack || String(e));
  await shot("fit_error").catch(() => {});
}
print(issues);
b.close();
process.exit(0);
