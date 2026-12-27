// End-to-end check of TradingView-style navigation, with real input events:
// wheel anchors, Shift+wheel, free drag and auto scale, price axis, keys,
// the way back to the present, and a drawing drag that leaves the scale alone.
import { spawn } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
import { ownPort, QUIET } from "./lib.mjs";
// Settings come from e2e/run.sh, which starts a fresh server for the suites.
const E2E_EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const E2E_PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";


const CHROME = process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
const OUT = TMP + "/shots-nav";
mkdirSync(OUT, { recursive: true });
const port = ownPort(19287);
const chrome = spawn(CHROME, ["--headless=new", "--disable-gpu", "--no-first-run", ...QUIET, `--remote-debugging-port=${port}`,
  `--user-data-dir=${TMP}/chrome-nav-${Date.now()}`, "--window-size=1440,900", "about:blank"], { stdio: "ignore" });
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
});
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const js = async (expr) => {
  const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
  if (r.result?.exceptionDetails) throw new Error("EVAL: " + (r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text));
  return r.result?.result?.value;
};
const results = [];
const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
const MOD = (file) => `import('@/${file}')`;
const S = (body) => js(`${MOD("chart.js")}.then(async (M) => { const S = M.chartState(); const ts = S.chart.timeScale(); const ps = S.chart.priceScale('right'); ${body} })`);

const mouse = (type, x, y, extra = {}) => send("Input.dispatchMouseEvent", { type, x, y, ...extra });
const wheel = async (x, y, deltaY, modifiers = 0, deltaX = 0) => { await mouse("mouseWheel", x, y, { deltaX, deltaY, modifiers }); await sleep(250); };
const drag = async (x0, y0, x1, y1, steps = 12) => {
  await mouse("mouseMoved", x0, y0, { button: "none" });
  await mouse("mousePressed", x0, y0, { button: "left", buttons: 1, clickCount: 1 });
  for (let i = 1; i <= steps; i++) await mouse("mouseMoved", x0 + (x1 - x0) * i / steps, y0 + (y1 - y0) * i / steps, { button: "left", buttons: 1 });
  await mouse("mouseReleased", x1, y1, { button: "left", buttons: 0, clickCount: 1 });
  await sleep(300);
};
const KEYS = { ArrowLeft: 37, ArrowRight: 39, ArrowUp: 38, ArrowDown: 40, r: 82 };
const key = async (k, modifiers = 0, code) => {
  const c = code || (k.length === 1 ? "Key" + k.toUpperCase() : k);
  await send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: k, code: c, windowsVirtualKeyCode: KEYS[k], modifiers });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: k, code: c, windowsVirtualKeyCode: KEYS[k], modifiers });
  await sleep(300);
};
const view = () => S(`const r = ts.getVisibleLogicalRange(); const n = S.candles.length; const last = S.candles[n - 1];
  const stage = document.getElementById('chart-stage').getBoundingClientRect();
  return { from: r.from, to: r.to, n, spacing: ts.options().barSpacing, pos: ts.scrollPosition(), auto: ps.options().autoScale,
    lastX: ts.timeToCoordinate(last.time), paneW: ts.width(), stageL: stage.left, stageT: stage.top, stageH: stage.height,
    midPrice: S.main.coordinateToPrice(stage.height * 0.4), autoBtn: document.getElementById('btn-auto').classList.contains('on'),
    live: !document.getElementById('btn-realtime').hidden };`);

for (const d of ["Runtime", "Page"]) await send(`${d}.enable`);
await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
await js(`(() => { for (const k of ['layout', 'layout-cells']) localStorage.removeItem(k); localStorage.setItem('tz', '180'); })()`);
await js(`(() => { localStorage.setItem('layers.v1','1'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
await sleep(4000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(4000);
await S(`if (S.layer.items.length) await S.layer.clearAll(); return true;`);

let v0 = await view();
const cx = v0.stageL + v0.paneW * 0.5, cy = v0.stageT + v0.stageH * 0.4;
check("N0 başlangıçta auto açık, düğme yanıyor", v0.auto && v0.autoBtn, JSON.stringify({ auto: v0.auto, btn: v0.autoBtn }));

// 1. Plain wheel: the right edge stays, the bars change width.
let a = await view();
await wheel(cx, cy, -300);
let b = await view();
// The right margin is kept in bars, as TradingView keeps it: the newest bar
// stays the same number of bars from the edge while every bar widens.
check("N1 tekerlek: sağ kenar çapalı, barlar genişledi", b.spacing > a.spacing && Math.abs(b.pos - a.pos) < 0.01, `aralık ${a.spacing.toFixed(2)}→${b.spacing.toFixed(2)}, sağ kenara uzaklık ${a.pos.toFixed(2)}→${b.pos.toFixed(2)} bar`);

// 2. Ctrl + wheel: the bar under the pointer stays.
const px = v0.stageL + v0.paneW * 0.35;
// Read within the bar, not in whole ones as the library answers. And from the
// pane's right edge: a nearer view can drop a six-figure price from the axis,
// which then narrows, and the library keeps the bars by the edge that moved.
const under = `(() => { const w = ts.width(), x = ${px - v0.stageL - v0.paneW} + w, n = ts.coordinateToLogical(x); return { w, L: n + (x - ts.logicalToCoordinate(n)) / ts.options().barSpacing }; })()`;
a = await S(`return { ...${under}, spacing: ts.options().barSpacing };`);
await wheel(px, cy, -300, 2);
b = await S(`return { ...${under}, spacing: ts.options().barSpacing, rb: ts.options().rightBarStaysOnScroll };`);
check("N2 Ctrl+tekerlek: imlecin altındaki bar yerinde", b.spacing > a.spacing && Math.abs(b.L - a.L) < 0.6 && b.rb === true, `bar ${a.L.toFixed(2)}→${b.L.toFixed(2)}, bölme ${a.w}→${b.w} px, aralık ${a.spacing.toFixed(2)}→${b.spacing.toFixed(2)}, sonra sağ kenar çapası ${b.rb}`);

// 3. Shift + wheel: moves through time, same width.
a = await view();
await wheel(cx, cy, 400, 8);
b = await view();
check("N3 Shift+tekerlek: kaydırır, yakınlaştırmaz", Math.abs(b.spacing - a.spacing) < 1e-9 && Math.abs(b.pos - a.pos) > 5, `konum ${a.pos.toFixed(1)}→${b.pos.toFixed(1)}, aralık aynı`);

// 4. A sideways drag keeps auto.
await key("r", 1, "KeyR"); // Alt+R first: a known view
a = await view();
await drag(cx, cy, cx - 240, cy + 3);
b = await view();
check("N4 yatay sürükleme: kaydırır, auto açık kalır", b.auto && b.to > a.to + 10, `görünüm ${a.to.toFixed(1)}→${b.to.toFixed(1)}, auto ${b.auto}`);

// 5. A vertical drag moves the chart and takes auto off.
a = await view();
await drag(cx, cy, cx, cy + 120);
b = await view();
check("N5 dikey sürükleme: grafik oynadı, auto kapandı", !b.auto && !b.autoBtn && Math.abs(b.midPrice - a.midPrice) > 0, `orta fiyat ${a.midPrice.toFixed(1)}→${b.midPrice.toFixed(1)}, auto ${b.auto}, düğme ${b.autoBtn}`);

// 6. The auto button puts it back.
await js(`document.getElementById('btn-auto').click()`); await sleep(400);
b = await view();
check("N6 auto düğmesi ölçeği geri getirir", b.auto && b.autoBtn, JSON.stringify({ auto: b.auto, btn: b.autoBtn }));

// 7. Dragging the price axis takes auto off (in the library); the button follows.
const axisX = v0.stageL + v0.paneW + 20;
await drag(axisX, cy, axisX, cy + 80);
b = await view();
check("N7 fiyat ekseni sürüklenince auto kapanır, düğme söner", !b.auto && !b.autoBtn, JSON.stringify({ auto: b.auto, btn: b.autoBtn }));

// 8. Double click on the price axis restores auto.
await mouse("mousePressed", axisX, cy, { button: "left", buttons: 1, clickCount: 1 });
await mouse("mouseReleased", axisX, cy, { button: "left", buttons: 0, clickCount: 1 });
await mouse("mousePressed", axisX, cy, { button: "left", buttons: 1, clickCount: 2 });
await mouse("mouseReleased", axisX, cy, { button: "left", buttons: 0, clickCount: 2 });
await sleep(500);
b = await view();
check("N8 fiyat eksenine çift tık auto'yu açar", b.auto && b.autoBtn, JSON.stringify({ auto: b.auto, btn: b.autoBtn }));

// 9. Keys.
await js(`document.activeElement?.blur?.()`);
a = await view(); await key("ArrowLeft"); b = await view();
const left1 = b.pos - a.pos;
await key("ArrowRight"); const c = await view();
check("N9 ←/→ bir bar", Math.abs(left1 + 1) < 0.01 && Math.abs(c.pos - b.pos - 1) < 0.01, `← ${left1.toFixed(2)}, → ${(c.pos - b.pos).toFixed(2)}`);
a = await view(); await key("ArrowLeft", 2); b = await view();
check("N10 Ctrl+← daha uzağa", a.pos - b.pos >= 10, `${(a.pos - b.pos).toFixed(1)} bar`);
a = await view(); await key("ArrowUp", 2); b = await view();
check("N11 Ctrl+↑ yakınlaştırır", Math.abs(b.spacing / a.spacing - 1.25) < 0.01, `${a.spacing.toFixed(2)}→${b.spacing.toFixed(2)}`);
await drag(cx, cy, cx, cy - 100); // auto off again
await key("r", 1, "KeyR");
b = await view();
check("N12 Alt+R: auto açık, en yeni bar ekranda", b.auto && b.autoBtn && b.to >= b.n - 1, JSON.stringify({ auto: b.auto, to: b.to, n: b.n }));

// 13. Scrolled back, the way to the present appears; it brings the newest bar back.
await S(`ts.scrollToPosition(-300, false); return true;`); await sleep(400);
a = await view();
check("N13 geçmişe gidince » düğmesi görünür", a.live && a.to < a.n - 1, JSON.stringify({ live: a.live, to: a.to, n: a.n }));
await js(`document.getElementById('btn-realtime').click()`); await sleep(700);
b = await view();
check("N14 » en yeni bara getirir ve kaybolur", !b.live && b.to >= b.n - 1 && Math.abs(b.pos - 30) < 0.5, JSON.stringify({ live: b.live, to: b.to, pos: b.pos }));

// 15. Moving a drawing up or down is not a chart drag: the scale stays on auto.
const hl = await S(`const p = S.main.coordinateToPrice(${v0.stageH * 0.5}); const t = S.candles.at(-40).time;
  await S.layer.adopt({ id: 'nav-' + Date.now(), tool: 'horizontal', points: [{ time: t, price: p }], style: { color: '#e0a93b', width: 2, dash: [] }, visible: null, hidden: false, locked: false, z: 1 });
  return { y: S.main.priceToCoordinate(p), p };`);
await drag(cx, v0.stageT + hl.y, cx, v0.stageT + hl.y + 70);
b = await S(`return { auto: ps.options().autoScale, p: S.layer.items.at(-1).points[0].price };`);
check("N15 çizim taşımak ölçeği kapatmaz", b.auto && b.p !== hl.p, JSON.stringify({ auto: b.auto, moved: b.p !== hl.p }));
await S(`await S.layer.clearAll(); return true;`);

check("N16 konsol temiz", issues.length === 0, issues.join(" | "));
console.log(results.join("\n"));
ws.close(); chrome.kill();
process.exit(0);
