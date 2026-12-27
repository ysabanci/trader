// End-to-end check of step 1d: history paging, time kept across timeframes,
// Yahoo 4h, saved charts opening with their own objects.
import { spawn } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
import { ownPort, QUIET } from "./lib.mjs";
// Settings come from e2e/run.sh, which starts a fresh server for the suites.
const E2E_EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const E2E_PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";


const CHROME = process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
const OUT = TMP + "/shots-1e";
mkdirSync(OUT, { recursive: true });
const port = ownPort(19265);
const chrome = spawn(CHROME, ["--headless=new", "--disable-gpu", "--no-first-run", ...QUIET, `--remote-debugging-port=${port}`,
  `--user-data-dir=${TMP}/chrome-1e-${Date.now()}`, "--window-size=1440,900", "about:blank"], { stdio: "ignore" });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let target;
for (let i = 0; i < 150 && !target; i++) {
  try { target = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find((t) => t.type === "page"); } catch {}
  await sleep(200);
}
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener("open", r, { once: true }));
let id = 0; const pending = new Map(); const issues = []; const candleReqs = [];
ws.addEventListener("message", (ev) => {
  const m = JSON.parse(ev.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); return; }
  if (m.method === "Runtime.exceptionThrown") issues.push("istisna: " + (m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text).slice(0, 300));
  if (m.method === "Runtime.consoleAPICalled" && (m.params.type === "error")) issues.push(m.params.type + ": " + JSON.stringify(m.params.args.map((a) => a.value ?? a.description)).slice(0, 300));
  if (m.method === "Network.requestWillBeSent" && m.params.request.url.includes("/api/candles")) candleReqs.push(m.params.request.url);
  if (m.method === "Network.responseReceived" && m.params.response.url.includes("/api/") && m.params.response.status >= 400) issues.push(`http ${m.params.response.status} ${m.params.response.url.slice(0, 160)}`);
  if (m.method === "Page.javascriptDialogOpening") send("Page.handleJavaScriptDialog", { accept: true });
});
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const js = async (expr) => {
  const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
  if (r.result?.exceptionDetails) throw new Error("EVAL: " + (r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text));
  return r.result?.result?.value;
};
const shot = async (name) => {
  const r = await send("Page.captureScreenshot", { format: "png" });
  writeFileSync(`${OUT}/${name}.png`, Buffer.from(r.result.data, "base64"));
};
const mouse = async (type, x, y, button = "left", clickCount = 1) =>
  send("Input.dispatchMouseEvent", { type, x, y, button, clickCount, buttons: type === "mouseReleased" ? 0 : (button === "left" ? 1 : 2) });
const click = async (x, y) => { await mouse("mouseMoved", x, y, "none"); await mouse("mousePressed", x, y); await mouse("mouseReleased", x, y); await sleep(150); };
const drag = async (x0, y0, x1, y1) => {
  await mouse("mouseMoved", x0, y0, "none"); await mouse("mousePressed", x0, y0);
  for (let i = 1; i <= 10; i++) await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: x0 + (x1 - x0) * i / 10, y: y0 + (y1 - y0) * i / 10, button: "left", buttons: 1 });
  await mouse("mouseReleased", x1, y1); await sleep(200);
};
const KEYCODE = { t: 84, Backspace: 8, Escape: 27 };
const key = async (k) => {
  const code = k.length === 1 ? "Key" + k.toUpperCase() : k;
  await send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: k, code, windowsVirtualKeyCode: KEYCODE[k] });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: k, code, windowsVirtualKeyCode: KEYCODE[k] });
  await sleep(250);
};

const results = [];
const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
const S = (body) => js(`import('@/chart.js').then(async (M) => { const S = M.chartState(); const ts = S.chart.timeScale(); ${body} })`);
const info = () => S(`const r = ts.getVisibleLogicalRange(); const n = S.candles.length;
  const mid = Math.max(0, Math.min(n - 1, Math.round((r.from + r.to) / 2)));
  return { n, first: S.candles[0]?.time, last: S.candles[n - 1]?.time, from: r.from, to: r.to, mid: S.candles[mid]?.time,
    interval: S.interval, symbol: S.symbol, done: S.history.done, vr: ts.getVisibleRange() };`);
const waitFor = async (cond, ms = 15000) => {
  const t0 = Date.now();
  while (Date.now() - t0 < ms) { if (await S(`return !!(${cond});`)) return true; await sleep(300); }
  return false;
};
const load = async (sym, iv) => { await js(`import('@/chart.js').then((m) => m.loadSymbol('${sym}', '${iv}'))`); await sleep(800); };
const fmt = (t) => new Date(t * 1000).toISOString().slice(0, 16).replace("T", " ");
const toastText = () => js(`document.getElementById('toast')?.hidden ? '' : document.getElementById('toast')?.textContent || ''`);

// ── 1e: multi-chart ────────────────────────────────────────────────────
const typeText = async (text) => { for (const ch of text) await send("Input.dispatchKeyEvent", { type: "char", text: ch }); await sleep(150); };
const press = async (k, code, vk, modifiers = 0) => {
  await send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: k, code, windowsVirtualKeyCode: vk, modifiers });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: k, code, windowsVirtualKeyCode: vk, modifiers });
  await sleep(250);
};
const rect = async (sel) => JSON.parse(await js(`JSON.stringify(document.querySelector(${JSON.stringify(sel)})?.getBoundingClientRect() || null)`));
const clickSel = async (sel) => { const r = await rect(sel); if (!r) return false; await click(Math.round(r.left + r.width / 2), Math.round(r.top + r.height / 2)); return true; };
const cells = () => S(`return { layout: S.layout, grid: document.getElementById('chart-grid').className, main: [S.symbol, S.interval],
  cells: S.cells.map((c) => ({ sym: c.symbol, iv: c.interval, n: c.candles.length, linked: c.linked, link: c.link, items: c.layer.items.length, last: c.candles.at(-1)?.close, hov: !!c.hovering })) };`);
const posts = [];
ws.addEventListener("message", (ev) => {
  const m = JSON.parse(ev.data);
  if (m.method === "Network.requestWillBeSent" && m.params.request.url.endsWith("/api/chart/active")) posts.push(m.params.request.postData);
});

for (const d of ["Runtime", "Page", "Network"]) await send(`${d}.enable`);
await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
await js(`(() => { for (const k of ['layout', 'layout-cells', 'sync-time', 'sync-cross', 'indicators.v2', 'indicators.cell1.v2']) localStorage.removeItem(k); localStorage.setItem('indicators', '[]'); })()`);
await js(`(() => { localStorage.setItem('layers.v1','1'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
await sleep(4000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(1000);
await load("binance:BTCUSDT", "1h"); await sleep(1500);
await S(`if (S.layer.items.length) await S.layer.clearAll(); const t = S.candles.at(-20).time, p = S.candles.at(-20).close;
  await S.layer.adopt({ id: 'mc-' + Date.now(), tool: 'horizontal', points: [{ time: t, price: p }], style: { color: '#e0a93b', width: 2, dash: [] }, visible: null, hidden: false, locked: false, z: 1 });`);

let c0 = await cells();
check("M0 başlangıç tek grafik", c0.layout === "1" && c0.cells.length === 0 && /layout-1/.test(c0.grid), JSON.stringify(c0));

// 1. Layout menu → 4.
await clickSel("#btn-more"); await sleep(300); await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => b.textContent.startsWith('Çoklu')).click()`); await sleep(300);
const menuItems = await js(`[...document.querySelectorAll('.lay-menu button')].map((b) => b.textContent)`);
check("M1 düzen menüsü açıldı (5 düzen)", menuItems.length === 5, menuItems.join(" | "));
await js(`[...document.querySelectorAll('.lay-menu button')].find((b) => b.textContent.includes('2 × 2')).click()`);
await waitFor(`S.cells.length === 3 && S.cells.every((c) => c.candles.length > 50)`, 20000);
await sleep(1200);
let c1 = await cells();
check("M2 2×2: üç yan grafik, ana 1h → 4h / 1d / 1w", c1.cells.length === 3 && JSON.stringify(c1.cells.map((c) => c.iv)) === JSON.stringify(["4h", "1d", "1w"]) && c1.cells.every((c) => c.sym === "binance:BTCUSDT" && c.linked && c.n > 50), JSON.stringify(c1.cells));
const lastPost = posts.at(-1) || "";
check("M3 sunucuya dört grafik bildirildi", /"charts"/.test(lastPost) && (lastPost.match(/"symbol"/g) || []).length === 4, lastPost.slice(0, 200));
check("M4 ana grafiğin çizimleri yan grafiklerde", c1.cells.every((c) => c.items === 1), c1.cells.map((c) => c.items).join(","));
await shot("M-layout4");

// 2. Live bars reach the companions: the 4h cell's last close follows BTC.
const before4h = c1.cells[0].last;
const moved = await waitFor(`S.cells[0].candles.at(-1).close !== ${before4h}`, 30000);
const c2 = await cells();
check("M5 canlı mum yan grafiğe akıyor (4h son kapanış güncellendi)", moved, `${before4h} → ${c2.cells[0].last}`);

// 3. Crosshair: a move on the main chart shows on the companions.
const st = await rect("#chart-stage");
await mouse("mouseMoved", Math.round(st.left + st.width * 0.5), Math.round(st.top + st.height * 0.4), "none"); await sleep(400);
const cross = await S(`return S.cells.map((c) => c.hovering);`);
check("M6 imleç eşitleme: ana grafikteki imleç yan grafiklerde", cross.every(Boolean), JSON.stringify(cross));
await mouse("mouseMoved", 5, 5, "none"); await sleep(300);

// 4. Time sync: scrolled back, the companions' right edge follows.
await S(`const n = S.candles.length; ts.setVisibleLogicalRange({ from: n - 400, to: n - 240 });`); await sleep(800);
const ts1 = await S(`const r = ts.getVisibleLogicalRange(); const t = S.candles[Math.floor(r.to)].time;
  return { main: t, cells: S.cells.map((c) => { const cr = c.chart.timeScale().getVisibleLogicalRange(); const i = Math.min(c.candles.length - 1, Math.floor(cr.to)); return { right: c.candles[i]?.time, next: c.candles[i + 1]?.time }; }) };`);
check("M7 zaman eşitleme: geri kaydırınca yan grafiklerin sağ kenarı aynı ana",
  ts1.cells.every((c) => c.right <= ts1.main && (c.next === undefined || c.next > ts1.main)), JSON.stringify(ts1));
await S(`const n = S.candles.length; ts.setVisibleLogicalRange({ from: n - 160, to: n + 6 });`); await sleep(800);
const live = await S(`return S.cells.map((c) => { const r = c.chart.timeScale().getVisibleLogicalRange(); return r.to >= c.candles.length - 1; });`);
check("M8 ana grafik canlıya dönünce yan grafikler de canlı", live.every(Boolean), JSON.stringify(live));

// 5. A companion's own timeframe.
await js(`(() => { const s = document.querySelector('.chart-cell[data-slot="2"] .cell-tf'); s.value = '4h'; s.dispatchEvent(new Event('change')); })()`);
await waitFor(`S.cells[1].interval === '4h' && S.cells[1].candles.length > 50`, 15000); await sleep(400);
const saved = JSON.parse(await js(`localStorage.getItem('layout-cells')`) || "[]");
check("M9 yan grafiğin periyodu değişti ve kaydedildi", saved[1]?.interval === "4h", JSON.stringify(saved));
await js(`(() => { const s = document.querySelector('.chart-cell[data-slot="2"] .cell-tf'); s.value = '1d'; s.dispatchEvent(new Event('change')); })()`);
await waitFor(`S.cells[1].interval === '1d'`, 15000); await sleep(400);

// 6. ⤢: the 4h companion becomes the main chart.
await clickSel('.chart-cell[data-slot="1"] .cell-main');
await waitFor(`S.interval === '4h' && S.cells[0].interval === '1h' && S.cells[0].candles.length > 50`, 20000); await sleep(600);
const c6 = await cells();
check("M10 ⤢ ile yer değiştirdi: ana 4h, yan grafik 1h", c6.main[1] === "4h" && c6.cells[0].iv === "1h", JSON.stringify([c6.main, c6.cells[0]]));

// 7. Unlink one and give it its own instrument; the linked ones follow the main.
const pickLink = async (slot, link) => {
  await clickSel(`.chart-cell[data-slot="${slot}"] .cell-link`); await sleep(250);
  await clickSel(`.link-menu button[data-link="${link}"]`); await sleep(300);
};
await pickLink(3, "none");
await js(`(() => { const i = document.querySelector('.chart-cell[data-slot="3"] .cell-sym-input'); i.focus(); i.select(); })()`);
await typeText("ETHUSDT"); await press("Enter", "Enter", 13);
await waitFor(`S.cells[2].symbol === 'binance:ETHUSDT' && S.cells[2].candles.length > 10`, 15000); await sleep(400);
await load("binance:SOLUSDT", "4h");
await waitFor(`S.cells[0].symbol === 'binance:SOLUSDT' && S.cells[1].symbol === 'binance:SOLUSDT'`, 20000); await sleep(800);
const c7 = await cells();
check("M11 ayrılan grafik kendi sembolünde kaldı, bağlılar ana grafiği izledi",
  c7.cells[2].sym === "binance:ETHUSDT" && !c7.cells[2].linked && c7.cells[0].sym === "binance:SOLUSDT" && c7.cells[1].sym === "binance:SOLUSDT", JSON.stringify(c7.cells.map((c) => c.sym)));
const ethRows = await js(`import('@/core.js').then((C) => C.api('/api/drawings?symbol=binance:ETHUSDT&space=')).then((r) => r.length)`);
const ethIds = await S(`return S.cells[2].layer.items.every((i) => !S.layer.items.includes(i));`);
check("M12 farklı sembolde kendi çizimleri, ana grafiğinkiler değil", c7.cells[2].items === ethRows && ethIds, `${c7.cells[2].items} öğe, sunucuda ETH ${ethRows}`);

// 8. Drawing on the main chart still works in a layout.
const st2 = await rect("#chart-stage");
const n0 = await S(`return S.layer.items.length;`);
await key("t");
await click(Math.round(st2.left + st2.width * 0.35), Math.round(st2.top + st2.height * 0.3));
await click(Math.round(st2.left + st2.width * 0.65), Math.round(st2.top + st2.height * 0.45));
await sleep(500);
const n1 = await S(`return { main: S.layer.items.length, mirrored: S.cells.slice(0, 2).map((c) => c.layer.items.length) };`);
check("M13 düzen açıkken ana grafikte çizim yapılabiliyor ve yan grafiklere yansıyor", n1.main === n0 + 1 && n1.mirrored.every((k) => k === n1.main), JSON.stringify(n1));

// 9. Survives a reload.
await send("Page.reload"); await sleep(5000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
await waitFor(`S.cells.length === 3 && S.cells.every((c) => c.candles.length > 10)`, 20000); await sleep(800);
const c9 = await cells();
check("M14 yenileyince düzen ve yan grafikler geri geldi", c9.layout === "4" && c9.cells.length === 3 && c9.cells[2].sym === "binance:ETHUSDT" && !c9.cells[2].linked, JSON.stringify(c9.cells.map((c) => [c.sym, c.iv, c.linked])));

// 9b. Colour groups: two orange companions show one instrument, typed into
// either; the main chart moves only the blue one.
await pickLink(2, "orange");
await pickLink(3, "orange");
await waitFor(`S.cells[2].symbol === S.cells[1].symbol && S.cells[2].candles.length > 10`, 20000); await sleep(400);
const g1 = await cells();
check("M18 turuncuya geçen grafik turuncu grubun sembolünü aldı", g1.cells[1].link === "orange" && g1.cells[2].link === "orange" && g1.cells[2].sym === g1.cells[1].sym && g1.cells[0].link === "main",
  JSON.stringify(g1.cells.map((c) => [c.sym, c.link])));
await js(`(() => { const i = document.querySelector('.chart-cell[data-slot="3"] .cell-sym-input'); i.focus(); i.select(); })()`);
await typeText("BNBUSDT"); await press("Enter", "Enter", 13);
await waitFor(`S.cells[1].symbol === 'binance:BNBUSDT' && S.cells[2].symbol === 'binance:BNBUSDT' && S.cells[1].candles.length > 10`, 20000); await sleep(400);
await load("binance:ETHUSDT", "4h");
await waitFor(`S.cells[0].symbol === 'binance:ETHUSDT'`, 20000); await sleep(800);
const g2 = await cells();
check("M19 turunculardan birine yazılan sembol ötekine geçti; ana grafik yalnız maviyi taşıdı",
  g2.cells[0].sym === "binance:ETHUSDT" && g2.cells[1].sym === "binance:BNBUSDT" && g2.cells[2].sym === "binance:BNBUSDT", JSON.stringify(g2.cells.map((c) => [c.sym, c.link])));
const look = await js(`JSON.stringify([...document.querySelectorAll('.chart-cell')].map((c) => [c.dataset.link, getComputedStyle(c).boxShadow.includes('inset'), !!c.querySelector('.cell-link .link-dot')]))`);
const savedLinks = JSON.parse(await js(`localStorage.getItem('layout-cells')`) || "[]").map((c) => c.link);
check("M20 renk şeridi ve noktası görünüyor, renkler kaydedildi", look === JSON.stringify([["main", true, true], ["orange", true, true], ["orange", true, true]]) && JSON.stringify(savedLinks) === JSON.stringify(["main", "orange", "orange"]),
  `${look} · ${JSON.stringify(savedLinks)}`);

// 10. Phone width: one chart; wide again: the layout returns.
await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 800, deviceScaleFactor: 2, mobile: true }); await sleep(1200);
const phone = await cells();
check("M15 telefon genişliğinde tek grafik", phone.cells.length === 0 && /layout-1/.test(phone.grid), phone.grid);
await send("Emulation.clearDeviceMetricsOverride"); await sleep(1500);
await waitFor(`S.cells.length === 3`, 15000);
const wide = await cells();
check("M16 genişleyince düzen geri geldi", wide.cells.length === 3 && /layout-4/.test(wide.grid), wide.grid);

// The price scale's mode is one choice for every chart on screen.
const modes = () => S(`return [S.chart, ...S.cells.map((c) => c.chart)].map((ch) => ch.priceScale('right').options().mode);`);
await S(`M.setScaleMode('pct');`); await sleep(300);
const pctModes = await modes();
await S(`M.setScaleMode('normal');`); await sleep(300);
const normalModes = await modes();
check("M16b % ölçeği yan grafiklere de geçiyor, normale dönünce hepsi dönüyor",
  pctModes.length === 4 && pctModes.every((m) => m === 2) && normalModes.every((m) => m === 0), JSON.stringify({ pctModes, normalModes }));

// 11. Back to one.
await clickSel("#btn-more"); await sleep(300); await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => b.textContent.startsWith('Çoklu')).click()`); await sleep(300);
await js(`[...document.querySelectorAll('.lay-menu button')].find((b) => b.textContent.includes('Tek grafik')).click()`); await sleep(800);
const one = await cells();
const onePost = posts.at(-1) || "";
check("M17 tek grafiğe dönünce yan grafikler kalktı, sunucuya tek grafik bildirildi", one.cells.length === 0 && (onePost.match(/"symbol"/g) || []).length === 1, onePost.slice(0, 120));

// cleanup
await js(`(() => { for (const k of ['layout', 'layout-cells', 'indicators.cell1.v2', 'indicators.cell2.v2', 'indicators.cell3.v2']) localStorage.removeItem(k); })()`);
await load("binance:BTCUSDT", "1h");
await S(`if (S.layer.items.length) await S.layer.clearAll();`);
await load("binance:SOLUSDT", "4h");
await S(`if (S.layer.items.length) await S.layer.clearAll();`);

console.log(results.join("\n"));
console.log(issues.length ? "SORUNLAR:\n" + issues.join("\n") : "konsol temiz");
ws.close(); chrome.kill();
process.exit(0);
