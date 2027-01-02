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
// QUIET keeps a fresh browser to itself: every new profile fetched Chrome's own
// models, 38 MB a start and gigabytes over a day of runs. Outside CI it is kept
// off the internet altogether, no name but this machine's being found. The one
// suite that needs a service out there says so (open's online).
export const QUIET = ["--disable-component-update", "--disable-background-networking", "--disable-sync",
  "--disable-features=OptimizationGuideModelDownloading,OptimizationHintsFetching,OptimizationTargetPrediction,OptimizationHints",
  ...(process.env.CI ? [] : ["--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1 , EXCLUDE localhost"])];

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Runs in every page a suite opens. el() skips an empty child; the browser's
// own append and replaceChildren write it out as the word "null", which stood
// over the alerts of everyone with notifications on. A hole handed to one of
// them, or a figure that came out as "undefined" or "NaN", fails the suite.
const WATCH = `(() => {
  const say = (what) => console.error('BOŞ PARÇA ' + what + ' ' + (new Error().stack || '').split('\\n').filter((l) => /\\.js/.test(l)).slice(0, 2).map((l) => l.trim().replace(/https?:[^ )]*\\/v\\/[0-9a-f]+/, '')).join(' < '));
  for (const proto of [Element.prototype, DocumentFragment.prototype]) for (const name of ['append', 'prepend', 'replaceChildren', 'before', 'after', 'replaceWith']) {
    const own = proto[name]; if (!own) continue;
    proto[name] = function (...kids) { if (kids.some((k) => k === null || k === undefined || k === false)) say(name + ' ' + (this.id || this.className || this.tagName)); return own.apply(this, kids); };
  }
  const bad = /\\b(undefined|NaN)\\b|\\[object |Invalid Date|\\b1 Oca 1\\b/, look = (n) => {
    if (n.nodeType === 3) { if (bad.test(n.nodeValue) && !n.parentElement?.closest('script, style')) say('«' + n.nodeValue.trim().slice(0, 60) + '» ' + (n.parentElement?.className || '')); return; }
    if (n.nodeType === 1) { const w = document.createTreeWalker(n, NodeFilter.SHOW_TEXT); for (let t; (t = w.nextNode());) look(t); }
  };
  new MutationObserver((ms) => { for (const m of ms) { if (m.type === 'characterData') look(m.target); else if (m.type === 'attributes') { const v = m.target.getAttribute(m.attributeName); if (v && bad.test(v)) say(m.attributeName + '=«' + v.slice(0, 60) + '»'); } else m.addedNodes.forEach(look); } })
    .observe(document, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ['title', 'aria-label', 'placeholder'] });
})()`;
const holes = new Set();

// syntheticPrice is internal/market/synthetic.go's price of a symbol whose level
// is base, at a moment: the suites' market is a fixed function of time, so one
// that needs a trade to win or to lose looks ahead instead of hoping.
const fnv = (...parts) => {
  let h = 0xcbf29ce484222325n;
  const mix = (byte) => { h = ((h ^ BigInt(byte)) * 0x100000001b3n) & 0xffffffffffffffffn; };
  for (const p of parts) { for (const c of new TextEncoder().encode(p)) mix(c); mix(0); }
  return h;
};
const unit = (h) => Number(h >> 11n) / 2 ** 53 * 2 - 1;
const WAVES = [[0.08, 29 * 86400], [0.03, 127 * 3600], [0.012, 19 * 3600], [0.005, 187 * 60], [0.002, 37 * 60], [0.0006, 4 * 60], [0.0002, 47]];
export function syntheticPrice(symbol, base, ms, wild = 1) {
  const sec = Math.floor(ms / 1000);
  const waves = WAVES.reduce((move, [amp, period], i) => move + amp * (period < 300 ? wild : 1) * Math.sin(2 * Math.PI * sec / period + (unit(fnv("phase", symbol, String(i))) + 1) * Math.PI), 0);
  return base * (1 + waves + 0.0001 * unit(fnv("noise", symbol, String(Math.floor(sec / 60)))));
}

// WILD is the coin whose minutes are the liveliest (syntheticWild in internal/market).
export const WILD = "binance:AVAXUSDT";
export const wildAt = (ms) => syntheticPrice("AVAXUSDT", 40, ms, 60);

// faint lists the text under WCAG AA (4.5:1; 3:1 when large): the element, the
// ratio and what it says. Dimmed parts are left out — what is past, disabled
// or outside the month is quiet on purpose — and so is what is covered or folded.
// With ink, only what is written in the theme's inks is read: the platform's own
// green, red and blue in the TradingView theme are not ours to darken.
export const faint = (js, ink) => js(`(() => {
  const rgb = (h) => 'rgb(' + [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)).join(', ') + ')';
  const num = (s) => { const m = s.match(/^(rgba?|color)\\((?:srgb )?([^)]+)\\)/); if (!m) return [0, 0, 0, 0]; const p = m[2].split(/[ ,\\/]+/).filter(Boolean).map(Number), k = m[1] === 'color' ? 1 : 255; return [p[0] / k, p[1] / k, p[2] / k, p[3] ?? 1]; };
  const lay = (t, g) => [0, 1, 2].map((i) => t[i] * t[3] + g[i] * (1 - t[3])).concat(1);
  const lum = (c) => { const [r, g, b] = c.map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b; };
  const out = {}, walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n; (n = walk.nextNode());) {
    const text = n.textContent.trim(), e = n.parentElement;
    if (!/[\\p{L}\\p{N}]/u.test(text) || !e || e.closest('svg, script, style, option, [hidden], details:not([open]) > :not(summary)')) continue;
    const range = document.createRange(); range.selectNodeContents(n); const q = range.getBoundingClientRect();
    if (q.width < 2 || q.bottom < 0 || q.top > innerHeight || q.right < 0 || q.left > innerWidth) continue;
    const cs = getComputedStyle(e), grounds = []; let op = 1;
    if (${!!ink} && !['--text', '--text-2', '--text-muted'].some((t) => rgb(cs.getPropertyValue(t).trim()) === cs.color)) continue;
    for (let p = e; p; p = p.parentElement) { const c = getComputedStyle(p), g = num(c.backgroundColor); op *= +c.opacity; if (g[3] > 0) { grounds.push(g); if (g[3] > 0.999) break; } }
    const top = document.elementFromPoint(q.left + q.width / 2, q.top + q.height / 2);
    if (op < 0.95 || cs.visibility === 'hidden' || (top && !e.contains(top) && !top.contains(e))) continue;
    const ground = grounds.reverse().reduce((g, t) => lay(t, g), num(getComputedStyle(document.body).backgroundColor));
    const [x, y] = [lum(lay(num(cs.color), ground)), lum(ground)].sort((p, q) => q - p), ratio = (x + 0.05) / (y + 0.05), px = parseFloat(cs.fontSize);
    if (ratio < (px >= 24 || (px >= 18.6 && +cs.fontWeight >= 700) ? 3 : 4.5) - 0.01) out[(e.className || e.tagName) + ' in ' + (e.parentElement.className || e.parentElement.tagName)] = ratio.toFixed(2) + ' ' + text.slice(0, 20);
  }
  return out; })()`);
// odd lists what breaks the one voice the pages share: a size off the scale
// (a hero figure has its own), capitals set by style, text cut short, a loss
// written with a hyphen, a zero with a sign.
const SCALE = [11, 12, 13, 14, 15, 16, 20, 28, 40];
export const odd = (js) => js(`(() => {
  const out = new Set(), walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n; (n = walk.nextNode());) {
    const text = n.textContent.replace(/\\s+/g, ' ').trim(), e = n.parentElement;
    if (!/[\\p{L}\\p{N}]{2}/u.test(text) || !e || e.closest('svg, script, style, option, [hidden], .hh-value, .edge-value') || !e.getClientRects().length) continue;
    const cs = getComputedStyle(e), size = parseFloat(cs.fontSize) * (e.currentCSSZoom || 1), at = (e.className || e.tagName) + ' «' + text.slice(0, 24) + '»';
    if (!size || cs.visibility === 'hidden') continue; // written for a wider screen
    if (!${JSON.stringify(SCALE)}.includes(size)) out.add(size + 'px ' + at);
    if (cs.textTransform === 'uppercase') out.add('büyük harf ' + at);
    const theirs = e.closest('.news-item, .hn-item, .ptitle'); // a headline is written as its source writes
    if (!theirs && /(^|[\\s(])-\\d/.test(text) && !/UTC|[A-Z]-\\d/.test(text)) out.add('tire ' + at);
    if (!theirs && /(^|[\\s(])[+−]0([.,]0+)?(?![\\d.,:])/.test(text)) out.add('işaretli sıfır ' + at);
    for (let p = e, i = 0; p && i < 2; p = p.parentElement, i++) if (getComputedStyle(p).textOverflow === 'ellipsis' && p.scrollWidth > p.clientWidth + 1 && !p.closest('.cp-label, .home-main, .news-item, .source-row')) out.add('kesik ' + at);
  }
  return [...out]; })()`);

// dealThat waits for the moment from which the wild coin, which the chart has to be on,
// goes one way by enough, and deals in the demo in front so that it makes (or, against the
// market, loses) amount: the lots come from the move, no more than the demo has margin for,
// and the way there never gives back half of what the limit allows. A busy machine is late:
// the move is counted from the worst price of the first LATE seconds, and a trade whose
// target, sent after it, is refused because the price is past it already is closed there.
const LATE = 3;
export async function dealThat(postJSON, view, wins, amount, room) {
  const { account, equity, fees } = await view(), of = fees.leverage?.of, most = equity * (of ? of.AVAX || of.crypto : 10) * 0.95;
  let best = null;
  const now = Date.now() + 2000, at = Array.from({ length: 151 }, (_, i) => wildAt(now + i * 1000));
  for (let from = 0; from < 60; from++) {
    for (const up of [1, -1]) {
      let entry = -Infinity, back = 0;
      for (let t = 0; t <= 90; t++) {
        const to = up * at[from + t];
        if (t <= LATE) entry = Math.max(entry, to);
        const move = to - entry, lots = amount / (move * 0.6);
        back = Math.min(back, move);
        if (t > LATE && move > 0 && lots * at[from] < most && -back * lots < room / 2) { if (!best || from + t < best.end) best = { from, end: from + t, up, lots }; break; }
      }
    }
  }
  if (!best) throw new Error("önümüzdeki dakikada yeterli hareket yok");
  await sleep(Math.max(0, now + best.from * 1000 - Date.now()));
  const long = (best.up > 0) === wins, lots = Number(best.lots.toFixed(2));
  const o = await postJSON("/api/demo/orders", { demo: account.id, symbol: WILD, side: long ? "long" : "short", type: "market", lots });
  if (wins && o.status === 200) {
    const px = o.body.entry + (long ? 1 : -1) * amount / lots;
    const set = await postJSON(`/api/demo/positions/${o.body.id}`, { stop: 0, target: +px.toFixed(2) });
    if (set.status !== 200) await postJSON(`/api/demo/positions/${o.body.id}/close`, {});
  }
  return o;
}

// ownPort moves a suite's debugging port with its server's (E2E_PORT): two runs
// at once would otherwise share a browser, each driving the other's page.
export const ownPort = (port) => port + (Number(new URL(BASE).port) || 18750) - 18750;

// open starts a browser and signs in, in the theme given: chosen there, so the
// account takes it. With theme null the browser has none of its own, as a device
// that never opened the panel.
export async function open({ port = 19291, width = 1440, height = 810, scale = 2, theme = "grafit", online = false } = {}) {
  port = ownPort(port);
  const chrome = spawn(process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", ["--headless=new", "--disable-gpu", "--no-first-run", ...(online ? ["--disable-component-update"] : QUIET), "--accept-lang=tr-TR",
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
    if (m.method === "Runtime.consoleAPICalled" && String(m.params.args[0]?.value).startsWith("BOŞ PARÇA ")) { holes.add(m.params.args[0].value.slice(10, 330)); return; }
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
  await send("Page.addScriptToEvaluateOnNewDocument", { source: WATCH });
  await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
  await js(`(() => { for (const k of ['layout', 'layout-cells']) localStorage.removeItem(k); localStorage.setItem('tz', '180'); localStorage.setItem('steps.off', '1');${theme ? ` localStorage.setItem('terminal-theme', '${theme}'); localStorage.setItem('look.unsent', '1');` : ""} })()`);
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

// closing is the question a close asks (null when it stands not); answer is what
// the reader says to it.
export const closing = (js) => js(`(() => { const d = document.querySelector('.ask-dlg[open]'); return d && {
  title: d.querySelector('h3').textContent, what: d.querySelector('.ask-close span')?.textContent, makes: d.querySelector('.ask-close b')?.textContent }; })()`);
export const answer = (js, yes = true) => js(`document.querySelector('.ask-dlg[open] button[value="${yes ? "ok" : "cancel"}"]')?.click()`);

// Results, printed the way the other suites print them.
export function tally() {
  const results = [];
  const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
  const print = (issues = []) => {
    if (holes.size) check("ekrana boş parça yazılmadı", false, [...holes].slice(0, 4).join(" | "));
    console.log(results.join("\n"));
    const bad = results.filter((r) => r.startsWith("✗")).length;
    console.log(`\n${results.length - bad}/${results.length} geçti`);
    if (issues.length) console.log("SORUN (konsol):\n" + issues.join("\n"));
  };
  return { check, print, results };
}
