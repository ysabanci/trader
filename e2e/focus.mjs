// End-to-end check of focus mode and the narrow-window layout, at the size of
// the user's laptop window (926×857).
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ theme: "grafit", port: 19294, width: 926, height: 857, scale: 2 });
const box = (sel) => b.js(`(() => { const e = document.querySelector('${sel}'); if (!e) return null; const r = e.getBoundingClientRect(); const cs = getComputedStyle(e);
  return { x: Math.round(r.x), y: Math.round(r.y), w: Math.round(r.width), h: Math.round(r.height), shown: cs.display !== 'none' && !e.hidden }; })()`);
const key = (k, code, vk, modifiers = 0) => b.send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: k, code, windowsVirtualKeyCode: vk, modifiers });
const C = (body) => b.js(`${b.MOD("chart.js")}.then(async (C) => { const S = C.chartState(); ${body} })`);

await b.js(`document.querySelector('.tab[data-view="chartgo"]').click()`);
await sleep(800);
await b.load("binance:BTCUSDT", "15m", 3000);

const top = await box(".topbar");
const tabs = await b.js(`[...document.querySelectorAll('.topbar .tab')].map((t) => Math.round(t.getBoundingClientRect().height))`);
const acc = await box("#account-btn");
check("F1 üst çubuk tek satır, sağ uç taşmıyor", top.h === 44 && Math.max(...tabs) <= 40 && acc.x + acc.w <= 926, JSON.stringify({ top, tabs, acc }));
check("F2 seans tablosu en küçük okunur boyutta (11 px)", await b.js(`getComputedStyle(document.querySelector('.kl-table')).fontSize === '11px'`));
const tbar = await box(".chart-toolbar");
const reach = await b.js(`['#btn-focus', '#btn-journal', '#btn-screenshot', '#btn-replay', '#btn-alerts'].map((s) => { const r = document.querySelector(s).getBoundingClientRect(); return [s, Math.round(r.right)]; })`);
check("F2b dar pencerede araç çubuğunun her düğmesi görünür (odak dahil)", reach.every(([, r]) => r <= tbar.x + tbar.w) && (await b.js(`document.querySelector('.chart-toolbar').scrollWidth <= document.querySelector('.chart-toolbar').clientWidth`)), JSON.stringify({ tbar, reach }));
const before = await box("#chart-stage");

await b.js(`document.getElementById('btn-focus').click()`); await sleep(400);
let st = await box("#chart-stage");
const hidden = await b.js(`['.topbar', '.chart-status'].map((s) => getComputedStyle(document.querySelector(s)).display)`);
check("F3 odak: üst çubuk ve alt çubuk çekilir, grafik büyür", hidden.every((d) => d === "none") && st.h >= before.h + 70 && (await b.js(`document.body.classList.contains('chart-focus')`)),
  `${before.h} → ${st.h} ${JSON.stringify(hidden)}`);
check("F4 araç çubuğu ve çizim rayı kalır, düğme basılı", (await box(".chart-toolbar")).shown && (await box(".draw-rail")).shown && (await b.js(`document.getElementById('btn-focus').getAttribute('aria-pressed')`)) === "true");
await key("Escape", "Escape", 27); await sleep(400);
st = await box("#chart-stage");
check("F5 Esc ile çıkılır, grafik eski boyunda", !(await b.js(`document.body.classList.contains('chart-focus')`)) && Math.abs(st.h - before.h) <= 1, `${st.h} vs ${before.h}`);

await key("F", "KeyF", 70, 8); await sleep(400);
const viaKey = await b.js(`document.body.classList.contains('chart-focus')`);
const fibOn = await b.js(`!!document.querySelector('.rail-btn.on')`);
check("F6 ⇧F odağı açar, Fib aracını seçmez", viaKey && !fibOn, JSON.stringify({ viaKey, fibOn }));
await key("F", "KeyF", 70, 8); await sleep(300);
check("F7 ⇧F yeniden: kapanır", !(await b.js(`document.body.classList.contains('chart-focus')`)));
await key("f", "KeyF", 70, 0); await sleep(200);
check("F8 düz F hâlâ Fib düzeltme", await b.js(`!!document.querySelector('.rail-btn.on')`));
await key("Escape", "Escape", 27); await sleep(200);

await key("F", "KeyF", 70, 8); await sleep(300);
await b.js(`document.querySelector('.tab[data-view="news"]').click()`); await sleep(500);
check("F9 başka sayfaya geçince odak kapanır, üst çubuk döner", !(await b.js(`document.body.classList.contains('chart-focus')`)) && (await box(".topbar")).shown);
await b.js(`document.querySelector('.tab[data-view="chartgo"]').click()`); await sleep(800);

await C(`S.chart.timeScale().scrollToPosition(90, false); return 1;`); await sleep(300);
const rt = await box("#btn-realtime");
check("F10 sağda grafiğin üçte birinden çok boşluk: » belirir", rt.shown, JSON.stringify(rt));
await b.js(`document.getElementById('btn-realtime').click()`); await sleep(600);
const pos = await C(`return S.chart.timeScale().scrollPosition();`);
// The gap a fresh view leaves in a pane this wide: 30 bars from 855 px up.
const gap = await C(`return C.freshView().right;`);
check("F11 » boşluğu normal sağ boşluğa indirir ve gizlenir", Math.abs(pos - gap) < 1 && gap >= 20 && !(await box("#btn-realtime")).shown, `pos ${pos} gap ${gap}`);
await C(`S.chart.timeScale().scrollToPosition(8, false); return 1;`); await sleep(300);
check("F12 küçük sağ boşlukta » görünmez", !(await box("#btn-realtime")).shown);

// Readability floor (style.css --fs-11): nothing read is under 11px. Glyphs
// (▾ ✕ ● and a ticker's letter) may be.
const SMALL = `(() => { const bad = new Set(); const glyph = /^[\\s▾▸▴▿✕×●○◆★☆↵↑↓←→·…–—+\\-]*$/u;
  for (const e of document.querySelectorAll('body *')) {
    if (e.closest('.tk-badge, script, style')) continue;
    const own = [...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('').trim();
    if (!own || glyph.test(own) || !e.getClientRects().length) continue;
    const cs = getComputedStyle(e); const fs = parseFloat(cs.fontSize);
    if (cs.visibility === 'hidden' || fs === 0) continue;
    if (fs < 11) bad.add((e.className?.baseVal ?? e.className) + ' "' + own.slice(0, 16) + '" ' + fs);
  } return [...bad].slice(0, 10); })()`;
const small = {};
for (const view of ["chart", "book", "home", "news"]) {
  await b.js(`document.querySelector('.tab[data-view="${view}"]').click()`); await sleep(1500);
  const found = await b.js(SMALL);
  if (found.length) small[view] = found;
}
check("F13 Grafik, Journal, Pano ve Haberler'de 11 px altı yazı yok", !Object.keys(small).length, JSON.stringify(small));

// Secondary text keeps 4.5:1 (WCAG AA) on every ground in every theme; the
// TradingView theme's chrome has its own tokens.
const contrast = await b.js(`(${b.MOD("themes.js")}).then(({ THEMES }) => { const lum = (h) => { const c = [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((v) => v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
  const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  const root = document.documentElement, was = root.getAttribute('data-theme'), out = [];
  for (const [theme, sel] of [...THEMES.map((t) => [t.id, 'html']), ['tradingview', '.topbar']]) {
    root.setAttribute('data-theme', theme);
    const cs = getComputedStyle(document.querySelector(sel)), v = (k) => cs.getPropertyValue(k).trim();
    // The chrome's ground is its own surface; --bg there is the page's.
    for (const ground of sel === 'html' ? ['--bg', '--surface-1', '--surface-2'] : ['--surface-1', '--surface-2']) out.push([theme + ' ' + sel + ' ' + ground, +ratio(v('--text-muted'), v(ground)).toFixed(2)]);
  }
  const grounds = new Set(THEMES.map((t) => { root.setAttribute('data-theme', t.id); return ['--bg', '--text', '--up'].map((k) => getComputedStyle(root).getPropertyValue(k).trim()).join(); }));
  if (was === null) root.removeAttribute('data-theme'); else root.setAttribute('data-theme', was);
  return { out, themes: THEMES.length, looks: grounds.size }; })`);
check("F14 her tema kendi renklerini takar; ikincil metin her zeminde ≥ 4.5:1", contrast.looks === contrast.themes && contrast.out.every(([, r]) => r >= 4.5), JSON.stringify({ ...contrast, out: contrast.out.filter(([, r]) => r < 4.5) }));

print(b.issues);
b.close();
process.exit(0);
