// End-to-end check of the TradingView look: ranges, theme cycle, the axis
// countdown, rail modes, bottom bar, no emoji left in the chrome.
import { spawn } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
// Settings come from e2e/run.sh, which starts a fresh server for the suites.
const E2E_EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const E2E_PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";


const CHROME = process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
const OUT = TMP + "/shots-tv";
mkdirSync(OUT, { recursive: true });
const port = 19285;
const chrome = spawn(CHROME, ["--headless=new", "--disable-gpu", "--no-first-run", `--remote-debugging-port=${port}`,
  `--user-data-dir=${TMP}/chrome-tve-${Date.now()}`, "--window-size=1440,900", "about:blank"], { stdio: "ignore" });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let target;
for (let i = 0; i < 150 && !target; i++) {
  try { target = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find((t) => t.type === "page"); } catch {}
  await sleep(200);
}
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener("open", r, { once: true }));
let id = 0; const pending = new Map(); const issues = [];
ws.addEventListener("message", (ev) => {
  const m = JSON.parse(ev.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); return; }
  if (m.method === "Runtime.exceptionThrown") issues.push("istisna: " + (m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text).slice(0, 300));
  if (m.method === "Runtime.consoleAPICalled" && m.params.type === "error") issues.push("error: " + JSON.stringify(m.params.args.map((a) => a.value ?? a.description)).slice(0, 300));
  if (m.method === "Network.responseReceived" && m.params.response.url.includes("/api/") && m.params.response.status >= 400) issues.push(`http ${m.params.response.status} ${m.params.response.url.slice(0, 160)}`);
});
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const js = async (expr) => {
  const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
  if (r.result?.exceptionDetails) throw new Error("EVAL: " + (r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text));
  return r.result?.result?.value;
};
const shot = async (name) => { const r = await send("Page.captureScreenshot", { format: "png" }); writeFileSync(`${OUT}/${name}.png`, Buffer.from(r.result.data, "base64")); };
const results = [];
const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
const MOD = (file) => `import('@/${file}')`;
const S = (body) => js(`${MOD("chart.js")}.then(async (M) => { const S = M.chartState(); const ts = S.chart.timeScale(); ${body} })`);

for (const d of ["Runtime", "Page", "Network"]) await send(`${d}.enable`);
await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
await js(`(() => { for (const k of ['layout', 'layout-cells', 'kz', 'volume']) localStorage.removeItem(k); localStorage.setItem('tz', '180'); localStorage.setItem('terminal-theme', 'grafit'); })()`);
await js(`(() => { localStorage.setItem('layers.v1','1'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
await sleep(4000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(4000);

// Defaults: sessions on, volume off, TV font on the axis, grouped prices.
const d = await S(`return { kz: S.killzones, vol: S.volumeOn, volData: S.volume.data().length, font: S.chart.options().layout.fontFamily,
  fmt: S.chart.options().localization.priceFormatter(80712.04), kzOn: document.getElementById('btn-killzone').classList.contains('on') };`);
// Both Inter files must have arrived: the Turkish subset holds ğ, ş and İ.
// (A family name matches in any case; the minified stylesheet writes it
// "inter".)
// document.fonts.check would say true for a face never declared at all.
d.inter = await js(`document.fonts.load('12px Inter', 'ağşİ').then(() => [...document.fonts].filter((f) => f.family.replace(/"/g, '').toLowerCase() === 'inter' && f.status === 'loaded').length)`) === 2;
check("T1 seanslar açık, hacim kapalı", d.kz && d.kzOn && !d.vol && d.volData === 0, JSON.stringify(d));
check("T2 eksen Inter (yüklü, Türkçe dahil) ve 80,712.04 biçimi", /^"Inter"/.test(d.font) && d.inter && d.fmt === "80,712.04", `${d.fmt} · ${d.font.slice(0, 40)} · yüklü ${d.inter}`);

// No emoji left in the chart chrome.
const emoji = await js(`(() => { const t = [...document.querySelectorAll('.topbar, .chart-toolbar, .draw-rail, .chart-status')].map((n) => n.textContent).join(' ');
  return [...t.matchAll(/[\\u{1F300}-\\u{1FAFF}\\u{2600}-\\u{27BF}]/gu)].map((m) => m[0]); })()`);
check("T3 çerçevede emoji kalmadı", emoji.length === 0, emoji.join(" "));

// Rail modes live at the foot of the rail and still toggle.
const rail = await js(`(() => { const r = document.getElementById('draw-rail'); const ids = ['btn-magnet', 'btn-lock-draw', 'btn-hide-draw'];
  return ids.map((x) => { const b = document.getElementById(x); return { x, inRail: !!b && r.contains(b) }; }); })()`);
check("T4 mıknatıs/kilit/göz sol rayda", rail.every((r) => r.inRail), JSON.stringify(rail));
await js(`document.getElementById('btn-magnet').click(); document.getElementById('btn-hide-draw').click()`);
const modes = await S(`return { magnet: S.layer.magnet, hidden: S.layer.hidden, eyeOn: document.getElementById('btn-hide-draw').classList.contains('on') };`);
check("T5 ray düğmeleri çalışıyor", modes.magnet && modes.hidden && modes.eyeOn, JSON.stringify(modes));
await js(`document.getElementById('btn-magnet').click(); document.getElementById('btn-hide-draw').click()`);

// The countdown is painted under the last-price label, on the axis.
const cd = await S(`const bar = S.candles.at(-1); const y = S.main.priceToCoordinate(bar.close); const paneW = ts.width();
  const axisW = S.chart.priceScale('right').width(); const o = document.getElementById('draw-layer'); const sc = o.width / o.getBoundingClientRect().width;
  const px = o.getContext('2d').getImageData(Math.round((paneW + axisW / 2) * sc), Math.round((y + 13) * sc), 1, 1).data;
  return { y, a: px[3], r: px[0], g: px[1], b: px[2], timerGone: !document.getElementById('bar-timer') };`);
check("T6 bar sayacı fiyat ekseninde, son fiyatın altında", cd.a > 200 && cd.timerGone, JSON.stringify(cd));

// A drawing stays in the plot: it ran on over the price axis and struck its
// numbers through. Only a level's own price is written there.
const inPlot = await S(`const o = document.getElementById('draw-layer'), sc = o.width / o.getBoundingClientRect().width; const paneW = ts.width(), axisW = S.chart.priceScale('right').width();
  const at = (x, y) => [...o.getContext('2d').getImageData(Math.round(x * sc), Math.round(y * sc), 1, 1).data];
  const kept = S.layer.items, hidden = S.layer.hidden; const put = (tool, points) => { S.layer.hidden = false; S.layer.items = [{ id: 'e2e', tool, z: 1, style: { color: '#ff00ff', width: 4 }, points }]; S.layer.redraw(); };
  const y = 60, price = S.main.coordinateToPrice(y), t = (i) => S.candles.at(i).time;
  put('ray', [{ time: t(-30), price }, { time: t(-10), price }]);
  const ray = { plot: at(paneW - 6, y), axis: at(paneW + axisW / 2, y) };
  put('horizontal', [{ time: t(-10), price }]);
  const level = { plot: at(paneW - 6, y), axis: at(paneW + axisW - 6, y) };
  S.layer.items = kept; S.layer.hidden = hidden; S.layer.redraw();
  return { ray, level };`);
const pink = (p) => p[0] > 200 && p[1] < 60 && p[2] > 200 && p[3] > 200;
check("T6b çizim fiyat eksenine taşmıyor, yatay çizginin fiyatı eksende", pink(inPlot.ray.plot) && inPlot.ray.axis[3] === 0 && pink(inPlot.level.plot) && pink(inPlot.level.axis), JSON.stringify(inPlot));

// Ranges: 1G opens a day of 1m bars; 1Y a year of days.
// A cold week of minute bars takes the provider several seconds: wait for the
// new timeframe's bars, not a fixed time, and see the chart say it is loading.
const landed = async (step) => {
  for (let i = 0; i < 50; i++) {
    const ok = await S(`const c = S.candles; return c.length > 2 && c.at(-1).time - c.at(-2).time === ${step} && document.getElementById('chart-loading').hidden;`);
    if (ok) return true;
    await sleep(500);
  }
  return false;
};
await js(`[...document.querySelectorAll('#range-group .rng')].find((b) => b.textContent === '1G').click()`);
let sawLoading = false;
for (let i = 0; i < 10 && !sawLoading; i++) { await sleep(100); sawLoading = await js(`!document.getElementById('chart-loading').hidden`); }
const got1m = await landed(60); await sleep(400);
let r = await S(`const v = ts.getVisibleRange(); return { iv: S.interval, span: v ? v.to - v.from : 0 };`);
check("T7 1G: 1 dakikalık, ~1 gün; yüklenirken rozet görünüyor", got1m && r.iv === "1m" && r.span > 0.9 * 86400 && r.span < 1.2 * 86400, JSON.stringify({ ...r, sawLoading }));
await js(`[...document.querySelectorAll('#range-group .rng')].find((b) => b.textContent === '1Y').click()`);
await landed(86400); await sleep(400);
r = await S(`const v = ts.getVisibleRange(); return { iv: S.interval, span: v ? v.to - v.from : 0 };`);
check("T8 1Y: günlük, ~1 yıl", r.iv === "1d" && r.span > 0.9 * 365 * 86400 && r.span < 1.1 * 366 * 86400, JSON.stringify(r));
await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(3000);

// Bottom bar: clock in the chart's zone, log toggles the scale.
const clock = await js(`document.getElementById('chart-clock').textContent`);
check("T9 alt çubukta saat (UTC+3)", /^\d\d:\d\d:\d\d UTC\+3$/.test(clock), clock);
await js(`document.getElementById('btn-log').click()`); await sleep(400);
const lg = await S(`return { mode: S.chart.priceScale('right').options().mode, on: document.getElementById('btn-log').classList.contains('on') };`);
check("T10 log alt çubuktan", lg.mode === 1 && lg.on, JSON.stringify(lg));
await js(`document.getElementById('btn-log').click()`);

// The toggle goes between the dark theme and the light one last used; the
// TradingView theme keeps a white chart in a black frame.
const look = async () => ({ ...(await js(`({ t: document.documentElement.dataset.theme, bar: getComputedStyle(document.querySelector('.chart-toolbar')).backgroundColor, meta: document.querySelector('meta[name="theme-color"]').content })`)),
  chart: await S(`return S.chart.options().layout.background.color;`) });
const put = async (id) => { await js(`${MOD("core.js")}.then((m) => m.setTheme('${id}'))`); await sleep(500); };
const flip = async () => { await js(`document.getElementById('theme-toggle').click()`); await sleep(500); return look(); };
const seen = [await look(), await flip(), await flip()];
await put("krem");
seen.push(await flip(), await flip());
check("T11 tema düğmesi koyu ile son kullanılan açık arasında gider gelir", seen.map((x) => x.t).join(",") === "grafit,kagit,grafit,grafit,krem", JSON.stringify(seen.map((x) => x.t)));
check("T11b grafik ve tarayıcı çubuğu temayla değişir", seen[0].chart === "#1a1b1d" && seen[0].meta === "#1a1b1d" && seen[1].chart === "#ffffff" && seen[1].meta === "#ffffff" && seen[4].chart === "#f5efe4", JSON.stringify(seen));
await put("tradingview");
const tv = await look();
check("T12 TradingView teması: beyaz grafik, siyah araç çubuğu", tv.chart === "#ffffff" && tv.bar === "rgb(0, 0, 0)" && tv.meta === "#000000", JSON.stringify(tv));

// The theme is on before anything is painted (themeboot.js), and a name from
// before the themes had names becomes the theme that took its place.
await js(`localStorage.setItem('terminal-theme', 'light')`);
await send("Page.addScriptToEvaluateOnNewDocument", { source: `window.__at = null; new MutationObserver((_, o) => { if (document.body) { window.__at = document.documentElement.dataset.theme || 'yok'; o.disconnect(); } }).observe(document, { childList: true, subtree: true });` });
await send("Page.reload"); await sleep(5000);
const boot = await js(`({ at: window.__at, now: document.documentElement.dataset.theme, kept: localStorage.getItem('terminal-theme'), body: getComputedStyle(document.body).backgroundColor })`);
check("T12b tema gövde çizilmeden önce takılı; eski ad yenisine geçer", boot.at === "kagit" && boot.now === "kagit" && boot.kept === "kagit" && boot.body === "rgb(255, 255, 255)", JSON.stringify(boot));
await put("grafit");

// Phone width: the page does not move sideways; the chart's head folds into
// two rows that fit, and the timeframes scroll inside their own row.
await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(900);
const ph = await js(`(() => { const tb = document.querySelector('.chart-toolbar'), tf = document.getElementById('tf-group');
  return { sw: document.documentElement.scrollWidth, w: innerWidth, tbOver: tb.scrollWidth - tb.clientWidth, tf: getComputedStyle(tf).overflowX }; })()`);
check("T13 telefonda sayfa taşmıyor, başlık sığıyor, periyotlar kendi satırında kayıyor", ph.sw <= ph.w && ph.tbOver <= 1 && ph.tf === "auto", JSON.stringify(ph));
await shot("tv-phone");
await send("Emulation.clearDeviceMetricsOverride");

// Yahoo's EURUSD is one price a minute: its bars are joined, each opening
// where the one before closed, so 1m, 5m and 15m read without gaps. A
// minute whose price did not change stays flat (about half, in quiet hours),
// so at 1m the flag may still say so; from 5m up it has no cause.
const joins = [];
for (const iv of ["1m", "5m", "15m"]) {
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('yahoo:EURUSD=X', '${iv}'))`); await sleep(5000);
  joins.push(await S(`const cs = S.candles; let gaps = 0, flat = 0;
    for (let i = 1; i < cs.length; i++) {
      if (cs[i].time - cs[i-1].time < 6 * 3600 && cs[i].open !== cs[i-1].close) gaps++;
      if (cs[i].open === cs[i].high && cs[i].high === cs[i].low && cs[i].low === cs[i].close) flat++;
    }
    return { iv: S.interval, n: cs.length, gaps, flat: Math.round(100 * flat / cs.length), flag: !document.getElementById('chart-flat').hidden };`));
  await shot(`tv-eurusd-${iv}`);
}
check("T15 EURUSD 1m/5m/15m barlar boşluksuz (önceki kapanıştan açılıyor), 5m ve üstünde düz bar uyarısı yok",
  joins.every((j) => j.n > 100 && j.gaps === 0) && !joins[1].flag && !joins[2].flag, JSON.stringify(joins));

// A pair slow to come, clicked again and again, is loaded once: the clicks
// wait for the load under way instead of cancelling it and starting over.
// The bars are held back a second so all three clicks land inside the load;
// one that came back sooner would let the third reload a pair already shown,
// which a click on it is meant to do.
const again = await js(`(async () => {
  const m = await ${MOD("chart.js")};
  const asked = [];
  const real = window.fetch;
  window.fetch = (u, o) => {
    if (!String(u).includes('/api/candles')) return real(u, o);
    asked.push(String(u));
    return new Promise((r) => setTimeout(r, 1000)).then(() => real(u, o));
  };
  try {
    const loads = [m.loadSymbol('binance:SOLUSDT', '30m')];
    await new Promise((r) => setTimeout(r, 150));
    loads.push(m.loadSymbol('binance:SOLUSDT', '30m'));
    await new Promise((r) => setTimeout(r, 150));
    loads.push(m.loadSymbol('binance:SOLUSDT', '30m'));
    await Promise.all(loads);
  } finally { window.fetch = real; }
  const S = m.chartState();
  return { asked: asked.length, symbol: S.symbol, iv: S.interval, n: S.candles.length };
})()`);
check("T16 yüklenen sembole üç tık: tek istek, grafik o sembolde",
  again.asked === 1 && again.symbol === "binance:SOLUSDT" && again.iv === "30m" && again.n > 100, JSON.stringify(again));

// The candles wear the trader's colours from Grafik ayarları — body,
// outline and wick — keep them after a reload, and give them back to the
// theme on asking.
const candleOpts = () => js(`${MOD("chart.js")}.then((m) => { const o = m.chartState().main.options(); return { up: o.upColor, down: o.downColor, edge: o.borderUpColor, wick: o.wickDownColor, theme: m.seriesColors().candleUp }; })`);
const themeUp = (await candleOpts()).up;
await js(`document.getElementById('btn-chart-settings').click()`); await sleep(300);
await js(`(() => { const [u, d] = document.querySelectorAll('.chart-settings input[type=color]');
  u.value = '#2962ff'; u.dispatchEvent(new Event('input', { bubbles: true }));
  d.value = '#ff9800'; d.dispatchEvent(new Event('input', { bubbles: true })); })()`);
const picked = await candleOpts();
await js(`location.reload()`); await sleep(6000);
const kept = await candleOpts();
await js(`document.getElementById('btn-chart-settings').click()`); await sleep(300);
await js(`document.querySelector('.chart-settings .cs-reset').click()`); await sleep(200);
const reset = await candleOpts();
check("T17 mum renkleri ayarlardan değişiyor, yenilemede kalıyor, temaya dönüyor",
  picked.up === "#2962ff" && picked.edge === "#2962ff" && picked.down === "#ff9800" && picked.wick === "#ff9800"
    && kept.up === "#2962ff" && kept.down === "#ff9800" && reset.up === themeUp && reset.theme === themeUp,
  JSON.stringify({ themeUp, picked, kept, reset }));

// The instrument's name opens the chart's own search, as TradingView's: a
// pick opens the symbol and leaves the watchlist alone. A letter typed on
// the chart opens it with that letter; a tool's letter keeps its tool.
const watchN = () => js(`fetch('/api/watchlist').then((r) => r.json()).then((w) => (w.items || w).length)`);
const symbolNow = () => js(`${MOD("chart.js")}.then((m) => m.chartState().symbol)`);
const listed = await watchN();
await js(`document.getElementById('chart-symbol').click()`); await sleep(500);
const opened = await js(`({ pop: !!document.querySelector('.sym-search'), focus: document.activeElement?.classList.contains('ind-q') })`);
await js(`(() => { const i = document.querySelector('.sym-search .ind-q'); i.value = 'ADA'; i.dispatchEvent(new Event('input')); })()`); await sleep(900);
const hits = await js(`[...document.querySelectorAll('.sym-search .ind-item b')].map((b) => b.textContent)`);
await js(`document.querySelector('.sym-search .ind-q').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`); await sleep(2500);
const picked2 = { symbol: await symbolNow(), listed: await watchN(), gone: await js(`!document.querySelector('.sym-search')`) };
check("T18 sembol adı aramayı açar; seçim grafiği açar, listeye eklemez",
  opened.pop && opened.focus && hits[0] === "ADAUSDT" && picked2.symbol === "binance:ADAUSDT" && picked2.listed === listed && picked2.gone,
  JSON.stringify({ opened, hits: hits.slice(0, 3), picked2, listed }));
await js(`document.querySelector('.chart-stage, #chart-stage')?.focus?.(); document.activeElement?.blur?.()`);
await js(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'd', bubbles: true }))`); await sleep(400);
const seeded = await js(`document.querySelector('.sym-search .ind-q')?.value ?? null`);
await js(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`); await sleep(200);
await js(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 't', bubbles: true }))`); await sleep(300);
const tool = await js(`({ search: !!document.querySelector('.sym-search'), tool: !!document.querySelector('[data-tool="trend"].on, [data-tool="trend"][aria-pressed="true"], .rail .on[data-tool="trend"]') })`);
await js(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`); await sleep(200);
check("T18b bir harf aramayı o harfle açar; T yine trend aracı", seeded === "D" && !tool.search, JSON.stringify({ seeded, tool }));
await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT'))`); await sleep(2000);

// Grafik ayarları carries the theme and the time zone too, the same
// switches as the account menu's and the status bar's.
await js(`document.getElementById('btn-chart-settings').click()`); await sleep(300);
const tzBefore = await js(`document.getElementById('tz-select').value`);
const themeBefore = await js(`document.documentElement.dataset.theme || 'dark'`);
const tzPick = await js(`(() => { const s = document.querySelector('.chart-settings select[aria-label="Saat dilimi"]'); const o = [...s.options].find((x) => x.value !== s.value); s.value = o.value; s.dispatchEvent(new Event('change')); return o.value; })()`);
await js(`(() => { const s = document.querySelector('.chart-settings select[aria-label="Tema"]'); s.value = 'kagit'; s.dispatchEvent(new Event('change')); })()`); await sleep(400);
const view2 = await js(`({ tz: document.getElementById('tz-select').value, stored: localStorage.getItem('tz'), theme: document.documentElement.dataset.theme })`);
await js(`(() => { const s = document.querySelector('.chart-settings select[aria-label="Tema"]'); s.value = ${JSON.stringify(themeBefore)}; s.dispatchEvent(new Event('change')); })()`);
await js(`(() => { const s = document.querySelector('.chart-settings select[aria-label="Saat dilimi"]'); s.value = ${JSON.stringify(tzBefore)}; s.dispatchEvent(new Event('change')); })()`); await sleep(300);
await js(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`);
check("T19 grafik ayarlarında tema ve saat dilimi, alt çubukla aynı ayar",
  view2.tz === tzPick && view2.stored === tzPick && view2.theme === "kagit", JSON.stringify({ tzBefore, tzPick, view2 }));

check("T14 konsol temiz", issues.length === 0, issues.join(" | "));
console.log(results.join("\n"));
ws.close(); chrome.kill();
process.exit(0);
