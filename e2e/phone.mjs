// e2e_phone: the panel on a phone — an app's shell. The top bar fits, the
// pages are on a bar at the bottom, the chart fills what is between them,
// what belongs to the chart opens as a sheet over it, the demo account is a
// page, and nothing moves sideways.
import { open, tally, sleep, closing, answer } from "./lib.mjs";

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

  // The shell: the top bar fits on one line, the bottom bar has the four pages.
  const acct = await box("#account-btn"), mnav = await box("#mobile-nav");
  const labels = await js(`[...document.querySelectorAll('#mobile-nav .mn-btn')].map((b) => b.textContent.trim()).join('|')`);
  check("P1 üst çubuk sığıyor, sayfa yana kaymıyor; altta dört sayfa", acct && acct.r <= 390 && (await sideways()) <= 0 && mnav && mnav.b === 844 && labels === "Pano|Grafik|Pozisyonlar|Journal",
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

  // The bell: the alerts as a sheet over the chart, above the bar. The page is
  // still the chart.
  const tapOn = (sel) => js(`document.querySelector(${JSON.stringify(sel)}).click()`);
  const bell = await box("#btn-alerts"), more = await box("#btn-more"), name = await box("#chart-symbol");
  await tapOn("#btn-alerts"); await sleep(600);
  const sheet = await box("#side-panel");
  const pane = await js(`({ alerts: !document.getElementById('sp-alerts').hidden, pos: getComputedStyle(document.getElementById('side-panel')).position })`);
  check("P3 grafiğin başlığında zil: alarmlar alttan sayfa olarak, çubuğun üstünde; altta seçili olan Grafik", bell && bell.w >= 34 && bell.r <= more.l + 1 && Math.abs(bell.t - more.t) <= 2 && name.r < bell.l
    && sheet && pane.alerts && pane.pos === "fixed" && sheet.b <= mnav.t + 1 && sheet.w === 390 && (await onBtn()) === "Grafik",
    JSON.stringify({ bell, more, name, sheet, pane, on: await onBtn() }));
  await shot("phone_sheet");
  // The handle moves the sheet between its stops: pulled up, the screen
  // between the bars; pulled down, half again.
  const half = sheet.h;
  const g1 = await box("#sp-close");
  await drag([[g1.l + g1.w / 2, g1.t + g1.h / 2]], [[g1.l + g1.w / 2, g1.t - 300]]); await sleep(400);
  const full = await box("#side-panel");
  const bar = await box(".topbar");
  const g2 = await box("#sp-close");
  await drag([[g2.l + g2.w / 2, g2.t + g2.h / 2]], [[g2.l + g2.w / 2, g2.t + 250]]); await sleep(400);
  const halfAgain = await box("#side-panel");
  check("P3b tutamaç yukarı: tam boy (iki çubuk arası), aşağı: yarım boy",
    full && full.h > half + 150 && full.t >= bar.b && full.t - bar.b <= 12 && full.b <= mnav.t + 1 && halfAgain && Math.abs(halfAgain.h - half) <= 2,
    JSON.stringify({ half, full, bar: bar.b, halfAgain }));
  await tapOn("#sp-close"); await sleep(400);
  check("P4 tutamaca dokunmak sayfayı kapatıyor", !(await box("#side-panel")) && (await onBtn()) === "Grafik", JSON.stringify({ on: await onBtn() }));

  // The instrument's name opens the watchlist, headed by the open symbol with
  // its star and the ones opened lately: neither is beside the name here.
  await js(`localStorage.setItem('recent-symbols', JSON.stringify(['binance:BTCUSDT', 'binance:ETHUSDT', 'binance:SOLUSDT']))`);
  await tapOn("#chart-symbol"); await sleep(300);
  await js(`import('@/watchlist.js').then((m) => m.renderWatchlist())`); await sleep(300);
  const now = () => js(`({ list: !document.getElementById('watch-panel').hidden, open: document.querySelector('.wn-open')?.innerText.replace(/\\s+/g, ' '), lately: [...document.querySelectorAll('.wn-recent button')].map((b) => b.textContent).join(), beside: ['chart-fav', 'chart-recent'].some((id) => document.getElementById(id).getClientRects().length) })`);
  const watch = await now();
  await tapOn(".wn-open"); await sleep(900);
  const starred = await now();
  await tapOn(".wn-open"); await sleep(900);
  await nav('[data-group="chart"]'); await sleep(400);
  const shutBy = !(await box("#side-panel"));
  await tapOn("#chart-symbol"); await sleep(500);
  await tapOn(".wn-recent button"); await sleep(2500);
  const picked = await js(`document.getElementById('chart-symbol').textContent`);
  check("P5 sembol adı listeyi açıyor: başında açık sembolün yıldızı ve son bakılanlar; Grafik düğmesi sayfayı kapatıyor, son bakılan sembolü açıp kapanıyor",
    watch.list && watch.open === "BTCUSDT ☆" && starred.open === "BTCUSDT ★" && watch.lately === "ETHUSDT,SOLUSDT" && !watch.beside && shutBy && picked === "ETHUSDT" && !(await box("#side-panel")),
    JSON.stringify({ watch, starred, shutBy, picked }));
  await js(`location.assign('/grafik/BTCUSDT/15m')`); await until(`document.getElementById('chart-symbol')?.textContent === 'BTCUSDT'`); await sleep(1200);

  // The chart's other pages are in its "…" menu; the bar's button goes back.
  await tapOn("#btn-more"); await sleep(300);
  const menuRows = await js(`[...document.querySelectorAll('.rail-menu button')].map((b) => b.firstChild.textContent)`);
  const keys = await js(`[...document.querySelectorAll('.rail-menu .kbd')].filter((k) => k.getClientRects().length).length`);
  await js(`[...document.querySelectorAll('.rail-menu button')].find((b) => /ChartGo/.test(b.textContent)).click()`); await sleep(1500);
  const go = await js(`location.pathname`);
  await nav('[data-group="chart"]'); await sleep(900);
  const live = await js(`location.pathname`);
  check("P6a … menüsünde ChartGo ve Kayıtlı grafikler, kısayol tuşu yazmıyor; Grafik düğmesi canlı grafiğe döndürüyor",
    menuRows.includes("ChartGo") && menuRows.includes("Kayıtlı grafikler") && keys === 0 && go.startsWith("/chartgo") && live.startsWith("/grafik"), JSON.stringify({ menuRows, keys, go, live }));

  // Journal and Pano from the bar. The open page's button goes back to the
  // first page of its part: the news are Pano's, from its own link.
  await nav('[data-group="book"]'); await until(`!!document.querySelector('.bk-tab.on')`);
  const jr = { view: await view(), on: await onBtn(), side: await sideways(), path: await js(`location.pathname`) };
  check("P6 Journal düğmesi Journal'ı açıyor, yana kayma yok", jr.view === "view-book" && jr.on === "Journal" && jr.side <= 0 && jr.path.startsWith("/journal"), JSON.stringify(jr));
  await js(`history.pushState(null, '', '/journal/istatistik'); dispatchEvent(new PopStateEvent('popstate'))`); await sleep(900);
  await nav('[data-group="book"]'); await sleep(900);
  check("P6b Journal'ın içindeyken Journal düğmesi başına döndürüyor", (await js(`location.pathname`)) === "/journal", await js(`location.pathname`));
  await shot("phone_journal");
  await nav('[data-group="home"]'); await sleep(1500);
  await js(`[...document.querySelectorAll('.home-more')].find((b) => /Tüm haberler/.test(b.textContent)).click()`); await sleep(1200);
  const news = { view: await view(), on: await onBtn(), side: await sideways() };
  check("P8 Haberler Pano'dan açılıyor, alt çubukta Pano seçili", news.view === "view-news" && news.on === "Pano" && news.side <= 0, JSON.stringify(news));

  // Positions are a page, from any other; Pano returns to the page last used in
  // it, and pressed again to its first.
  await nav('[data-group="positions"]'); await sleep(1200);
  const poz = { view: await view(), on: await onBtn(), path: await js(`location.pathname`), title: await js(`document.getElementById('m-title').textContent`), side: await sideways() };
  check("P9 Pozisyonlar kendi sayfası: adres, başlık ve alt çubuk aynı şeyi söylüyor", poz.view === "view-positions" && poz.on === "Pozisyonlar" && poz.path === "/pozisyonlar" && poz.title === "Pozisyonlar" && poz.side <= 0, JSON.stringify(poz));
  await nav('[data-group="home"]'); await sleep(1200);
  const again = { view: await view(), feed: await box("#view-news .news-main") };
  await nav('[data-group="home"]'); await sleep(1500);
  const pano = { view: await view(), menu: await js(`!!document.querySelector('.group-menu')`), side: await sideways(), scroll: await js(`(() => { const v = document.getElementById('view-home'); return v.scrollHeight > v.clientHeight; })()`) };
  check("P10 Pano son sayfaya (Haberler) döndü; yeniden basınca Pano'ya, menü çıkmadan; kabuğun içinde kayıyor, yana kayma yok",
    again.view === "view-news" && again.feed && again.feed.t < 400 && pano.view === "view-home" && !pano.menu && pano.side <= 0 && pano.scroll, JSON.stringify({ again, pano }));
  const boxes = await js(`[...document.querySelectorAll('.home-card h3')].map((h) => h.textContent).join('|')`);
  check("P10a telefonda kutular önem sırasında", boxes === "Açık pozisyonlar|Prop hesabı|Son işlemler|Sıradaki haber|İzleme listesi|Son çalan alarmlar|Son haberler", boxes);
  await shot("phone_pano");
  // Its alerts open over it, every symbol's, and closing them leaves it there.
  await js(`[...document.querySelectorAll('.home-more')].find((b) => /^Alarmlar/.test(b.textContent)).click()`); await sleep(700);
  const over = { view: await view(), open: !!(await box("#sp-alerts")), all: await js(`document.querySelector('#sp-alerts .alert-scope .on')?.textContent`) };
  await tapOn("#sp-close"); await sleep(400);
  check("P10b Pano'nun alarmları Pano'nun üstünde açılıyor, bütün semboller; kapatınca Pano'da kalınıyor",
    over.view === "view-home" && over.open && (over.all === "Hepsi" || over.all === undefined) && (await view()) === "view-home" && !(await box("#side-panel")), JSON.stringify(over));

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

  // By thumb: the chart pans and pinches; SAT / AL open the order sheet; an
  // alert is set from the bell's + Fiyat alarmı.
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

  const buy = await box("#dq-buy");
  if (buy) await tap(...mid(buy));
  await sleep(600);
  const ticket = await box("#demo-ticket");
  check("P13 Pozisyonlar bir kez açılınca AL grafikte; dokununca emir sayfası alttan açılıyor",
    buy && ticket && ticket.l === 0 && ticket.w === 390 && ticket.b <= 786, JSON.stringify({ buy, ticket }));
  await js(`document.querySelector('#demo-ticket [aria-label="Kapat"], #demo-ticket .pop-head button')?.click(); document.getElementById('demo-ticket')?.setAttribute('hidden', '')`); await sleep(200);

  await tap(...mid(await box("#btn-alerts"))); await sleep(500);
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
  const rail = await js(`(() => { const n = document.getElementById('mobile-nav').getBoundingClientRect(); return [...document.querySelectorAll('.mn-btn')].filter((b) => { const s = b.querySelector('span').getBoundingClientRect(); return s.left < n.left || s.right > n.right; }).map((b) => b.textContent.trim()); })()`);
  check("P15e yatayda dört düğmenin adı şeride sığıyor", !rail.length, rail.join());
  await tapOn("#btn-alerts"); await sleep(900);
  const sidePane = await box("#side-panel");
  check("P15c yatayda Alarm sağdan açılıyor, grafik solda görünür kalıyor",
    sidePane && sidePane.l >= 422 && sidePane.r === 844 && sidePane.t === 40 && sidePane.b === 390, JSON.stringify(sidePane));
  await tapOn("#btn-alerts"); await sleep(500);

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
    return asked();
  };
  const asked = () => js(`performance.getEntriesByType('resource').filter((e) => e.initiatorType === 'fetch' && e.name.includes('/api/') && !e.name.includes('/api/chart/active'))
    .map((e) => { const u = new URL(e.name); return { path: u.pathname + u.search, s: e.startTime, e: e.responseEnd }; })`);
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
  // Pano has no use for the chart: neither its library nor a candle is fetched
  // until it is opened, and then on the last session's symbol.
  const library = () => js(`performance.getEntriesByType('resource').filter((e) => e.name.includes('lightweight-charts')).length`);
  const fromPano = await opening("/pano", `document.querySelectorAll('.home-card').length > 2`);
  const without = { library: await library(), page: firstPage(fromPano)?.path || "", twice: twice(fromPano) };
  check("P17 Pano grafiği indirmeden açılıyor, hiçbir istek ikinci kez gitmiyor", !without.library && !without.page && !without.twice.length, JSON.stringify(without));
  await nav('[data-group="chart"]'); await until(barsOf(watched.at(-1)), 20000); await sleep(1000);
  const opened = await asked(), pPage = firstPage(opened);
  check("P17b grafik oradan son sembolle açılıyor: kitaplığı bir kez, ilk sayfası bir kez, eski sayfa yok",
    (await library()) === 1 && pPage?.path.includes(encodeURIComponent(watched.at(-1))) && twice(opened).length === 0 && older(opened) === 0,
    JSON.stringify({ library: await library(), page: pPage?.path, twice: twice(opened), older: older(opened) }));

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
    // A tap opens that position alone; what can be done with it is written out.
    await js(`document.getElementById('pos-strip').click()`); await sleep(700);
    const acts = () => js(`({ pane: [...document.querySelectorAll('.sp-pane')].filter((p) => !p.hidden).map((p) => p.dataset.pane).join(), head: document.querySelector('#sp-position .pz-head')?.innerText.replace(/\\s+/g, ' '), acts: [...document.querySelectorAll('#sp-position .pz-acts button')].map((b) => b.textContent + (b.disabled ? ' –' : '')) })`);
    const one = await acts(), tall = await box("#side-panel");
    const post = (body) => js(`fetch('/api/demo').then((r) => r.json()).then((v) => fetch('/api/demo/positions/' + v.positions.find((p) => p.symbol === ${JSON.stringify(sym)}).id, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(${JSON.stringify(body)}) })).then((r) => r.status)`);
    check("P23 satıra dokunmak yalnız o pozisyonu açıyor: yön, lot, K/Z ve adıyla yazılı üç eylem; bölme içeriği kadar",
      one.pane === "position" && /^\S+ Long 0\.1 lot [+−]?[\d,.]+ \$$/.test(one.head) && one.acts.map((a) => a.replace(" –", "")).join("|") === "Başabaşa çek|Yarısını kapat|Pozisyonu kapat" && tall.h < 560 && tall.b <= 787, JSON.stringify({ one, tall }));

    // A stop typed there is sent when the box is left, says what it would cost
    // while it is typed, and shows on the page.
    const px = await js(`fetch('/api/demo').then((r) => r.json()).then((v) => v.positions.find((p) => p.symbol === ${JSON.stringify(sym)}).entry)`), stop = Math.round(px * 0.98);
    const hint = await js(`(async () => { const i = document.querySelector('#sp-position input'); i.focus(); i.value = ${JSON.stringify(String(stop))}; i.dispatchEvent(new Event('input', { bubbles: true })); await new Promise((r) => setTimeout(r, 200)); const said = document.querySelector('#sp-position .pz-levels small').textContent; i.dispatchEvent(new Event('change', { bubbles: true })); return said; })()`);
    await sleep(1500);
    const kept = await js(`fetch('/api/demo').then((r) => r.json()).then((v) => v.positions.find((p) => p.symbol === ${JSON.stringify(sym)}).stop)`);
    await js(`document.querySelector('#sp-position .pz-link').click()`); await sleep(1200);
    const page = await js(`({ path: location.pathname, sheet: !document.getElementById('side-panel').hidden, card: document.querySelector('.pz-card')?.innerText.replace(/\\s+/g, ' '), worth: document.querySelector('.pz-worth')?.innerText.replace(/\\s+/g, ' '), whose: document.querySelector('.pz-whose')?.innerText.replace(/\\s+/g, ' '), tabs: [...document.querySelectorAll('.pz-tabs button')].map((b) => b.textContent).join('|') })`);
    check("P23b yazılan SL ne kaybettireceğini söylüyor, kutudan çıkınca gidiyor ve sayfadaki kartta görünüyor",
      /^kapanırsa −[\d,.]+ \$$/.test(hint) && kept === stop && page.path === "/pozisyonlar" && !page.sheet && /Long 0\.1 lot .*Giriş [\d,.]+ Şimdi [\d,.]+ SL [\d,.]+ \(−[\d,.]+ \$\) TP yok/.test(page.card)
      && /^Net değer · Serbest demo/.test(page.whose) && /\$ açık [+−]?[\d,.]+ \$$/.test(page.worth) && page.tabs === "Açık 1|Emirler|Geçmiş", JSON.stringify({ hint, stop, kept, page }));
    await shot("phone_positions");

    // Half of it, then the rest, from the page's card.
    await js(`document.querySelector('.pz-card').click()`); await sleep(700);
    const press = (text) => js(`[...document.querySelectorAll('#sp-position .pz-acts button')].find((b) => b.textContent === ${JSON.stringify(text)}).click()`);
    // With an SL the sheet can have it move by itself: two switches under the boxes.
    const switches = () => js(`[...document.querySelectorAll('#sp-position .pz-follow .pz-row')].map((b) => b.getAttribute('aria-checked') + ' ' + b.innerText.replace(/\\s+/g, ' '))`);
    const turn = (n) => js(`document.querySelectorAll('#sp-position .pz-follow .pz-row')[${n}].click()`);
    const still = await switches();
    await turn(0); await sleep(1300);
    const going = await switches(), sheetFits = await js(`(() => { const p = document.getElementById('sp-position'); return p.scrollWidth <= p.clientWidth; })()`);
    await shot("phone_follow");
    await turn(0); await sleep(1300);
    check("P23f SL varken Takip eden stop ve 1R'de başabaş anahtarları; açılınca uzaklığı yazıyor", still.join("|") === "false Takip eden stop kapalı|false 1R'de başabaş kapalı"
      && /^true Takip eden stop [\d,.]+ geriden\|false 1R'de başabaş kapalı$/.test(going.join("|")) && sheetFits && (await switches()).join("|") === still.join("|"), JSON.stringify({ still, going, sheetFits }));
    await press("Yarısını kapat"); await sleep(400);
    await answer(js); await sleep(1300);
    const halved = await acts();
    await press("Pozisyonu kapat"); await sleep(400);
    const asked = await closing(js), fits = await js(`(() => { const d = document.querySelector('.ask-dlg[open]'), r = d?.getBoundingClientRect(); return !!r && r.left >= 0 && r.right <= innerWidth && d.scrollWidth <= d.clientWidth; })()`);
    await shot("phone_close");
    await answer(js); await sleep(1500);
    const left = await js(`({ open: document.querySelectorAll('.pz-card').length, none: document.querySelector('.pz-none')?.textContent, go: document.querySelector('.pz .primary')?.textContent, sheet: !document.getElementById('side-panel').hidden, toast: document.getElementById('toast').textContent })`);
    await js(`[...document.querySelectorAll('.pz-tabs button')].find((b) => b.textContent === 'Geçmiş').click()`); await sleep(300);
    const done = await js(`document.querySelector('.pz-card')?.innerText.replace(/\\s+/g, ' ')`);
    check("P23c kapatmadan soruyor; yarısı kapanınca bölme açık ve 0.05 lot, tamamı kapanınca bölme gidiyor, işlem Geçmiş'te",
      asked?.title === "Pozisyon kapatılsın mı?" && /Long 0\.05 lot$/.test(asked.what) && fits && /Long 0\.05 lot/.test(halved.head) && left.open === 0 && left.none === "Açık pozisyon yok." && left.go === "Grafikte işlem aç" && !left.sheet && / kapandı: /.test(left.toast) && /Long .*Giriş [\d,.]+ Ort\. çıkış [\d,.]+ Elle · kısmi · /.test(done), JSON.stringify({ asked, fits, halved, left, done }));
    // The list of demos says whether a close asks, and changes it.
    await js(`document.querySelector('.pz-account').click()`); await sleep(600);
    const says = [], flip = () => js(`(() => { const b = [...document.querySelectorAll('#sp-account .pz-row')].find((x) => x.textContent.startsWith('Kapatmadan önce')), was = b?.innerText.replace(/\\s+/g, ' '); b?.click(); return was; })()`);
    for (let i = 0; i < 2; i++) { says.push(await flip()); await sleep(300); }
    check("P23e Demo hesaplar'da Kapatmadan önce soruyor / sormuyor", says.join("|") === "Kapatmadan önce soruyor|Kapatmadan önce sormuyor" && (await js(`localStorage.getItem('demo.closeask')`)) === null, JSON.stringify(says));
    await js(`document.querySelector('#sp-account .pz-demo[aria-pressed="true"]').click()`); await sleep(500);
    await js(`[...document.querySelectorAll('.pz-tabs button')][0].click()`);
    await js(`[...document.querySelectorAll('.pz .primary')][0].click()`); await sleep(1500);
    const gone = await strip();
    check("P23d Grafikte işlem aç grafiğe götürüyor, SAT / AL orada; pozisyon kapanınca satır gitti", (await view()) === "view-chart" && !!(await box("#dq-buy")) && !gone.shown, JSON.stringify({ gone }));
  }

  {
    // The panes share one scale: the same name size, what is read no smaller
    // than what is pressed, and an alert's line read whole.
    const mine = await js(`fetch('/api/alerts', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ symbol: 'binance:BTCUSDT', kind: 'price', cond: 'down', price: 12345.67, note: '', mode: 'once' }) }).then((r) => r.json()).then((v) => v.id)`);
    await js(`import('@/alerts.js').then((m) => m.refresh())`);
    const px = (sel) => js(`(() => { const e = document.querySelector(${JSON.stringify(sel)}); return e && e.offsetParent ? parseFloat(getComputedStyle(e).fontSize) * (e.currentCSSZoom || 1) : 0; })()`);
    const names = {};
    for (const [pane, sel] of [["alerts", "#sp-alerts .pop-head span"], ["account", "#sp-account h2"], ["watch", '[data-pane="watch"] .side-head'], ["calendar", "#sp-cal .pop-head > div > div"]]) {
      await js(`${b.MOD("sidebar.js")}.then((m) => m.setPane('${pane}'))`); await sleep(500);
      names[pane] = await px(sel);
      if (pane !== "alerts") continue;
      names.line = await px("#sp-alerts .alert-what"); names.button = await px("#sp-alerts .alert-add");
      names.cut = await js(`[...document.querySelectorAll('#sp-alerts .alert-what')].filter((n) => n.scrollWidth > n.clientWidth + 1).length`);
    }
    // The next suite on this server must not find it.
    await js(`fetch('/api/alerts?id=${mine}', { method: 'DELETE' }).then((r) => r.status)`);
    names.left = await js(`fetch('/api/alerts').then((r) => r.json()).then((v) => v.alerts.filter((a) => a.price === 12345.67).length)`);
    check("P24 telefonda paneller tek ölçekte: adlar 16, okunan 14, düğme 13 px; alarm satırı kesilmiyor",
      ["alerts", "account", "watch", "calendar"].every((k) => names[k] === 16) && names.line === 14 && names.button === 13 && names.cut === 0 && names.left === 0, JSON.stringify(names));
  }
  // Into the Journal from Pano, as far from the server as a phone is: every part
  // stands where it will from the first frame it is seen. Thick grey bars came up
  // for a moment, a scrollbar took nine pixels and gave them back, and the +
  // button stood 58px high until the page had settled.
  await js(`localStorage.setItem('book.view', 'calendar')`);
  await send("Page.navigate", { url: `${await js("location.origin")}/pano` });
  await until(`document.querySelectorAll('.home-card').length > 2`); await sleep(1500);
  await send("Network.enable");
  const far = (latency) => send("Network.emulateNetworkConditions", { offline: false, latency, downloadThroughput: -1, uploadThroughput: -1 });
  await far(150);
  await js(`(() => { const seen = window.__seen = {}, end = performance.now() + 2200;
    const put = (k, v) => { if (v !== null) (seen[k] ||= new Set()).add(v); };
    const at = (sel) => { const n = document.querySelector('#view-book:not([hidden]) ' + sel); if (!n || !n.getClientRects().length) return null; const r = n.getBoundingClientRect(); return [r.left, r.top, r.width].map(Math.round).join(); };
    const step = () => { for (const sel of ['.bk-tab', '#bk-mode', '#bk-new', '.cal-title', '.cal-d', '.bk-kpi']) put(sel, at(sel)); put('ekran', innerWidth);
      const bar = document.querySelector('#view-book .skel'); if (bar && +getComputedStyle(bar).opacity > 0.05) put('yer tutucu göründü', true);
      if (performance.now() < end) requestAnimationFrame(step); }; requestAnimationFrame(step); })()`);
  await nav('[data-group="book"]'); await sleep(2700); await far(0);
  const stood = await js(`Object.fromEntries(Object.entries(__seen).map(([k, v]) => [k, [...v]]))`);
  check("P25 Pano'dan Journal'a geçerken hiçbir parça yerinden oynamıyor", Object.keys(stood).length === 7 && Object.values(stood).every((v) => v.length === 1), JSON.stringify(stood));
  check("P25b tarayıcı yazıyı kendiliğinden büyütmüyor", (await js(`getComputedStyle(document.documentElement).textSizeAdjust`)) === "100%");
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
