// e2e_phone: the panel on a phone — an app's shell. The top bar fits, the
// pages are on a bar at the bottom, the chart fills what is between them,
// the chart's panes open as a sheet over it, and nothing moves sideways.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19360, width: 390, height: 844, scale: 2, theme: "grafit" });
const { js, shot, issues, send } = b;
// A thumb: touch events as a phone's screen sends them.
const touch = (type, points) => send("Input.dispatchTouchEvent", { type, touchPoints: points.map(([x, y], i) => ({ x, y, id: i })) });
const drag = async (from, to, steps = 10) => {
  await touch("touchStart", from);
  for (let i = 1; i <= steps; i++) { await touch("touchMove", from.map(([x, y], k) => [x + (to[k][0] - x) * i / steps, y + (to[k][1] - y) * i / steps])); await sleep(16); }
  await touch("touchEnd", []);
};
const tap = async (x, y) => { await touch("touchStart", [[x, y]]); await sleep(60); await touch("touchEnd", []); await sleep(350); };
const mid = (r) => [r.l + r.w / 2, r.t + r.h / 2];
const span = () => js(`import('@/chart.js').then((m) => { const r = m.chartState().chart.timeScale().getVisibleLogicalRange(); return r ? { from: Math.round(r.from), to: Math.round(r.to) } : null; })`);
const box = (sel) => js(`(() => { const n = document.querySelector(${JSON.stringify(sel)}); if (!n || !n.getClientRects().length) return null; const r = n.getBoundingClientRect(); return { t: Math.round(r.top), b: Math.round(r.bottom), l: Math.round(r.left), r: Math.round(r.right), h: Math.round(r.height), w: Math.round(r.width) }; })()`);
const sideways = () => js(`document.documentElement.scrollWidth - innerWidth`);
const nav = (sel) => js(`document.querySelector('#mobile-nav ${sel}').click()`);
const onBtn = () => js(`[...document.querySelectorAll('#mobile-nav .mn-btn.on')].map((b) => b.textContent.trim()).join()`);
const view = () => js(`[...document.querySelectorAll('.view')].filter((v) => !v.hidden).map((v) => v.id).join()`);
const until = async (cond, ms = 8000) => { for (let t = 0; t < ms; t += 300) { try { if (await js(cond)) { await sleep(200); return; } } catch { /* between documents */ } await sleep(300); } };

try {
  await js(`location.assign('/grafik/BTCUSDT/15m')`);
  await until(`!!window.LightweightCharts && document.getElementById('chart-symbol')?.textContent === 'BTCUSDT'`);
  await sleep(1500);

  // The shell: the top bar fits on one line, the bottom bar has the five.
  const acct = await box("#account-btn"), mnav = await box("#mobile-nav");
  const labels = await js(`[...document.querySelectorAll('#mobile-nav .mn-btn')].map((b) => b.textContent.trim()).join('|')`);
  check("P1 üst çubuk sığıyor, sayfa yana kaymıyor; altta beş düğme", acct && acct.r <= 390 && (await sideways()) <= 0 && mnav && mnav.b === 844 && labels === "Pano|Grafik|Pozisyon|Alarm|Journal",
    JSON.stringify({ acct, mnav, labels, side: await sideways() }));

  // The chart fills the space between the bars; no rail, no drawing tools.
  const area = await box(".chart-area"), top = await box(".topbar");
  const gone = await js(`({ rail: !document.getElementById('side-rail').getClientRects().length, draw: !document.getElementById('draw-rail').getClientRects().length, tabs: !document.querySelector('.topbar .tabs').getClientRects().length })`);
  check("P2 grafik iki çubuğun arasını dolduruyor; şerit, çizim araçları ve üst sekmeler gizli", area && area.t <= top.b + 2 && area.b >= mnav.t - 2 && area.h > 600 && gone.rail && gone.draw && gone.tabs && (await onBtn()) === "Grafik",
    JSON.stringify({ area, top, mnav, gone, on: await onBtn() }));
  // A fresh chart on a phone opens on candles, not a line: some 60 bars at
  // 4.5 px or more each, where the desktop's 190 drew them 1.7 px apart.
  const fresh = await js(`import('@/chart.js').then((m) => { const ts = m.chartState().chart.timeScale(); const r = ts.getVisibleLogicalRange(); return { bars: Math.round(r.to - r.from), px: +(ts.width() / (r.to - r.from)).toFixed(2) }; })`);
  check("P2b telefonda grafik ~60 mumla açılır, mum başına ≥4.5 px", fresh.bars >= 50 && fresh.bars <= 90 && fresh.px >= 4.4, JSON.stringify(fresh));
  await shot("phone_chart");
  // Android Chrome gives a backgrounded tab's canvas back reset, scale and
  // all: objects then drew in the top left at 1/dpr, smeared as the chart
  // moved. The restore event redraws at once, and every frame sets the scale.
  const reset = await js(`import('@/chart.js').then((m) => { const l = m.chartState().layer, a = () => +l.ctx.getTransform().a.toFixed(3);
    l.ctx.reset(); const lost = a(); l.canvas.dispatchEvent(new Event('contextrestored')); const restored = a();
    l.ctx.reset(); l.redraw(); return { dpr: devicePixelRatio, lost, restored, nextFrame: a() }; })`);
  check("P2c tuval sıfırlanınca (Android arka plan) çizim katmanı yeniden doğru ölçekte: geri yükleme olayıyla ve bir sonraki karede",
    reset.lost === 1 && reset.restored === reset.dpr && reset.nextFrame === reset.dpr, JSON.stringify(reset));

  // Pozisyon: the demo pane as a sheet over the chart, above the bar.
  await nav('[data-pane="demo"]'); await sleep(600);
  const sheet = await box("#side-panel");
  const pane = await js(`({ demo: !document.getElementById('demo-dock').hidden, pos: getComputedStyle(document.getElementById('side-panel')).position })`);
  check("P3 Pozisyon → demo paneli alttan sayfa olarak, çubuğun üstünde", sheet && pane.demo && pane.pos === "fixed" && sheet.b <= mnav.t + 1 && sheet.w === 390 && (await onBtn()) === "Pozisyon",
    JSON.stringify({ sheet, pane, on: await onBtn() }));
  await shot("phone_sheet");
  // The handle moves the sheet between its stops: pulled up, the screen
  // between the bars; pulled down, half again.
  const half = sheet.h;
  const g1 = await box("#sp-close");
  await drag([[g1.l + g1.w / 2, g1.t + g1.h / 2]], [[g1.l + g1.w / 2, g1.t - 300]]); await sleep(400);
  const full = await box("#side-panel");
  const bar = await box(".topbar");
  const legendZ = () => js(`getComputedStyle(document.querySelector(".chart-legend")).zIndex`);
  const zFull = await legendZ();
  const g2 = await box("#sp-close");
  await drag([[g2.l + g2.w / 2, g2.t + g2.h / 2]], [[g2.l + g2.w / 2, g2.t + 250]]); await sleep(400);
  const halfAgain = await box("#side-panel");
  const zHalf = await legendZ();
  check("P3b tutamaç yukarı: tam boy (iki çubuk arası, lejant altta), aşağı: yarım boy (lejant üstte)",
    full && full.h > half + 150 && full.t >= bar.b && full.t - bar.b <= 12 && full.b <= mnav.t + 1 && halfAgain && Math.abs(halfAgain.h - half) <= 2 && zFull !== "36" && zHalf === "36",
    JSON.stringify({ half, full, bar: bar.b, halfAgain, zFull, zHalf }));
  await nav('[data-pane="alerts"]'); await sleep(500);
  const alerts = await js(`!document.getElementById('sp-alerts').hidden && document.getElementById('demo-dock').hidden`);
  await js(`document.getElementById('sp-close').click()`); await sleep(400);
  check("P4 Alarm aynı sayfada paneli değiştiriyor; tutamaç kapatıyor", alerts && !(await box("#side-panel")) && (await onBtn()) === "Grafik", JSON.stringify({ alerts, on: await onBtn() }));

  // The instrument's name opens the watchlist.
  await js(`document.getElementById('chart-symbol').click()`); await sleep(500);
  const watch = await js(`!document.getElementById('watch-panel').hidden`);
  await nav('[data-group="chart"]'); await sleep(400);
  check("P5 sembol adı izleme listesini açıyor; Grafik düğmesi sayfayı kapatıyor", watch && !(await box("#side-panel")), JSON.stringify({ watch }));

  // Journal and Pano from the bar; the open page lists its pages.
  await nav('[data-group="book"]'); await until(`!!document.querySelector('.bk-tab.on')`);
  const jr = { view: await view(), on: await onBtn(), side: await sideways(), path: await js(`location.pathname`) };
  check("P6 Journal düğmesi Journal'ı açıyor, yana kayma yok", jr.view === "view-book" && jr.on === "Journal" && jr.side <= 0 && jr.path.startsWith("/journal"), JSON.stringify(jr));
  await shot("phone_journal");
  await nav('[data-group="home"]'); await sleep(1500);
  await nav('[data-group="home"]'); await sleep(300);
  const menu = await js(`(() => { const m = document.querySelector('.group-menu'); if (!m) return null; const r = m.getBoundingClientRect(); return { items: [...m.querySelectorAll('button')].map((b) => b.textContent).join('|'), b: Math.round(r.bottom), l: Math.round(r.left), r: Math.round(r.right) }; })()`);
  check("P7 açık sayfanın düğmesi sayfalarını yukarı doğru listeliyor", (await view()) === "view-home" && menu && menu.items === "Pano|Haberler" && menu.b <= mnav.t && menu.l >= 0 && menu.r <= 390, JSON.stringify(menu));
  await js(`[...document.querySelectorAll('.group-menu button')].find((b) => b.textContent === 'Haberler').click()`); await sleep(1200);
  const news = { view: await view(), on: await onBtn(), side: await sideways() };
  check("P8 Haberler açıldı, alt çubukta Pano seçili", news.view === "view-news" && news.on === "Pano" && news.side <= 0, JSON.stringify(news));

  // A pane button from another page goes to the chart with that sheet up.
  await nav('[data-pane="demo"]'); await sleep(1200);
  const back = { view: await view(), demo: await js(`!document.getElementById('demo-dock').hidden`), on: await onBtn() };
  check("P9 başka sayfadan Pozisyon → grafik, demo sayfası açık", back.view === "view-chart" && back.demo && back.on === "Pozisyon", JSON.stringify(back));
  // Pano returns to the page last used in it (Haberler); from its list, Pano.
  await nav('[data-group="home"]'); await sleep(1200);
  const again = { view: await view(), sheet: !(await box("#side-panel")), feed: await box("#view-news .news-main") };
  await nav('[data-group="home"]'); await sleep(300);
  await js(`[...document.querySelectorAll('.group-menu button')].find((b) => b.textContent === 'Pano').click()`); await sleep(1500);
  const pano = { view: await view(), side: await sideways(), scroll: await js(`(() => { const v = document.getElementById('view-home'); return v.scrollHeight > v.clientHeight; })()`) };
  check("P10 Pano son sayfaya (Haberler) döndü, grafik sayfası kapandı; Pano kabuğun içinde kayıyor, yana kayma yok",
    again.view === "view-news" && again.sheet && again.feed && again.feed.t < 400 && pano.view === "view-home" && pano.side <= 0 && pano.scroll, JSON.stringify({ again, pano }));
  await shot("phone_pano");

  // The Journal's list as cards; a tapped trade is the screen, ← Liste back.
  const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
  const made = (await api("/api/journal", { method: "POST", body: JSON.stringify({ symbol: "XAUUSD", side: "long", entryTime: "2026-11-20T10:00:00Z", entryPrice: 2650, stopPrice: 2645, exitPrice: 2660, exitTime: "2026-11-20T11:00:00Z", outcome: "target", lots: 0.1, pnl: 100, riskUsd: 50, account: "Telefon" }) })).body;
  await js(`location.assign('/journal/liste')`); await until(`!!document.querySelector('#bk-list-body tr.bk-row')`);
  const list = await js(`(() => { const tr = document.querySelector('#bk-list-body tr.bk-row'); const p = document.getElementById('bk-panel'); return { grid: getComputedStyle(tr).display, h: Math.round(tr.getBoundingClientRect().height), panel: !!p && !!p.getClientRects().length, head: getComputedStyle(document.querySelector('.bk-list thead')).display }; })()`);
  await shot("phone_journal_list");
  await js(`document.querySelector('#bk-list-body tr.bk-row').click()`); await sleep(500);
  const sheet2 = await js(`(() => { const p = document.getElementById('bk-panel'); const r = p.getBoundingClientRect(); return { pos: getComputedStyle(p).position, t: Math.round(r.top), h: Math.round(r.height), card: !!p.querySelector('.dj-card'), back: !!p.querySelector('.bk-panel-back')?.getClientRects().length }; })()`);
  await shot("phone_journal_trade");
  await js(`document.querySelector('#bk-panel .bk-panel-back').click()`); await sleep(300);
  const closed = await js(`!document.getElementById('bk-panel').getClientRects().length`);
  check("P11 Journal listesi kart, işleme dokununca tam ekran, ← Liste geri", list.grid === "grid" && list.head === "none" && !list.panel && sheet2.pos === "fixed" && sheet2.t === 0 && sheet2.h >= 800 && sheet2.card && sheet2.back && closed,
    JSON.stringify({ list, sheet2, closed }));
  if (made?.id) await api(`/api/journal/${made.id}`, { method: "DELETE" });

  // By thumb: the chart pans and pinches; with the positions up, SAT / AL
  // stay above the sheet and the dimming, and open the order sheet; an alert
  // is set from the alerts sheet's + Fiyat alarmı.
  await send("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  await js(`location.assign('/grafik/BTCUSDT/15m')`);
  await until(`document.getElementById('chart-symbol')?.textContent === 'BTCUSDT'`);
  await sleep(2500);
  const s0 = await span();
  await drag([[200, 450]], [[330, 450]]); await sleep(400);
  const s1 = await span();
  await drag([[160, 450], [230, 450]], [[80, 450], [310, 450]], 12); await sleep(400);
  const s2 = await span();
  check("P12 grafik parmakla kayıyor ve iki parmakla yakınlaşıyor, sayfa kaymıyor",
    s0 && s1 && s2 && s1.from < s0.from && (s2.to - s2.from) < (s1.to - s1.from) && (await js(`document.scrollingElement.scrollTop`)) === 0, JSON.stringify({ s0, s1, s2 }));
  // This browser's touch emulation never zooms the page, so P12 passes
  // either way; iOS Safari zooms the page with a pinch the chart lets it
  // have. The chart must keep every gesture for itself.
  const gesture = await js(`getComputedStyle(document.getElementById('chart-stage')).touchAction`);
  check("P12b grafik iki parmağı sayfaya bırakmıyor (touch-action: none)", gesture === "none", JSON.stringify({ gesture }));

  await tap(...mid(await box('#mobile-nav [data-pane="demo"]'))); await sleep(500);
  const buy = await box("#dq-buy"), sheet3 = await box("#side-panel");
  if (buy) await tap(...mid(buy));
  await sleep(600);
  const ticket = await box("#demo-ticket");
  check("P13 pozisyonlar açıkken AL görünür ve dokununca emir sayfası alttan açılıyor",
    buy && sheet3 && buy.b < sheet3.t && ticket && ticket.l === 0 && ticket.w === 390 && ticket.b <= 786, JSON.stringify({ buy, sheet3, ticket }));
  await js(`document.querySelector('#demo-ticket [aria-label="Kapat"], #demo-ticket .pop-head button')?.click(); document.getElementById('demo-ticket')?.setAttribute('hidden', '')`); await sleep(200);

  await tap(...mid(await box('#mobile-nav [data-pane="alerts"]'))); await sleep(500);
  const before = await js(`document.querySelectorAll('#sp-alerts .alert-row').length`);
  await tap(...mid(await box(".alert-add"))); await sleep(500);
  // The form opens in the list, not over it; the price is typed (it never
  // starts at the price now), and the sentence above Kur says the alert.
  const form = await box("#sp-alerts .alert-inline");
  // The list's own width: a scrollbar takes 9 px of it when the list runs over.
  const room = await js(`(() => { let p = document.querySelector('#sp-alerts .alert-inline'); while (p && !/auto|scroll/.test(getComputedStyle(p).overflowY)) p = p.parentElement; return p ? p.clientWidth : 0; })()`);
  const popShown = !!(await box("#alert-pop"));
  const sheetFull = await js(`document.getElementById('side-panel').classList.contains('full')`);
  await js(`(() => { const i = document.querySelector('#sp-alerts .alert-inline .alert-price'); const p = import('@/chart.js'); return p.then((m) => { const c = m.chartState(); i.value = String(Math.round(c.candles[c.candles.length - 1].close * 1.01)); i.dispatchEvent(new Event('input')); }); })()`);
  const sum = await js(`document.querySelector('#sp-alerts .alert-sum')?.textContent || ''`);
  const kur = await js(`(() => { const b = [...document.querySelectorAll('#sp-alerts .alert-inline button')].find((x) => x.textContent === 'Kur'); b?.scrollIntoView({ block: 'center' }); const r = b?.getBoundingClientRect(); return r ? { l: r.left, t: r.top, w: r.width, h: r.height } : null; })()`);
  if (kur) await tap(...mid(kur));
  await sleep(1200);
  const after = await js(`document.querySelectorAll('#sp-alerts .alert-row').length`);
  check("P14 + Fiyat alarmı: form listenin üstünde, sayfa tam boy, özet cümlesi, Kur ile alarm kuruldu",
    form && room > 340 && form.w >= room - 33 && sheetFull && !popShown && /üstüne çıkarsa · bir kez · süresiz/.test(sum) && kur && kur.h >= 40 && after === before + 1,
    JSON.stringify({ form, room, sheetFull, popShown, sum, kur, before, after }));
  for (const id of await js(`fetch('/api/alerts').then((r) => r.json()).then((l) => (l?.alerts || []).filter((a) => a.kind === 'price').map((a) => a.id))`)) {
    await js(`fetch('/api/alerts?id=${id}', { method: 'DELETE' })`);
  }

  // The live stream comes gzipped (a seventh of the bytes) and still event
  // by event: the snapshot at once, then quotes as the market trades.
  const stream = await js(`(async () => {
    const ctl = new AbortController();
    const r = await fetch('/api/live', { signal: ctl.signal });
    const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
    const t0 = performance.now(); let text = '', first = null;
    // One read at a time, kept across the timeouts: a read raced against a
    // timeout and dropped still takes the next chunk, which was then lost —
    // on quotes that come every two seconds, all of them.
    let next = null;
    while (performance.now() - t0 < 5000) {
      next = next || reader.read();
      const got = await Promise.race([next, new Promise((res) => setTimeout(() => res(null), 500))]);
      if (!got) continue;
      next = null;
      if (got.done) break;
      text += got.value || '';
      if (first === null && text.includes('"snapshot"')) first = Math.round(performance.now() - t0);
    }
    ctl.abort();
    return { enc: r.headers.get('content-encoding'), first, quotes: (text.match(/"type":"quote"/g) || []).length };
  })()`);
  check("PZ1 canlı akış gzip'li ve olay olay geliyor: anlık durum hemen, fiyatlar akıyor",
    stream.enc === "gzip" && stream.first !== null && stream.first < 1500 && stream.quotes > 0, JSON.stringify(stream));

  // A phone held sideways keeps the phone's shell, with the height given to
  // the chart: the bottom bar is a rail down the left, the top bar slimmer,
  // the chart's head one row (before: 182 px of chart out of 390).
  await send("Emulation.setDeviceMetricsOverride", { width: 844, height: 390, deviceScaleFactor: 2, mobile: true });
  await js(`location.assign('/grafik/BTCUSDT/15m')`); await sleep(4000);
  const land = { nav: await box("#mobile-nav"), rail: await box("#draw-rail"), status: await box(".chart-status"), area: await box(".chart-area"),
    top: await box(".topbar"), head: await box(".chart-toolbar"), stage: await box(".chart-stage") };
  check("P15 yan tutulan telefon: alt çubuk sol şerit, çizim şeridi ve durum çubuğu yok, grafik şeridin yanında",
    land.nav && land.nav.l === 0 && land.nav.t === 0 && land.nav.b === 390 && land.nav.w <= 80 && !land.rail && !land.status &&
    land.area && land.area.l === land.nav.r && land.area.r === 844, JSON.stringify(land));
  check("P15b yatayda grafik ekranın çoğunu alıyor: üst çubuk 40 px, başlık tek satır, grafik ≥ 290 px",
    land.top?.h === 40 && land.head && land.head.h <= 48 && land.stage && land.stage.h >= 290, JSON.stringify({ top: land.top, head: land.head, stage: land.stage }));
  await shot("phone_landscape");
  await nav('[data-pane="alerts"]'); await sleep(900);
  const sidePane = await box("#side-panel");
  check("P15c yatayda Alarm sağdan açılıyor, grafik solda görünür kalıyor",
    sidePane && sidePane.l >= 422 && sidePane.r === 844 && sidePane.t === 40 && sidePane.b === 390, JSON.stringify(sidePane));
  await nav('[data-pane="alerts"]'); await sleep(500);

  // Opening on a phone's line (150 ms each way): what the page asks for while
  // it opens, read off the new document's own resource timings. The first
  // candle page goes out with the watchlist and the symbol's timeframes, not
  // after them; nothing is asked twice while the first answer is on its way;
  // no page of older bars is fetched before anyone scrolled.
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await sleep(600);
  const upright = { nav: await box("#mobile-nav"), top: await box(".topbar") };
  check("P15d dik tutunca alt çubuk ve üst çubuk eski yerinde",
    upright.nav && upright.nav.b === 844 && upright.nav.w === 390 && upright.top?.h === 52, JSON.stringify(upright));
  await send("Network.enable");
  await send("Network.emulateNetworkConditions", { offline: false, latency: 150, downloadThroughput: -1, uploadThroughput: -1 });
  const opening = async (path, ready) => {
    await js(`window.__before = 1; location.assign('${path}')`);
    await until(`!window.__before && (${ready})`, 20000);
    await sleep(1000);
    return js(`performance.getEntriesByType('resource').filter((e) => e.initiatorType === 'fetch' && e.name.includes('/api/') && !e.name.includes('/api/chart/active'))
      .map((e) => { const u = new URL(e.name); return { path: u.pathname + u.search, s: e.startTime, e: e.responseEnd }; })`);
  };
  const first = (reqs, path) => reqs.find((r) => r.path.startsWith(path));
  const firstPage = (reqs) => reqs.find((r) => r.path.startsWith("/api/candles") && !r.path.includes("end="));
  const older = (reqs) => reqs.filter((r) => r.path.startsWith("/api/candles") && r.path.includes("end=")).length;
  const twice = (reqs) => reqs.filter((a, i) => reqs.some((b, j) => j > i && b.path === a.path && b.s < a.e)).map((r) => r.path);
  const barsOf = (sym) => `(window.terminal?.chartState?.()?.candles?.length || 0) >= 100 && window.terminal.chartState().symbol === ${JSON.stringify(sym)}`;

  const routed = await opening("/grafik/BTCUSDT/15m", barsOf("binance:BTCUSDT"));
  const rPage = firstPage(routed), rList = first(routed, "/api/watchlist"), rIvs = first(routed, "/api/resolve");
  check("P16 adresli açılış: ilk mum sayfası listeyi ve zaman dilimlerini beklemiyor, eski sayfa yok, ikinci istek yok",
    rPage && rList && rIvs && rPage.s < rList.e && rPage.s < rIvs.e && older(routed) === 0 && twice(routed).length === 0,
    JSON.stringify({ page: rPage && Math.round(rPage.s), list: rList && Math.round(rList.e), resolve: rIvs && Math.round(rIvs.e), older: older(routed), twice: twice(routed) }));

  const watched = await js(`fetch('/api/watchlist').then((r) => r.json()).then((l) => l.map((w) => w.symbol))`);
  await js(`localStorage.setItem('last-symbol', ${JSON.stringify(watched.at(-1))}); localStorage.setItem('last-interval', '15m')`);
  const fromPano = await opening("/pano", barsOf(watched.at(-1)));
  const pPage = firstPage(fromPano), pList = first(fromPano, "/api/watchlist");
  check("P17 Pano'dan açılış: son sembol listeyi beklemeden açılıyor, hiçbir istek ikinci kez gitmiyor",
    pPage && pList && pPage.path.includes(encodeURIComponent(watched.at(-1))) && pPage.s < pList.e && twice(fromPano).length === 0 && older(fromPano) === 0,
    JSON.stringify({ page: pPage?.path, twice: twice(fromPano), older: older(fromPano) }));

  // A stream that fails while the page opens asks whether the session still
  // holds. That question joins the account menu's own rather than going out
  // a second time: a stream dropping at the wrong moment failed P17 now and
  // then. Here it happens every time: the stream is refused, and the
  // menu's question is held for 800 ms so the stream's error lands while it
  // is out. The requests are counted as they leave the browser (the page's
  // resource timings did not list the second one).
  let holding = true;
  const sent = [];
  b.on((m) => {
    if (!holding || m.method !== "Fetch.requestPaused") return;
    const { requestId, request } = m.params;
    sent.push({ live: request.url.includes("/api/live"), at: Date.now() });
    if (sent.at(-1).live) send("Fetch.failRequest", { requestId, errorReason: "ConnectionRefused" });
    else setTimeout(() => send("Fetch.continueRequest", { requestId }), 800);
  });
  await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/live*" }, { urlPattern: "*/api/auth/me*" }] });
  await opening("/pano", barsOf(watched.at(-1)));
  holding = false;
  await send("Fetch.disable");
  // Counted from the refusal to the stream's second try, which asks again
  // (rightly) for its own failure. The window was a fixed 500 ms; since the
  // retry waits a random 500–1000 ms (core.js), the second try's question
  // fell inside it now and then. The menu asks first (app.js starts the
  // account before the stream); a question before the refusal may also be
  // the page left behind, whose events CDP no longer reports.
  // Counted by the order they left in: the menu's own question can leave in
  // the same millisecond as the stream it goes before.
  const cut = sent.findIndex((s) => s.live), refused = sent[cut];
  const retry = sent.findIndex((s, i) => i > cut && s.live);
  const repeated = refused ? sent.slice(cut + 1, retry < 0 ? undefined : retry).filter((s) => !s.live).length : -1;
  const timeline = refused ? sent.map((s) => (s.live ? "live " : "me ") + (s.at - refused.at)).join(", ") : "";
  check("P17b akış açılışta koparsa oturum sorusu ikinci kez gitmiyor", refused && repeated === 0,
    JSON.stringify({ refused: !!refused, againBeforeSecondTry: repeated, timeline }));

  const offList = ["binance:DOGEUSDT", "binance:LTCUSDT", "binance:ADAUSDT", "binance:LINKUSDT", "binance:DOTUSDT"].find((s) => !watched.includes(s));
  await js(`localStorage.setItem('last-symbol', ${JSON.stringify(offList)})`);
  await opening("/grafik", barsOf(watched[0]));
  const ended = await js(`window.terminal.chartState().symbol`);
  check("P18 listeden çıkmış son sembol listenin ilkine yol veriyor", ended === watched[0], JSON.stringify({ offList, ended, first: watched[0] }));
  await send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });

  // A still finger held on the chart opens its menu. iPhone's Safari never
  // sends contextmenu: here the page's own copy is swallowed before the chart
  // sees it, so only the long press itself can open the menu.
  const menus = () => js(`[...document.querySelectorAll('.draw-ctx')].map((m) => m.querySelector('button')?.textContent || '')`);
  const shut = () => js(`document.querySelectorAll('.draw-ctx').forEach((m) => m.remove())`);
  const plot = await box("#chart-stage");
  const [px, py] = [plot.l + plot.w * 0.4, plot.t + plot.h * 0.4];
  const hold = async (ms, moveTo) => {
    await touch("touchStart", [[px, py]]);
    if (moveTo) for (let i = 1; i <= 10; i++) { await touch("touchMove", [[px + (moveTo[0] - px) * i / 10, py + (moveTo[1] - py) * i / 10]]); await sleep(ms / 10); }
    else await sleep(ms);
    await touch("touchEnd", []);
    await sleep(300);
  };
  await shut();
  await js(`window.__noCtx = (e) => e.stopImmediatePropagation(); addEventListener('contextmenu', window.__noCtx, true)`);
  await hold(700);
  const iphone = { menus: await menus(), alert: !!(await box("#alert-pop")) };
  check("P19 iPhone: parmağı basılı tutunca fiyat menüsü açılıyor, kaldırınca menü yerinde",
    iphone.menus.length === 1 && iphone.menus[0].startsWith("Alarm kur ·") && !iphone.alert, JSON.stringify(iphone));
  await shut();
  await hold(150);
  const short = await menus();
  await hold(700, [px + 80, py + 40]);
  const moved = await menus();
  check("P20 kısa dokunuş ve kaydırma menü açmıyor", short.length === 0 && moved.length === 0, JSON.stringify({ short, moved }));
  await shut();
  await js(`removeEventListener('contextmenu', window.__noCtx, true)`);
  // Android sends its own contextmenu for a long press, before or after ours
  // would fire, and Windows once the finger is up. Each is cancelled, the
  // price stays readable while the finger is down, and one menu opens when it
  // lifts: the first one stays (it is marked).
  const platform = (mark) => js(`(() => { ${mark ? "document.querySelector('.draw-ctx')?.setAttribute('data-first', '1');" : ""}
    const ev = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: ${px}, clientY: ${py} });
    document.elementFromPoint(${px}, ${py}).dispatchEvent(ev); return ev.defaultPrevented; })()`);
  const marked = () => js(`[...document.querySelectorAll('.draw-ctx')].map((m) => m.dataset.first === '1')`);
  await touch("touchStart", [[px, py]]); await sleep(400);
  const early = await platform(false);
  await sleep(400);
  const held = (await menus()).length;
  await touch("touchEnd", []); await sleep(300);
  const cancelled = await platform(true);
  const kept = await marked();
  await shut();
  await touch("touchStart", [[px, py]]); await sleep(600);
  const late = await platform(false);
  await sleep(200); await touch("touchEnd", []); await sleep(300);
  const stayed = (await menus()).length;
  await shut();
  check("P21 Android'in kendi uzun basması önce de sonra da gelse menü bir kez açılıyor",
    early && held === 0 && cancelled && kept.length === 1 && kept[0] && late && stayed === 1, JSON.stringify({ early, held, cancelled, kept, late, stayed }));

  {
    // A position open on the chart's symbol is a line under it: side, lots and
    // what it makes now, a tap from the account; closed, the line goes.
    await js(`localStorage.setItem('demo.on', '1')`);
    await b.send("Page.reload"); await sleep(5000);
    const strip = () => js(`(() => { const s = document.getElementById('pos-strip'), r = s.getBoundingClientRect(), n = document.getElementById('mobile-nav').getBoundingClientRect(), c = document.getElementById('chart-stage').getBoundingClientRect();
      return { shown: !s.hidden && r.height > 0, text: s.textContent, h: Math.round(r.height), overNav: Math.round(n.top - r.bottom), underChart: Math.round(r.top - c.bottom), wide: Math.round(r.width) === innerWidth }; })()`);
    const before = await strip();
    const sym = await js(`${b.MOD("chart.js")}.then((m) => m.chartState().symbol)`);
    const opened = await js(`fetch('/api/demo/orders', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ symbol: ${JSON.stringify(sym)}, side: 'long', type: 'market', lots: 0.1, price: 0, stop: 0, target: 0 }) }).then((r) => r.status)`);
    await sleep(2500);
    const line = await strip();
    check("P22 açık pozisyon grafiğin altında tek satır: yön, lot, canlı K/Z", !before.shown && opened < 300 && line.shown && /^Long 0\.1 lot[+−]?[\d,.]+ \$/.test(line.text) && line.h === 44 && line.wide && line.overNav === 0 && line.underChart === 0, JSON.stringify({ before, opened, line }));
    await js(`document.getElementById('pos-strip').click()`); await sleep(600);
    const pane = await js(`${b.MOD("sidebar.js")}.then((m) => m.sidePane())`);
    const id = await js(`fetch('/api/demo').then((r) => r.json()).then((v) => v.positions[0]?.id)`);
    await js(`fetch('/api/demo/positions/${id}/close', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }).then((r) => r.status)`); await sleep(2000);
    const gone = await strip();
    check("P23 satıra dokunmak demo hesabı açıyor; pozisyon kapanınca satır gidiyor", pane === "demo" && !gone.shown, JSON.stringify({ pane, gone }));
  }

  {
    // The four panes share one scale: the same name size, what is read no
    // smaller than what is pressed, and an alert's line read whole.
    const mine = await js(`fetch('/api/alerts', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ symbol: 'binance:BTCUSDT', kind: 'price', cond: 'down', price: 12345.67, note: '', mode: 'once' }) }).then((r) => r.json()).then((v) => v.id)`);
    await js(`import('@/alerts.js').then((m) => m.refresh())`);
    const px = (sel) => js(`(() => { const e = document.querySelector(${JSON.stringify(sel)}); return e && e.offsetParent ? parseFloat(getComputedStyle(e).fontSize) * (e.currentCSSZoom || 1) : 0; })()`);
    const names = {};
    for (const [pane, sel] of [["alerts", "#sp-alerts .pop-head span"], ["demo", "#demo-dock .dd-title"], ["watch", '[data-pane="watch"] .side-head'], ["calendar", "#sp-cal .pop-head > div > div"]]) {
      await js(`${b.MOD("sidebar.js")}.then((m) => m.setPane('${pane}'))`); await sleep(500);
      names[pane] = await px(sel);
      if (pane !== "alerts") continue;
      names.line = await px("#sp-alerts .alert-what"); names.button = await px("#sp-alerts .alert-add");
      names.cut = await js(`[...document.querySelectorAll('#sp-alerts .alert-what')].filter((n) => n.scrollWidth > n.clientWidth + 1).length`);
    }
    // The next suite on this server must not find it.
    await js(`fetch('/api/alerts?id=${mine}', { method: 'DELETE' }).then((r) => r.status)`);
    names.left = await js(`fetch('/api/alerts').then((r) => r.json()).then((v) => v.alerts.filter((a) => a.price === 12345.67).length)`);
    check("P24 telefonda dört panel tek ölçekte: adlar 16, okunan 14, düğme 13 px; alarm satırı kesilmiyor",
      ["alerts", "demo", "watch", "calendar"].every((k) => names[k] === 16) && names.line === 14 && names.button === 13 && names.cut === 0 && names.left === 0, JSON.stringify(names));
  }
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
