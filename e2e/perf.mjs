// Fluidity, measured: how fast a page opens and how smoothly it then runs,
// taken the same way for this app and for any public page, on a desktop and
// on a throttled phone. Not a pass/fail suite — it prints numbers to hold one
// change against the last, or this app against another site.
//
//   E2E_KEEP=1 ./e2e/run.sh perf          # the app, on the test server
//   node e2e/perf.mjs url <url> <name>    # any public page, no login
//
// PERF_PROFILES picks the profiles (default "pc phone"); PERF_OUT appends one
// JSON line per run to a file. Frame timings come from requestAnimationFrame in
// the top document, so a chart drawn inside a cross-origin iframe is not seen.
import { spawn } from "node:child_process";
import { appendFileSync, writeFileSync } from "node:fs";
import { ownPort, QUIET } from "./lib.mjs";

const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
const EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Lighthouse's phone: a mid-range CPU, four times slower, on a 4G-like line.
const PROFILES = {
  pc: { width: 1440, height: 900, scale: 1, mobile: false, cpu: 1, net: null },
  phone: { width: 390, height: 844, scale: 2, mobile: true, cpu: 4, net: { offline: false, latency: 150, downloadThroughput: 1.6e6 / 8, uploadThroughput: 750e3 / 8 } },
};

// Collected from the first byte, so nothing the page does early is missed.
const OBSERVE = `window.__p = { fcp: 0, lcp: 0, cls: 0, lt: [], ev: [] };
for (const [type, fn, extra] of [
  ['paint', (e) => { if (e.name === 'first-contentful-paint') __p.fcp = e.startTime; }],
  ['largest-contentful-paint', (e) => { __p.lcp = e.startTime; const el = e.element; __p.lcpEl = el ? (el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + (el.className && typeof el.className === 'string' ? '.' + el.className.trim().split(/\\s+/).slice(0, 2).join('.') : '') + ' «' + (el.textContent || '').trim().slice(0, 40) + '»') : e.url; }],
  ['layout-shift', (e) => { if (!e.hadRecentInput) __p.cls += e.value; }],
  ['longtask', (e) => { __p.lt.push([e.startTime, e.duration]); }],
  ['event', (e) => { __p.ev.push([e.name, e.duration]); }, { durationThreshold: 16 }],
]) { try { new PerformanceObserver((l) => l.getEntries().forEach(fn)).observe({ type, buffered: true, ...(extra || {}) }); } catch {} }`;

const FRAMES = `((ms) => new Promise((done) => { const t = []; let last = performance.now(); const end = last + ms;
  const tick = (now) => { t.push(now - last); last = now; now < end ? requestAnimationFrame(tick) : done(t); }; requestAnimationFrame(tick); }))`;

function frameStats(t, ms) {
  t = t.slice(1);
  const s = [...t].sort((a, b) => a - b);
  return {
    fps: Math.round(t.length / (ms / 1000)),
    slowPct: Math.round((100 * t.filter((d) => d > 33.4).length) / Math.max(1, t.length)),
    p95Ms: Math.round(s[Math.floor(s.length * 0.95)] || 0),
    worstMs: Math.round(s[s.length - 1] || 0),
  };
}

async function launch(port, prof) {
  const chrome = spawn(process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    ["--headless=new", "--no-first-run", ...QUIET, "--no-default-browser-check", `--remote-debugging-port=${port}`,
      `--user-data-dir=${TMP}/chrome-perf-${port}-${Date.now()}`, `--window-size=${prof.width},${prof.height}`, "about:blank"], { stdio: "ignore" });
  let target;
  for (let i = 0; i < 150 && !target; i++) {
    try { target = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find((t) => t.type === "page"); } catch {}
    await sleep(200);
  }
  if (!target) throw new Error("Chrome 30 sn içinde açılmadı");
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r) => ws.addEventListener("open", r, { once: true }));
  let id = 0;
  const pending = new Map(), waiters = [];
  const net = { bytes: 0, js: 0, n: 0, types: new Map() };
  ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); return; }
    if (m.method === "Network.responseReceived") net.types.set(m.params.requestId, m.params.type);
    if (m.method === "Network.loadingFinished") {
      net.n++; net.bytes += m.params.encodedDataLength;
      if (net.types.get(m.params.requestId) === "Script") net.js += m.params.encodedDataLength;
    }
    for (const w of [...waiters]) if (w.method === m.method) { waiters.splice(waiters.indexOf(w), 1); w.done(m); }
  });
  const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
  const js = async (expr) => {
    const r = await send("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true });
    if (r.result?.exceptionDetails) throw new Error("EVAL: " + (r.result.exceptionDetails.exception?.description || r.result.exceptionDetails.text));
    return r.result?.result?.value;
  };
  const wait = (method, ms) => new Promise((r) => { const w = { method, done: r }; waiters.push(w); setTimeout(() => { const i = waiters.indexOf(w); if (i >= 0) { waiters.splice(i, 1); r(null); } }, ms); });
  for (const d of ["Runtime", "Page", "Network"]) await send(`${d}.enable`);
  await send("Page.addScriptToEvaluateOnNewDocument", { source: OBSERVE });
  await send("Emulation.setDeviceMetricsOverride", { width: prof.width, height: prof.height, deviceScaleFactor: prof.scale, mobile: prof.mobile });
  if (prof.mobile) await send("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  const close = () => { try { ws.close(); } catch {} chrome.kill(); };
  const resetNet = () => { net.bytes = 0; net.js = 0; net.n = 0; net.types.clear(); };
  return { send, js, wait, net, resetNet, close };
}

// Throttling goes on after login and setup, so only what is measured pays it.
async function throttle(b, prof, on) {
  await b.send("Emulation.setCPUThrottlingRate", { rate: on ? prof.cpu : 1 });
  await b.send("Network.emulateNetworkConditions", on && prof.net ? prof.net : { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
}

async function measureLoad(b, url) {
  b.resetNet();
  await b.send("Network.clearBrowserCache");
  await b.send("Network.setCacheDisabled", { cacheDisabled: true });
  const loaded = b.wait("Page.loadEventFired", 45000);
  await b.send("Page.navigate", { url });
  await loaded;
  await sleep(6000); // late content: the largest paint, shifts, long tasks
  const p = await b.js(`(() => { const fcp = __p.fcp; const n = performance.getEntriesByType('navigation')[0];
    const tbt = __p.lt.filter(([s]) => s >= fcp).reduce((a, [, d]) => a + Math.max(0, d - 50), 0);
    return { fcpMs: Math.round(fcp), lcpMs: Math.round(__p.lcp), lcpEl: __p.lcpEl || '', cls: +__p.cls.toFixed(3), tbtMs: Math.round(tbt), longTasks: __p.lt.length, loadMs: Math.round(n?.loadEventEnd || 0) }; })()`);
  // A deliberate 120 ms block: if it is not seen, a TBT of 0 means nothing.
  p.probe = await b.js(`new Promise((r) => { const n = __p.lt.length; setTimeout(() => { const t = performance.now(); while (performance.now() - t < 120) {} setTimeout(() => r(__p.lt.length > n), 400); }, 0); })`);
  await b.send("Network.setCacheDisabled", { cacheDisabled: false });
  return { ...p, kb: Math.round(b.net.bytes / 1024), jsKb: Math.round(b.net.js / 1024), requests: b.net.n };
}

async function idleFrames(b, ms = 8000) { return frameStats(await b.js(`${FRAMES}(${ms})`), ms); }

// A gesture played while the frames are counted: wheel on a desktop, a finger
// on a phone.
async function gestureFrames(b, prof, x, y, kind, ms = 2500) {
  await b.js(`window.__fr = ${FRAMES}(${ms}); 0`);
  const steps = Math.floor(ms / 32), half = Math.floor(steps / 2);
  // Out and back, so the gesture ends where it began.
  const sway = (i) => (i < half ? -i : -(2 * half - i)) * 4;
  if (prof.mobile && kind === "drag") {
    await b.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
    for (let i = 0; i < steps; i++) {
      await b.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x: x + sway(i), y }] });
      await sleep(16);
    }
    await b.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  } else if (prof.mobile) {
    // Swipes up, then down: a finger lifts between them as a hand's does.
    for (let s = 0; s < Math.floor(steps / 12); s++) {
      const dir = s % 2 ? 1 : -1;
      await b.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
      for (let i = 1; i <= 10; i++) {
        await b.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ x, y: y + dir * i * 18 }] });
        await sleep(16);
      }
      await b.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
      await sleep(16);
    }
  } else if (kind === "drag") {
    await b.send("Input.dispatchMouseEvent", { type: "mousePressed", x, y, button: "left", clickCount: 1 });
    for (let i = 0; i < steps; i++) {
      await b.send("Input.dispatchMouseEvent", { type: "mouseMoved", x: x + sway(i), y, button: "left", buttons: 1 });
      await sleep(16);
    }
    await b.send("Input.dispatchMouseEvent", { type: "mouseReleased", x, y, button: "left", clickCount: 1 });
  } else {
    for (let i = 0; i < steps; i++) {
      await b.send("Input.dispatchMouseEvent", { type: "mouseWheel", x, y, deltaX: 0, deltaY: i < steps / 2 ? 120 : -120 });
      await sleep(16);
    }
  }
  return frameStats(await b.js("window.__fr"), ms);
}

async function tap(b, prof, x, y) {
  if (prof.mobile) {
    await b.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
    await b.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  } else {
    await b.send("Input.dispatchMouseEvent", { type: "mousePressed", x, y, button: "left", clickCount: 1 });
    await b.send("Input.dispatchMouseEvent", { type: "mouseReleased", x, y, button: "left", clickCount: 1 });
  }
}

const center = (b, sel) => b.js(`(() => { const el = [...document.querySelectorAll(${JSON.stringify(sel)})].find((e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0; });
  if (!el) return null; const r = el.getBoundingClientRect(); return { x: Math.round(r.left + r.width / 2), y: Math.round(r.top + r.height / 2) }; })()`);

async function app(prof, port) {
  const b = await launch(port, prof);
  try {
    await b.send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
    await b.js(`(() => { localStorage.setItem('tz', '180'); localStorage.setItem('steps.off', '1');
      document.getElementById('login-email').value = ${JSON.stringify(EMAIL)}; document.getElementById('login-password').value = ${JSON.stringify(PASSWORD)};
      document.getElementById('login-submit').click(); })()`);
    await sleep(4000);
    await throttle(b, prof, true);
    const load = await measureLoad(b, BASE + "/");
    const idle = await idleFrames(b);
    // Switching views, the way a hand does it. Each tap is checked against the
    // address it should lead to, so a tap that missed is not read as fast.
    const INPUT = ["pointerdown", "pointerup", "click", "mousedown", "mouseup", "touchstart", "touchend"];
    const views = [];
    // A tab's label, not its middle: the middle can land on the caret, which
    // lists the group's pages instead. A phone has its own bar (#mobile-nav).
    for (const view of ["home", "book", "chart", "book", "home"]) {
      const at = await center(b, `.tab[data-view="${view}"] .tab-label, .mn-btn[data-group="${view}"]`);
      const before = await b.js("location.pathname");
      await b.js("__p.ev.length = 0");
      if (at) { await tap(b, prof, at.x, at.y); await sleep(1800); }
      const after = await b.js("location.pathname");
      const ev = (await b.js("__p.ev")).filter(([n]) => INPUT.includes(n));
      views.push({ view, found: !!at, moved: before !== after, at: after, ms: ev.length ? Math.round(Math.max(...ev.map(([, d]) => d))) : 16 });
    }
    const hit = views.filter((v) => v.moved);
    const tapMs = hit.length ? Math.max(...hit.map((v) => v.ms)) : null;
    const tapsSeen = `${hit.length}/${views.length} geçti; ` + views.map((v) => `${v.view} ${v.moved ? v.ms + " ms" : v.found ? "geçmedi" : "yok"}`).join(", ");
    const chartAt = await center(b, '.tab[data-view="chart"] .tab-label, .mn-btn[data-group="chart"]');
    if (chartAt) { await tap(b, prof, chartAt.x, chartAt.y); await sleep(1800); }
    const host = await center(b, "#chart-host");
    // The drag counts only if the chart really moved under it.
    const range = `import('@/chart.js').then((m) => JSON.stringify(m.chartState().chart?.timeScale().getVisibleLogicalRange()))`;
    const r0 = host ? await b.js(range) : null;
    const drag = host ? await gestureFrames(b, prof, host.x, host.y, "drag", 1250) : null;
    const r1 = host ? await b.js(range) : null;
    if (drag) drag.moved = r0 !== r1;
    const homeAt = await center(b, '.tab[data-view="home"] .tab-label, .mn-btn[data-group="home"]');
    if (homeAt) { await tap(b, prof, homeAt.x, homeAt.y); await sleep(1500); }
    const scroll = await gestureFrames(b, prof, Math.round(prof.width / 2), Math.round(prof.height * 0.6), "scroll");
    return { load, idle, tapMs, tapsSeen, views, chartDrag: drag, scroll };
  } finally { b.close(); }
}

async function page(prof, port, url, label) {
  const b = await launch(port, prof);
  try {
    await throttle(b, prof, true);
    const load = await measureLoad(b, url);
    // PERF_SHOTS=dir keeps a picture of what was measured: a site may serve a
    // phone a different page than a desktop.
    if (process.env.PERF_SHOTS) {
      const r = await b.send("Page.captureScreenshot", { format: "jpeg", quality: 60 });
      writeFileSync(`${process.env.PERF_SHOTS}/${(label || "page").replace(/\W+/g, "-")}-${prof.mobile ? "phone" : "pc"}.jpg`, Buffer.from(r.result.data, "base64"));
    }
    const idle = await idleFrames(b);
    const scroll = await gestureFrames(b, prof, Math.round(prof.width / 2), Math.round(prof.height * 0.6), "scroll");
    return { load, idle, scroll };
  } finally { b.close(); }
}

function report(name, profName, r) {
  const L = r.load;
  const fr = (f) => (f ? `${f.fps} fps, yavaş kare %${f.slowPct}, en kötü ${f.worstMs} ms${f.moved === false ? " (grafik KAYMADI)" : ""}` : "—");
  console.log(`\n${name} · ${profName}`);
  console.log(`  açılış      FCP ${L.fcpMs} ms · LCP ${L.lcpMs} ms · load ${L.loadMs ? L.loadMs + " ms" : "bitmedi"} · kilitlenme (TBT) ${L.tbtMs} ms · uzun görev ${L.longTasks}${L.probe ? "" : " (uzun görev ölçümü ÇALIŞMIYOR)"}`);
  console.log(`  LCP öğesi   ${L.lcpEl || "—"}`);
  console.log(`  kayma       CLS ${L.cls}`);
  console.log(`  aktarılan   ${L.kb} KB (JS ${L.jsKb} KB) · ${L.requests} istek`);
  console.log(`  boşta       ${fr(r.idle)}`);
  if ("tapMs" in r) console.log(`  sekme       en yavaş tepki ${r.tapMs ?? "—"} ms · ${r.tapsSeen}`);
  if ("chartDrag" in r) console.log(`  grafik      ${fr(r.chartDrag)}`);
  console.log(`  kaydırma    ${fr(r.scroll)}`);
  if (process.env.PERF_OUT) appendFileSync(process.env.PERF_OUT, JSON.stringify({ name, profile: profName, at: new Date().toISOString(), ...r }) + "\n");
}

const profiles = (process.env.PERF_PROFILES || "pc phone").split(/\s+/).filter(Boolean);
const [mode, url, label] = process.argv.slice(2);
let port = ownPort(19480);
for (const p of profiles) {
  const prof = PROFILES[p];
  if (!prof) throw new Error(`profil yok: ${p}`);
  if (mode === "url") report(label || url, p, await page(prof, port++, url, label));
  else report("trader", p, await app(prof, port++));
}
