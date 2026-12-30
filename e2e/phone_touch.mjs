// e2e_phone_touch: every way a finger works the chart on a phone, sent as a
// phone's screen sends it: touch events, which the chart library follows
// (a mouse's checks in demo, alerts and navigation do not reach that path).
// A finger on something the chart carries — an alert, a demo position's or
// order's line, a drawing, the time axis — moves that and nothing else; a
// finger on the empty plot moves the chart; the page itself never moves.
import { open, tally, sleep, closing, answer } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19362, width: 390, height: 844, scale: 2, theme: "grafit" });
const { js, shot, issues, send } = b;
const touch = (type, points) => send("Input.dispatchTouchEvent", { type, touchPoints: points.map(([x, y], i) => ({ x, y, id: i })) });
// drag moves one finger or two from where they land to where they lift, in
// the steps a phone's screen reports them.
const drag = async (from, to, steps = 12) => {
  await touch("touchStart", from);
  for (let i = 1; i <= steps; i++) { await touch("touchMove", from.map(([x, y], k) => [x + (to[k][0] - x) * i / steps, y + (to[k][1] - y) * i / steps])); await sleep(16); }
  await touch("touchEnd", []);
  await sleep(500);
};
const tap = async (x, y) => { await touch("touchStart", [[x, y]]); await sleep(60); await touch("touchEnd", []); await sleep(500); };
const hold = async (x, y, ms = 700) => { await touch("touchStart", [[x, y]]); await sleep(ms); await touch("touchEnd", []); await sleep(400); };
const box = (sel) => js(`(() => { const n = document.querySelector(${JSON.stringify(sel)}); if (!n || !n.getClientRects().length) return null; const r = n.getBoundingClientRect(); return { t: r.top, b: r.bottom, l: r.left, r: r.right, h: r.height, w: r.width }; })()`);
const until = async (cond, ms = 10000) => { for (let t = 0; t < ms; t += 300) { try { if (await js(cond)) { await sleep(200); return true; } } catch { /* between documents */ } await sleep(300); } return false; };
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const chart = (body) => js(`import('@/chart.js').then((m) => { const S = m.chartState(); ${body} })`);

// geo is the plot in page coordinates: its corner, the pane's width and
// height (axes excluded), and the stage's bottom, where the time axis is.
const geo = () => chart(`const r = document.getElementById('chart-stage').getBoundingClientRect();
  return { l: r.left, t: r.top, w: S.chart.timeScale().width(), h: S.layer.h, bottom: r.bottom };`);
// view is what a pan or a zoom changes: the bars on screen, counted from
// the newest (so a bar that opens meanwhile does not read as a pan), and
// the prices at two fixed heights.
const view = () => chart(`const r = S.chart.timeScale().getVisibleLogicalRange(), n = S.candles.length;
  return { from: r.from - n, to: r.to - n, top: S.main.coordinateToPrice(100), low: S.main.coordinateToPrice(S.layer.h - 60),
    auto: S.chart.priceScale('right').options().autoScale, spacing: S.chart.timeScale().options().barSpacing };`);
const still = (a, z) => Math.abs(a.from - z.from) < 0.01 && Math.abs(a.to - z.to) < 0.01 && a.top === z.top;
const yOf = (p) => chart(`return S.main.priceToCoordinate(${p});`);
const priceAt = (y) => chart(`return S.main.coordinateToPrice(${y});`);
// page: the page itself, which a finger on the chart must never move.
const page = () => js(`({ scroll: document.scrollingElement.scrollTop, zoom: visualViewport.scale })`);
const pageStill = (p) => p.scroll === 0 && p.zoom === 1;
const menus = () => js(`[...document.querySelectorAll('.draw-ctx')].map((m) => m.querySelector('.grp')?.textContent || m.querySelector('button')?.textContent || '')`);
const shut = () => js(`document.querySelectorAll('.draw-ctx').forEach((m) => m.remove())`);
const dialog = async () => !!(await box("#alert-pop"));
const near = (a, z, tol) => Math.abs(a - z) <= tol;
// rowsOf is the open menu's name and rows; pick presses one of them.
const rowsOf = () => js(`[...(document.querySelector('.draw-ctx')?.children || [])].map((n) => n.textContent)`);
// labelAt is the middle of a demo label's part, on the page; sheetSays what a
// phone's sheet shows, null while it is not up; press one of its buttons.
const labelAt = (text) => js(`import('@/demo.js').then((d) => { const s = document.getElementById('chart-stage').getBoundingClientRect(), h = d.demoHits().find((h) => ${text}.test(h.text)); return h ? [s.left + h.x + h.w / 2, s.top + h.y + h.h / 2] : null; })`);
const sheetSays = (pane) => js(`(() => { const p = document.getElementById('sp-${pane}'); return p.hidden || document.getElementById('side-panel').hidden ? null : { head: p.querySelector('.pz-head').innerText.replace(/\\s+/g, ' '), acts: [...p.querySelectorAll('.pz-acts button')].map((b) => b.textContent).join('|') }; })()`);
const press = (pane, text) => js(`[...document.querySelectorAll('#sp-${pane} .pz-acts button')].find((b) => b.textContent === ${JSON.stringify(text)})?.click()`);
const pick = async (text) => {
  const r = await js(`(() => { const n = [...document.querySelectorAll('.draw-ctx button')].find((x) => x.textContent === ${JSON.stringify(text)}); if (!n) return null; const r = n.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2]; })()`);
  if (r) await tap(...r);
  return !!r;
};

try {
  // The demo account on, so its positions and orders are on the chart.
  await js(`localStorage.setItem('demo.on', '1')`);
  await send("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  await js(`location.assign('/grafik/BTCUSDT/15m')`);
  await until(`document.getElementById('chart-symbol')?.textContent === 'BTCUSDT' && (window.terminal?.chartState?.()?.candles?.length || 0) >= 100`);
  await sleep(2000);
  let g = await geo();
  const P = (fx, fy) => [g.l + g.w * fx, g.t + g.h * fy];

  /* ── the empty plot and the axes ─────────────────────────────────── */

  let v0 = await view();
  await drag([P(0.6, 0.5)], [P(0.3, 0.5)]);
  let v1 = await view();
  check("PT1 boş grafikte tek parmak grafiği kaydırıyor, sayfa yerinde",
    v1.to - v0.to > 5 && pageStill(await page()), JSON.stringify({ v0, v1, page: await page() }));

  await drag([P(0.5, 0.35)], [P(0.5, 0.6)]);
  const v2 = await view();
  check("PT2 dikey sürükleme grafiği aşağı-yukarı taşıyor, otomatik ölçek kapanıyor",
    v1.auto && !v2.auto && v2.top !== v1.top, JSON.stringify({ before: v1, after: v2 }));
  await chart(`S.chart.priceScale('right').applyOptions({ autoScale: true }); return 0;`);

  // Far into the past, then back with the button that brings the present.
  for (let i = 0; i < 3; i++) await drag([P(0.1, 0.5)], [P(0.95, 0.5)], 8);
  const past = await view();
  const back = await box("#btn-realtime");
  if (back) await tap(back.l + back.w / 2, back.t + back.h / 2);
  await sleep(600);
  const now = await view();
  check("PT3 geçmişe kaydırınca çıkan son bara dön düğmesi dokunuşla çalışıyor",
    past.to < -40 && !!back && now.to >= -1, JSON.stringify({ past: past.to, back: !!back, now: now.to }));

  const p0 = await view();
  await drag([P(0.42, 0.5), P(0.58, 0.5)], [P(0.12, 0.5), P(0.88, 0.5)]);
  const p1 = await view();
  check("PT4 iki parmak grafiği yakınlaştırıyor, sayfayı değil",
    (p1.to - p1.from) < (p0.to - p0.from) * 0.8 && pageStill(await page()), JSON.stringify({ p0, p1, page: await page() }));

  // The time axis: pulling right packs the bars (TradingView's direction).
  const t0 = await view();
  await drag([[g.l + g.w * 0.3, g.bottom - 12]], [[g.l + g.w * 0.75, g.bottom - 12]]);
  const t1 = await view();
  check("PT5 zaman ekseninde parmak sağa çekince barlar sıklaşıyor", t1.spacing < t0.spacing * 0.9, JSON.stringify({ before: t0.spacing, after: t1.spacing }));

  // The price axis is the library's: a drag up or down stretches the scale.
  const a0 = await view();
  await drag([[g.l + g.w + 25, g.t + g.h * 0.35]], [[g.l + g.w + 25, g.t + g.h * 0.6]]);
  const a1 = await view();
  check("PT6 fiyat ekseninde dikey sürükleme ölçeği esnetiyor",
    a0.auto && !a1.auto && Math.abs((a1.top - a1.low) - (a0.top - a0.low)) > Math.abs(a0.top - a0.low) * 0.05, JSON.stringify({ a0, a1 }));

  // From here the scale holds still, the present on screen, the bars with
  // room above and below, so a line stays where it was measured.
  await chart(`S.chart.timeScale().applyOptions({ barSpacing: 8 }); S.chart.timeScale().scrollToRealTime();
    S.chart.priceScale('right').applyOptions({ autoScale: true, scaleMargins: { top: 0.3, bottom: 0.3 } }); return 0;`);
  await sleep(600);
  await chart(`S.chart.priceScale('right').applyOptions({ autoScale: false }); return 0;`);
  await sleep(300);
  g = await geo();

  /* ── an alert ────────────────────────────────────────────────────── */

  const made = (await api("/api/alerts", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", kind: "price", price: await priceAt(Math.round(g.h * 0.45)), cond: "cross" }) })).body;
  await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(600);
  const alertNow = async () => ((await api("/api/alerts")).body?.alerts || []).find((a) => a.id === made.id) || null;
  const xL = g.l + g.w * 0.3;
  // dragAlert puts a finger `off` px from the line, drifting sideways as a
  // thumb does, and moves it `dy` px: the line goes as far as the finger.
  const dragAlert = async (off, dy) => {
    const y = await yOf((await alertNow()).price);
    const before = await view();
    await drag([[xL, g.t + y + off]], [[xL + 40, g.t + y + off + dy]]);
    await sleep(800);
    const after = await view();
    const want = await priceAt(y + dy), px = Math.abs((await priceAt(y + dy + 1)) - want);
    return { now: (await alertNow())?.price, want, px, still: still(before, after), menus: (await menus()).length, menu: await menus(), dialog: await dialog(), page: await page() };
  };
  const da = await dragAlert(0, 60);
  check("PT7 alarm çizgisi parmakla taşınıyor, grafik kımıldamıyor",
    near(da.now, da.want, da.px * 4) && da.still && da.menus === 0 && !da.dialog && pageStill(da.page), JSON.stringify({ was: made.price, ...da }));
  // A thumb is no needle: it lands a little off the line.
  const db = await dragAlert(17, 60);
  check("PT7b parmak çizginin 17 px yanına bassa da alarmı tutuyor, çizgi parmağın altına sıçramıyor",
    near(db.now, db.want, db.px * 4) && db.still && db.menus === 0 && !db.dialog, JSON.stringify(db));
  const moved = await alertNow();

  let yA = await yOf(moved.price);
  let vb, va;
  await tap(xL, g.t + yA);
  const opened = await dialog();
  await js(`document.getElementById('alert-pop')?.setAttribute('hidden', '')`);
  check("PT8 alarm çizgisine dokununca alarm düzenlemeye açılıyor", opened, JSON.stringify({ opened }));

  vb = await view();
  await hold(xL, g.t + yA + 8);
  const held = { menus: await menus(), dialog: await dialog(), price: (await alertNow())?.price };
  va = await view();
  check("PT9 alarm çizgisinde basılı tutunca alarm menüsü açılıyor, parmak kalkınca menü yerinde, düzenleme açılmıyor",
    held.menus.length === 1 && held.menus[0] === "Alarm" && !held.dialog && held.price === moved.price && still(vb, va), JSON.stringify(held));
  await shut();
  await js(`document.getElementById('alert-pop')?.setAttribute('hidden', '')`);

  // A phone's label is its price alone, with no ✕ under the thumb; the form a
  // tap opens deletes the alert.
  const rmX = await js(`import('@/alerts.js').then((m) => { for (let x = ${g.w} + 60; x > ${g.w / 2}; x -= 2) if (m.alertTipAt(x, ${yA}) === 'Alarmı sil') return x; return null; })`);
  await drag([[xL, g.t + yA]], [[xL + 90, g.t + yA]]);
  const swiped = { there: !!(await alertNow()), dialog: await dialog() };
  await tap(xL, g.t + yA);
  await js(`[...document.querySelectorAll('#alert-pop .alert-foot button')].find((x) => x.textContent === 'Sil')?.click()`);
  const offChart = await js(`import('@/alerts.js').then((m) => m.alertAt(${Math.round(xL - g.l)}, ${yA}) === null)`);
  // Gone from the server once the toast's undo has run out (5 s).
  await sleep(5800);
  check("PT10 telefonda alarm etiketinde ✕ yok; yana kaydırma alarma dokunmuyor, dokununca açılan formdaki Sil siliyor",
    rmX === null && swiped.there && !swiped.dialog && offChart && !(await alertNow()), JSON.stringify({ rmX, swiped, offChart }));

  /* ── a demo position and a pending order ─────────────────────────── */

  const ask = await js(`import('@/core.js').then((m) => { const q = m.quotes.get('binance:BTCUSDT'); return q.ask > 0 ? q.ask : q.price; })`);
  const yE = await yOf(ask);
  const r2 = (p) => Math.round(p * 100) / 100;
  // The target stands below the trade buttons, which lie over the chart's top:
  // where the price is high, 110 px above it is under them.
  const under = await js(`document.querySelector('.dq-mid').getBoundingClientRect().bottom`);
  const stop = r2(await priceAt(yE + 110)), target = r2(await priceAt(yE - Math.min(110, g.t + yE - under - 26)));
  await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1, price: 0, stop, target }) });
  await sleep(1500);
  const demoNow = async () => (await api("/api/demo")).body || { positions: [], orders: [] };
  const mine = (v) => v.positions.find((p) => p.symbol === "binance:BTCUSDT" && near(p.stop, stop, 0.02)) || null;
  let pos = mine(await demoNow());
  // A point on a demo line clear of its labels, found by the tip the mouse
  // would get there. The finger, off px beside the line, has to land on the
  // chart: at some prices the trade buttons lie over that end of the line.
  const lineX = (y, tip, off = 0) => js(`import('@/demo.js').then((d) => { for (let x = ${Math.round(g.w * 0.05)}; x < ${Math.round(g.w * 0.8)}; x += 6) if (${tip}.test(d.demoTipAt(x, ${y})) && document.elementFromPoint(${g.l} + x, ${g.t + y + off})?.tagName === 'CANVAS') return x; return null; })`);
  const dragDemo = async (y, tip, dy, off = 0) => {
    const x = await lineX(y, tip, off);
    if (x === null) return { x };
    const before = await view();
    await drag([[g.l + x, g.t + y + off]], [[g.l + x + 40, g.t + y + off + dy]]);
    await sleep(1500);
    const after = await view();
    return { x, still: still(before, after), want: await priceAt(y + dy), px: Math.abs((await priceAt(y + dy + 1)) - (await priceAt(y + dy))), menus: (await menus()).length };
  };
  if (pos) {
    const sl = await dragDemo(await yOf(pos.stop), "/^Stop loss: sürükleyerek/", 50);
    const p2 = mine(await demoNow()) || (await demoNow()).positions.find((p) => p.id === pos.id);
    check("PT11 demo SL çizgisi parmakla taşınıyor, grafik kımıldamıyor",
      sl.x !== null && p2 && near(p2.stop, sl.want, sl.px * 4) && sl.still && sl.menus === 0, JSON.stringify({ was: stop, now: p2?.stop, ...sl }));
    const tp = await dragDemo(await yOf(pos.target), "/^Take profit: sürükleyerek/", -50, -17);
    const p3 = (await demoNow()).positions.find((p) => p.id === pos.id);
    check("PT12 demo TP çizgisi parmakla taşınıyor (parmak 17 px yanında), grafik kımıldamıyor",
      tp.x !== null && p3 && near(p3.target, tp.want, tp.px * 4) && tp.still && tp.menus === 0, JSON.stringify({ was: target, now: p3?.target, ...tp }));
    pos = p3 || pos;

    // The system takes the finger mid-drag (iOS's own gestures do): the
    // stop stays where it was, and the next tap elsewhere sends nothing.
    const ySL = await yOf(pos.stop);
    const xs = await lineX(ySL, "/^Stop loss: sürükleyerek/");
    if (xs !== null) {
      await touch("touchStart", [[g.l + xs, g.t + ySL]]);
      for (let i = 1; i <= 6; i++) { await touch("touchMove", [[g.l + xs, g.t + ySL + i * 8]]); await sleep(16); }
      await touch("touchCancel", []);
      await sleep(400);
      await tap(...P(0.5, 0.15));
      await sleep(1200);
    }
    const p4 = (await demoNow()).positions.find((p) => p.id === pos.id);
    check("PT12b sürükleme yarıda iptal olursa SL yerinde kalıyor, sonraki dokunuş onu taşımıyor",
      xs !== null && p4 && p4.stop === pos.stop, JSON.stringify({ was: pos.stop, now: p4?.stop, xs }));
  } else {
    check("PT11 demo pozisyon açıldı", false, JSON.stringify(await demoNow()).slice(0, 200));
  }
  await shot("phone_touch_demo");

  // The chart glides for a second after a flick; a finger that takes the
  // stop meanwhile stops it, as one on the empty plot does.
  if (pos) {
    const y = await yOf(pos.stop);
    const xs = await lineX(y, "/^Stop loss: sürükleyerek/");
    const at = () => chart(`const t = S.chart.timeScale(); return t.scrollPosition() * t.options().barSpacing;`);
    // Where no line is in a finger's reach: prices differ from run to run.
    const open = await js(`Promise.all([import('@/demo.js'), import('@/alerts.js')]).then(([d, a]) => { const x = ${g.w * 0.3};
      for (let y = 100; y < ${g.h - 120}; y += 5) if (d.demoReach(x, y, 24) === Infinity && !a.alertAt(x, y, 24)) return y; return null; })`);
    const flick = async () => { for (let i = 0; i <= 7; i++) { await touch(i ? "touchMove" : "touchStart", [[g.l + g.w * 0.3 + i * 16, g.t + open]]); await sleep(8); } await touch("touchEnd", []); await sleep(90); };
    const f0 = await at();
    await flick();
    const f1 = await at(); await sleep(250); const f2 = await at(); // left alone it glides
    await sleep(1500);
    await flick();
    await touch("touchStart", [[g.l + xs, g.t + y]]);
    await sleep(60);
    const h0 = await at(); await sleep(500); const h1 = await at();
    await touch("touchCancel", []);
    check("PT12c kaydırmanın ardından SL tutulunca grafik süzülmeyi bırakıyor",
      xs !== null && Math.abs(f2 - f1) > 5 && Math.abs(h1 - h0) < 0.5, JSON.stringify({ xs, open, flick: f1 - f0, glide: f2 - f1, held: h1 - h0 }));
    await chart(`S.chart.timeScale().scrollToRealTime(); return 0;`);
    await sleep(1200);
  }

  const limit = r2(await priceAt(yE - 60));
  await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "short", type: "limit", lots: 0.1, price: limit, stop: 0, target: 0 }) });
  await sleep(1500);
  const ord = (await demoNow()).orders.find((o) => o.symbol === "binance:BTCUSDT" && near(o.price, limit, 0.02));
  if (ord) {
    const od = await dragDemo(await yOf(ord.price), "/^Bekleyen demo emir: sürükleyerek/", -40);
    const o2 = (await demoNow()).orders.find((o) => o.id === ord.id);
    check("PT13 bekleyen demo emir parmakla taşınıyor, grafik kımıldamıyor",
      od.x !== null && o2 && near(o2.price, od.want, od.px * 4) && od.still && od.menus === 0, JSON.stringify({ was: ord.price, now: o2?.price, ...od }));
    // A tap on its label opens the order, and what can be done with it.
    const at = await labelAt(/limit/);
    if (at) await tap(...at);
    const asked = { sheet: await sheetSays("order"), there: !!(await demoNow()).orders.find((o) => o.id === ord.id) };
    await press("order", "Emri iptal et");
    await sleep(1200);
    const left = (await demoNow()).orders.find((o) => o.id === ord.id);
    check("PT14 emrin etiketine dokununca emrin sayfası açılıyor, Emri iptal et iptal ediyor",
      !!at && asked.there && /Sat limit 0\.1 lot/.test(asked.sheet.head) && asked.sheet.acts === "Emri iptal et" && !left && (await sheetSays("order")) === null, JSON.stringify({ at, ...asked, left: !!left }));
    if (left) await js(`fetch('/api/demo/orders/${ord.id}', { method: 'DELETE' })`);
  } else {
    check("PT13 bekleyen demo emir verildi", false, JSON.stringify(await demoNow()).slice(0, 200));
  }
  if (pos) {
    // A thumb that lands on the label and moves the chart: the chart moves and
    // the position is not touched. It moves at once, as a swipe does: held for
    // a quarter of a second it would read the price instead (PT19).
    const at = await labelAt(/^Long/), open = async () => !!(await demoNow()).positions.find((p) => p.id === pos.id);
    const acts = await js(`import('@/demo.js').then((d) => d.demoHits().filter((h) => /^(close|half|be|clear|cancel)$/.test(h.act || '')).length)`);
    const before = await view();
    if (at) await drag([at], [[at[0] + 90, at[1]]], 10);
    const panned = await view(), kept = { open: await open(), sheet: await sheetSays("position") };
    check("PT15 telefonda etiketlerde düğme yok; etiketten başlayan kaydırma grafiği kaydırıyor, pozisyon açık kalıyor",
      !!at && acts === 0 && kept.open && !kept.sheet && before.from - panned.from > 5, JSON.stringify({ at, acts, ...kept, from: before.from, to: panned.from }));
    await chart(`S.chart.timeScale().scrollToRealTime(); return 0;`); await sleep(1200);
    const again = await labelAt(/^Long/);
    // Seven pixels under it: a thumb means the label it nearly hits.
    if (again) await tap(again[0], again[1] + 15);
    const asked = { sheet: await sheetSays("position"), there: await open() };
    await shot("phone_touch_label");
    await press("position", "Pozisyonu kapat"); await sleep(400);
    const sure = { ...await closing(js), there: await open() };
    await answer(js); await sleep(1300);
    const still_open = await open();
    check("PT15b pozisyonun etiketine dokununca ayrıntısı açılıyor, Pozisyonu kapat sorup kapatıyor, sayfa da gidiyor",
      !!again && sure.title === "Pozisyon kapatılsın mı?" && sure.there && asked.there && /Long 0\.1 lot/.test(asked.sheet?.head) && /Başabaşa çek\|Yarısını kapat\|Pozisyonu kapat/.test(asked.sheet?.acts) && !still_open && (await sheetSays("position")) === null, JSON.stringify({ ...asked, sure, open: still_open }));
    if (still_open) await api(`/api/demo/positions/${pos.id}/close`, { method: "POST", body: "{}" });
  }

  /* ── a button over the chart ─────────────────────────────────────── */

  // SAT stands over the chart inside the same box: an alert whose line runs
  // under it must not hear the tap.
  {
    const sat = await box("#dq-sell");
    const under = (await api("/api/alerts", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", kind: "price", price: await priceAt(sat.t + sat.h / 2 - g.t), cond: "cross" }) })).body;
    await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(600);
    const runs = await js(`import('@/alerts.js').then((m) => m.alertAt(${sat.l + sat.w / 2 - g.l}, ${sat.t + sat.h / 2 - g.t}, 20) !== null)`);
    await tap(sat.l + sat.w / 2, sat.t + sat.h / 2);
    const got = { runs, ticket: !!(await box("#demo-ticket")), form: await dialog() };
    check("PT15c SAT'ın altından geçen alarm dokunuşu duymuyor: yalnız emir fişi açılıyor", got.runs && got.ticket && !got.form, JSON.stringify(got));
    await js(`document.querySelector('#demo-ticket [data-act="close"]')?.click()`);
    await api(`/api/alerts?id=${under.id}`, { method: "DELETE" });
    await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(400);
  }

  /* ── reading a price ─────────────────────────────────────────────── */

  // finger plays one finger from inside the page, sample by sample: [ms, x,
  // y] from where it lands. Chrome keeps a touch's first 15 px to itself, an
  // iPhone reports them all, and they are what is at stake here. It answers
  // with what the chart did, at the end and at each "look".
  // How far the bars went is read at the plot's right edge, which they are held
  // to: the left one also moves when a longer price widens the axis mid-swipe.
  const finger = (x, y, samples) => chart(`const el = document.elementFromPoint(${x}, ${y}), logical = () => S.chart.timeScale().getVisibleLogicalRange().to;
    const fire = (type, x, y) => {
      const t = new Touch({ identifier: 7, target: el, clientX: x, clientY: y, pageX: x, pageY: y }), up = type === 'end';
      const base = { bubbles: true, cancelable: true, composed: true };
      el.dispatchEvent(new PointerEvent({ start: 'pointerdown', move: 'pointermove', end: 'pointerup' }[type], { ...base, pointerId: 7, pointerType: 'touch', isPrimary: true, clientX: x, clientY: y, button: type === 'move' ? -1 : 0, buttons: up ? 0 : 1 }));
      el.dispatchEvent(new TouchEvent('touch' + type, { ...base, touches: up ? [] : [t], targetTouches: up ? [] : [t], changedTouches: [t] }));
    };
    let cross = null; const onX = (p) => { cross = p.point ? [Math.round(p.point.x), Math.round(p.point.y)] : null; };
    S.chart.subscribeCrosshairMove(onX);
    const from = logical(), looks = [];
    const look = () => looks.push({ pan: +((logical() - from) * S.chart.timeScale().options().barSpacing).toFixed(1), cross, auto: S.chart.priceScale('right').options().autoScale, menus: document.querySelectorAll('.draw-ctx').length });
    const wait = (ms) => new Promise((r) => setTimeout(r, ms));
    return (async () => {
      fire('start', ${x}, ${y});
      let t = 0, lx = ${x}, ly = ${y};
      for (const [ms, dx, dy] of ${JSON.stringify(samples)}) { await wait(ms - t); t = ms; if (dx === 'look') { look(); continue; } lx = ${x} + dx; ly = ${y} + dy; fire('move', lx, ly); }
      await wait(40); look(); fire('end', lx, ly); await wait(60); look();
      S.chart.unsubscribeCrosshairMove(onX);
      return looks;
    })();`);
  const line = (t0, t1, dx, dy, n = 10) => Array.from({ length: n }, (_, i) => [t0 + (t1 - t0) * (i + 1) / n, dx * (i + 1) / n, dy * (i + 1) / n]);
  await chart(`S.chart.priceScale('right').applyOptions({ autoScale: true }); return 0;`);
  await sleep(500);
  const [rx, ry] = P(0.45, 0.2);

  // A thumb wavers 8 px while the crosshair is on its way, then reads down
  // the chart: the crosshair comes, and neither the bars nor the scale move.
  const read = await finger(rx, ry, [...line(20, 200, 8, 3), [300, "look"], ...line(320, 520, 12, 70)]);
  check("PT19 titreyen parmakta imleç geliyor, grafik kımıldamıyor, otomatik ölçek açık kalıyor",
    !!read[0].cross && read.every((l) => l.pan === 0 && l.auto && l.menus === 0) && Math.abs(read[1].cross[1] - Math.round(ry - g.t + 70)) <= 2, JSON.stringify(read));
  // The crosshair is up: the next finger moves it from its first pixels.
  const again = await finger(rx, ry, [...line(16, 100, 0, 8, 5), [120, "look"]]);
  check("PT19b açık imleç sonraki dokunuşta ilk piksellerden geliyor",
    again[0].cross && read[1].cross && again[0].cross[1] - read[1].cross[1] === 8 && again[0].pan === 0, JSON.stringify({ was: read[1].cross, again }));
  await finger(rx, ry, []); // a tap takes it down
  // Into the past: there is room that way wherever the view is.
  const swipe = await finger(rx, ry, [...line(16, 160, 90, 4)]);
  check("PT20 hızlı kaydırmada grafik parmağın en çok 8 px gerisinde, imleç çıkmıyor",
    Math.abs(swipe[0].pan) > 82 && !swipe[0].cross, JSON.stringify(swipe));
  await sleep(1300);

  // Held still the price can be read; the menu comes when the finger lifts.
  const long = await finger(rx, ry, [[700, "look"]]);
  check("PT21 basılı tutarken fiyat menüsü imlecin üstüne açılmıyor, parmak kalkınca açılıyor",
    !!long[0].cross && long[0].menus === 0 && long.at(-1).menus === 1, JSON.stringify(long));
  await shut(); await finger(rx, ry, []); await sleep(300);

  // The lines stay on the candles while the chart moves up or down. Nothing
  // but the gesture repaints them between two prices: without it they stayed
  // behind, up to 66 px on an iPhone, until the next price came. A move that
  // comes after the frame it is measured in counts as 3 px.
  await chart(`const L = S.layer, real = L.redraw, p = S.main.coordinateToPrice(200), at = () => S.main.priceToCoordinate(p);
    let painted = at(), on = true, worst = 0;
    L.redraw = function () { real.call(this); painted = at(); };
    const frame = () => setTimeout(() => { worst = Math.max(worst, Math.abs(at() - painted)); if (on) requestAnimationFrame(frame); }, 0);
    requestAnimationFrame(frame);
    window.__unwatch = () => { on = false; delete L.redraw; return { worst, moved: at() - 200, coarse: L.coarsePointer }; };
    return 0;`);
  await finger(rx, ry, line(16, 500, 0, 90, 30));
  const apart = await js(`window.__unwatch()`);
  check("PT22 dikey kaydırmada çizgiler mumlarla birlikte gidiyor",
    apart.coarse && apart.moved > 80 && apart.worst < 7, JSON.stringify(apart));

  // Back to a scale that holds still, the present on screen.
  await chart(`S.chart.timeScale().scrollToRealTime(); S.chart.priceScale('right').applyOptions({ autoScale: true }); return 0;`);
  await sleep(800);
  await chart(`S.chart.priceScale('right').applyOptions({ autoScale: false }); return 0;`);
  await sleep(300);

  /* ── a drawing ───────────────────────────────────────────────────── */

  // Drawings are made and edited with a mouse: on a touchscreen the layer
  // stands back (drawings.js, coarsePointer) and the chart has the finger.
  // One drawn on the desktop shows on the phone, a drag over it moves the
  // chart, and a long press opens its menu.
  const yD = Math.round(g.h * 0.62);
  const item = await chart(`S.layer.setTool('horizontal'); return S.layer.commit([S.layer.toPoint(${Math.round(g.w * 0.5)}, ${yD})]).then(() => {
    const i = S.layer.items.at(-1); return i ? { id: i.id, price: i.points[0].price } : null; });`);
  await js(`import('@/drawui.js').then((m) => m.setActiveTool(null))`); await sleep(300);
  const drawn = (id) => chart(`return S.layer.items.find((x) => x.id === ${JSON.stringify(id)})?.points[0].price ?? null;`);
  if (item) {
    const y0 = await yOf(item.price);
    const vd = await view();
    await drag([[g.l + g.w * 0.3, g.t + y0]], [[g.l + g.w * 0.3 - 60, g.t + y0 + 40]]);
    const vd2 = await view();
    const after = await drawn(item.id);
    check("PT16 masaüstünde çizilmiş çizginin üstünde parmak grafiği kaydırıyor, çizgi yerinde",
      !still(vd, vd2) && after === item.price && (await menus()).length === 0, JSON.stringify({ was: item.price, now: after, vd, vd2 }));

    const y1 = await yOf(item.price);
    await hold(g.l + g.w * 0.3, g.t + y1);
    const dm = { menus: await menus(), price: await drawn(item.id) };
    check("PT17 çizimde basılı tutunca çizimin menüsü açılıyor, parmak kalkınca yerinde",
      dm.menus.length === 1 && dm.menus[0] === "Yatay çizgi" && dm.price === item.price, JSON.stringify(dm));
    await shut();
    await chart(`S.layer.selected = ${JSON.stringify(item.id)}; return S.layer.deleteSelected().then(() => 0);`);
    await sleep(500);
  } else {
    check("PT16 çizim kondu", false, "commit bir çizim bırakmadı");
  }

  /* ── a wide touchscreen ──────────────────────────────────────────── */

  // A tablet has the desktop's labels, buttons and all. A ✕ is 21 px wide and
  // closes at market: landing on one says nothing yet, a tap names what the
  // label does, and that is what is pressed.
  {
    await send("Emulation.setDeviceMetricsOverride", { width: 1024, height: 768, deviceScaleFactor: 2, mobile: true });
    await js(`localStorage.setItem('side.pane', ''); location.assign('/grafik/BTCUSDT/15m')`);
    await until(`document.getElementById('chart-symbol')?.textContent === 'BTCUSDT' && (window.terminal?.chartState?.()?.candles?.length || 0) >= 100`);
    await sleep(2000);
    await chart(`S.chart.timeScale().scrollToRealTime(); S.chart.priceScale('right').applyOptions({ autoScale: true, scaleMargins: { top: 0.35, bottom: 0.35 } }); return 0;`); await sleep(600);
    await chart(`S.chart.priceScale('right').applyOptions({ autoScale: false }); return 0;`); await sleep(300);
    g = await geo();
    const seen = await priceAt(Math.round(g.h * 0.2)), under = await priceAt(Math.round(g.h * 0.8));
    const bell = (await api("/api/alerts", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", kind: "price", price: seen, cond: "cross" }) })).body;
    await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1, price: 0, stop: 0, target: 0 }) });
    await api("/api/demo/orders", { method: "POST", body: JSON.stringify({ symbol: "binance:BTCUSDT", side: "long", type: "limit", lots: 0.1, price: r2(under), stop: 0, target: 0 }) });
    await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(1500);
    const there = async () => ((await api("/api/alerts")).body?.alerts || []).some((a) => a.id === bell.id);
    const bin = await js(`import('@/alerts.js').then((m) => { const s = document.getElementById('chart-stage').getBoundingClientRect(), h = m.alertHits().find((h) => h.act === 'remove' && h.id === ${bell.id}); return h ? [s.left + h.x + h.w / 2, s.top + h.y + h.h / 2] : null; })`);
    const shown = () => js(`import('@/alerts.js').then((m) => m.alertHits().some((h) => h.id === ${bell.id}))`);
    if (bin) await drag([bin], [[bin[0] - 90, bin[1]]]);
    const swiped = { there: await shown(), dialog: await dialog() };
    if (bin) await tap(...bin);
    const off = !(await shown());
    // Gone from the server once the toast's undo has run out (5 s).
    await sleep(5800);
    check("PT30 tablette alarmın ✕'inden başlayan yana kaydırma alarmı silmiyor, dokunuş siliyor", !!bin && swiped.there && !swiped.dialog && off && !(await there()), JSON.stringify({ bin, swiped, off }));

    const one = async () => { const v = await demoNow(); return { pos: v.positions.find((p) => p.symbol === "binance:BTCUSDT"), order: v.orders.find((o) => near(o.price, r2(under), 0.02)) }; };
    const cross = (act) => js(`import('@/demo.js').then((d) => { const s = document.getElementById('chart-stage').getBoundingClientRect(), h = d.demoHits().find((h) => h.act === ${JSON.stringify(act)}); return h ? [s.left + h.x + h.w / 2, s.top + h.y + h.h / 2] : null; })`);
    const xo = await cross("cancel");
    if (xo) await tap(...xo);
    const order = { at: xo, menu: await rowsOf(), there: !!(await one()).order };
    await shot("phone_touch_tablet");
    await pick("Emri iptal et"); await sleep(1200);
    check("PT31 tablette emrin ✕'ine dokununca adıyla soruluyor, seçince emir iptal", !!xo && order.there && order.menu.join() === "Al limit 0.1,Emri iptal et" && !(await one()).order, JSON.stringify(order));

    const CLOSE = "Pozisyonu piyasa fiyatından kapat", xp = await cross("close"), before = await view();
    if (xp) await drag([xp], [[xp[0] + 90, xp[1]]], 10);
    const panned = await view(), kept = { open: !!(await one()).pos, menus: (await menus()).length };
    await chart(`S.chart.timeScale().scrollToRealTime(); return 0;`); await sleep(1200);
    const xq = await cross("close");
    if (xq) await tap(...xq);
    const asked = { menu: await rowsOf(), there: !!(await one()).pos };
    await pick(CLOSE); await sleep(1500);
    check("PT32 tablette pozisyonun ✕'inden başlayan kaydırma grafiği kaydırıyor; dokununca adıyla soruluyor, seçince kapanıyor",
      !!xp && kept.open && kept.menus === 0 && before.from - panned.from > 5 && asked.there && asked.menu[0] === "Long 0.1" && asked.menu.includes("Yarısını piyasa fiyatından kapat") && asked.menu.at(-1) === CLOSE && !(await one()).pos,
      JSON.stringify({ kept, from: before.from, to: panned.from, asked }));
    if (await there()) await api(`/api/alerts?id=${bell.id}`, { method: "DELETE" });
    for (const p of (await demoNow()).positions) await api(`/api/demo/positions/${p.id}/close`, { method: "POST", body: "{}" });
  }

  check("PT18 konsol temiz", issues.length === 0, issues.join(" | "));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
