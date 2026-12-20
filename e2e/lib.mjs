// Shared headless-Chrome plumbing for the key-level checks: launch, log in,
// evaluate, screenshot. Import it from a script in this directory.
import { spawn } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
// Settings come from e2e/run.sh, which starts a fresh server for the suites.
const E2E_EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const E2E_PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";


export const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
export const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
export const OUT = TMP + "/shots";
mkdirSync(OUT, { recursive: true });
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export async function open({ port = 19291, width = 1440, height = 810, scale = 2, theme = "mixed" } = {}) {
  const chrome = spawn(process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", ["--headless=new", "--disable-gpu", "--no-first-run",
    `--remote-debugging-port=${port}`, `--user-data-dir=${TMP}/chrome-kl-${Date.now()}`, `--window-size=${width},${height}`, "about:blank"], { stdio: "ignore" });
  let target;
  // Up to 30 s: on a fresh CI runner the first Chrome or two took over the
  // 10 s this once allowed, and their suites stopped before a single check.
  for (let i = 0; i < 150 && !target; i++) {
    try { target = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find((t) => t.type === "page"); } catch {}
    await sleep(200);
  }
  if (!target) throw new Error("Chrome 30 sn içinde açılmadı");
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r) => ws.addEventListener("open", r, { once: true }));
  let id = 0; const pending = new Map(); const issues = []; const listeners = [];
  ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); return; }
    for (const f of listeners) f(m);
    if (m.method === "Runtime.exceptionThrown") issues.push("istisna: " + (m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text).slice(0, 300));
    if (m.method === "Runtime.consoleAPICalled" && (m.params.type === "error" || m.params.type === "warning")) issues.push(m.params.type + ": " + JSON.stringify(m.params.args.map((a) => a.value ?? a.description)).slice(0, 300));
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
    return `${OUT}/${name}.png`;
  };
  const MOD = (file) => `import('@/${file}')`;
  for (const d of ["Runtime", "Page"]) await send(`${d}.enable`);
  await send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: scale, mobile: width < 700 });
  await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
  await js(`(() => { for (const k of ['layout', 'layout-cells']) localStorage.removeItem(k); localStorage.setItem('tz', '180'); localStorage.setItem('terminal-theme', '${theme}'); localStorage.setItem('theme.tv', '1'); localStorage.setItem('steps.off', '1'); })()`);
  // The sheet suites read the Journal as its list; journal_calendar opens the month itself.
  await js(`(() => { localStorage.setItem('layers.v1','1'); localStorage.setItem('book.view','list'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
  await sleep(4000);
  await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
  const load = async (symbol, interval = "15m", wait = 4000) => {
    await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('${symbol}', '${interval}'))`);
    await sleep(wait);
  };
  const close = () => { try { ws.close(); } catch {} chrome.kill(); };
  // on hears the protocol's events (a domain must be enabled first).
  const on = (fn) => listeners.push(fn);
  return { send, js, shot, MOD, load, issues, close, on };
}

// Results, printed the way the other suites print them.
export function tally() {
  const results = [];
  const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
  const print = (issues = []) => {
    console.log(results.join("\n"));
    const bad = results.filter((r) => r.startsWith("✗")).length;
    console.log(`\n${results.length - bad}/${results.length} geçti`);
    if (issues.length) console.log("SORUN (konsol):\n" + issues.join("\n"));
  };
  return { check, print, results };
}
