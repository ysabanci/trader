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
const OUT = TMP + "/shots-guide";
mkdirSync(OUT, { recursive: true });
const port = ownPort(19266);
const chrome = spawn(CHROME, ["--headless=new", "--disable-gpu", "--no-first-run", ...QUIET, `--remote-debugging-port=${port}`,
  `--user-data-dir=${TMP}/chrome-guide-${Date.now()}`, "--window-size=1440,900", "about:blank"], { stdio: "ignore" });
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

// ── guide ──────────────────────────────────────────────────────────────
const typeText = async (text) => { for (const ch of text) await send("Input.dispatchKeyEvent", { type: "char", text: ch }); await sleep(120); };
const rect = async (sel) => JSON.parse(await js(`JSON.stringify(document.querySelector(${JSON.stringify(sel)})?.getBoundingClientRect() || null)`));
const clickSel = async (sel) => { const r = await rect(sel); if (!r) return false; await click(Math.round(r.left + r.width / 2), Math.round(r.top + r.height / 2)); return true; };

for (const d of ["Runtime", "Page"]) await send(`${d}.enable`);
await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
await js(`(() => { localStorage.setItem('layers.v1','1'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
await sleep(4000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(1200);

// 1. "?" opens it from the chart, as does the button.
await mouse("mouseMoved", 700, 400, "none");
await send("Input.dispatchKeyEvent", { type: "keyDown", key: "?", code: "Slash", modifiers: 8, text: "?", windowsVirtualKeyCode: 191 });
await send("Input.dispatchKeyEvent", { type: "keyUp", key: "?", code: "Slash", modifiers: 8, windowsVirtualKeyCode: 191 });
await sleep(1500);
const open1 = await js(`!document.getElementById('view-guide').hidden && !!document.querySelector('.g-section')`);
check("G1 ? tuşu kılavuzu açtı", open1);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(500);
await js(`document.getElementById('guide-menu-btn').click()`); await sleep(800);
const g = await js(`(() => ({ sections: document.querySelectorAll('.g-section').length, links: document.querySelectorAll('.guide-link').length,
  tools: document.querySelectorAll('.g-tool').length, inds: document.querySelectorAll('.g-ind').length,
  raw: /\\*\\*|\`/.test(document.querySelector('.guide-body').textContent), brokenIcons: [...document.querySelectorAll('.g-ui.icon svg')].filter((s) => !s.querySelector('path')).length }))()`);
const railTools = await js(`import('@/tools.js').then((m) => Object.values(m.TOOLS).filter((d) => !d.generated).length)`);
check("G2 ? düğmesi açtı; 26 bölüm, 26 içindekiler bağlantısı", g.sections === 26 && g.links === 26, JSON.stringify(g));
check("G3 bütün çizim araçları ve göstergeler listede", g.tools === railTools && g.inds === 13, `${g.tools}/${railTools} araç, ${g.inds}/13 gösterge`);
check("G4 sayfada ham ** ya da ` işareti kalmamış, ikonlar dolu", !g.raw && g.brokenIcons === 0, JSON.stringify(g));
await shot("G-desktop");

// 2. Contents: a link takes you to its section.
await clickSel('.guide-link[data-id="alarmlar"]'); await sleep(3000);
const at = await js(`(() => { const s = document.getElementById('kilavuz-alarmlar').getBoundingClientRect(); const m = document.querySelector('.guide-main').getBoundingClientRect(); return Math.round(s.top - m.top); })()`);
check("G5 içindekilerden bölüme gidildi", at >= 0 && at < 120, `${at}px`);
const onLink = await js(`document.querySelector('.guide-link.on')?.dataset.id`);
check("G6 okunan bölüm içindekilerde işaretli", onLink === "alarmlar", onLink);

// 3. Search.
await clickSel(".guide-search");
await typeText("fvg"); await sleep(500);
const s1 = await js(`(() => ({ count: document.querySelector('.guide-count').textContent, sections: [...document.querySelectorAll('.g-section')].filter((x) => !x.hidden).map((x) => x.id), units: [...document.querySelectorAll('.g-unit')].filter((u) => !u.hidden && u.offsetParent).length }))()`);
check("G7 'fvg' araması sonuç verdi, ilgisiz bölümler gizlendi", /sonuç/.test(s1.count) && s1.sections.includes("kilavuz-ict") && !s1.sections.includes("kilavuz-hesap"), JSON.stringify(s1));
await js(`(() => { const i = document.querySelector('.guide-search'); i.value = ''; i.dispatchEvent(new Event('input')); })()`);
await typeText("goreceli guc"); await sleep(500);
const s2 = await js(`[...document.querySelectorAll('.g-ind')].filter((u) => !u.hidden).map((u) => u.querySelector('.g-ui').textContent)`);
check("G8 Türkçe harfsiz arama: 'goreceli guc' RSI'yı buldu", s2.includes("RSI"), JSON.stringify(s2));
await js(`(() => { const i = document.querySelector('.guide-search'); i.value = ''; i.dispatchEvent(new Event('input')); })()`);
await typeText("qqzzxx"); await sleep(500);
const none = await js(`!document.querySelector('.g-none').hidden && [...document.querySelectorAll('.g-section')].every((x) => x.hidden)`);
check("G9 sonuçsuz aramada açıklayıcı mesaj", none);
await send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 });
await send("Input.dispatchKeyEvent", { type: "keyUp", key: "Escape", code: "Escape", windowsVirtualKeyCode: 27 }); await sleep(400);
const back = await js(`document.querySelectorAll('.g-section:not([hidden])').length`);
check("G10 Esc aramayı temizledi", back === 26, `${back}`);

// 4. Every clickable control on the site is explained. Each control is
// mapped to the words the guide uses for it; the rail's buttons are read
// from the page itself.
const text = await js(`document.querySelector('.guide-body').textContent`);
const has = (w) => text.toLocaleLowerCase("tr").includes(w.toLocaleLowerCase("tr"));
const controls = {
  ".sr-btn[data-pane=\"watch\"]": "İzleme listesi", "#cal-pill": "Haber geri sayımı", "#guard-pill": "Prop bekçisi", "#help-btn": "Kılavuz", "#theme-toggle": "Tema", "#account-btn": "Hesap menüsü",
  "#profile-btn": "Profil", "#logout-btn": "Çıkış yap", "#logout-all-btn": "Tüm cihazlardan çık", "#registrations-btn": "Kayıt istekleri",
  "#watch-edit-btn": "Düzenle", "#watch-add-btn": "Sembol ekle", "#tz-select": "Saat dilimi", "#chart-type": "Grafik tipi",
  "#btn-layout": "Çoklu grafik düzeni", "#btn-indicators": "Göstergeler", "#btn-killzone": "Killzone", "#btn-alerts": "Alarm listesi",
  "#btn-magnet": "Mıknatıs", "#btn-hide-draw": "Çizimleri gizle", "#btn-lock-draw": "Çizimleri kilitle", "#btn-log": "Logaritmik ölçek", "#btn-pct": "Yüzde ölçeği", "#chart-fav": "Favorilere ekle", "#chart-recent": "Son bakılanlar",
  "#ticker-favs": "Fiyat şeridi", "#ticker-menu-btn": "Fiyat şeridini gizle", "#dq-oneclick": "Tek tıkla işlem", "#btn-auto": "Otomatik ölçek", "#btn-realtime": "En yeni bara git",
  "#btn-replay": "Geri oynatma", "#btn-journal": "İşlem kaydet", "#btn-screenshot": "Grafiğin resmi", "#btn-focus": "Odak modu", "#btn-clear-draw": "Çizimleri temizle",
  "#news-refresh": "Yenile", "#news-search": "Başlıklarda arar", "#news-only-fav": "Yalnız favoriler",
  "#news-symbol": "Sembol", "#saved-search": "İsimde, notta", 
  "#prop-new": "+ Yeni profil", "#pf-save": "Kaydet",
  "#pw-save": "Şifre değiştir", "#ss-others": "Diğer cihazlardan çık", "#jr-resolve": "İşlemi ileri sar",
  "#jr-side-long": "SAT · AL", "#jr-lot-up": "Lotu ben gireyim",      "#prop-ofday": "O günün açılış bakiyesinin yüzdesi", "#prop-pauses": "yalnız o gün işlem durur", "#prop-mode": "Düşüş türü", "#prop-trail": "Takip başlangıç bakiyesinde dursun",
  "#prop-bestday": "Tutarlılık", "#prop-mindays": "Asgari işlem günü", "#prop-daily": "Günlük zarar limiti", "#prop-max": "Toplam zarar limiti",
  "#prop-target": "Kâr hedefi", "#save-tags": "Etiketler", "#jr-setup": "Setup", "#jr-outcome": "Sonucu elle gir",
  "#bk-excel": "Excel ▾", "#bk-import-settings": "Ayarlar sayfasını da al",
};
const missing = [];
for (const [sel, words] of Object.entries(controls)) {
  const exists = await js(`!!document.querySelector(${JSON.stringify(sel)})`);
  if (!exists) { missing.push(`${sel} sayfada yok`); continue; }
  if (!has(words)) missing.push(`${sel} → "${words}"`);
}
for (const tab of await js(`[...document.querySelectorAll('.tab')].map((t) => (t.querySelector('.tab-label')?.textContent || t.textContent).trim())`)) if (!has(tab)) missing.push(`sekme ${tab}`);
for (const opt of await js(`[...document.querySelectorAll('#chart-type option')].map((o) => o.textContent.trim())`)) if (!has(opt)) missing.push(`grafik tipi ${opt}`);
for (const t of await js(`[...document.querySelectorAll('.rail-btn')].map((b) => (b.title || b.getAttribute('aria-label') || '').replace(/\\s*\\(.*\\)\\s*$/, '').trim()).filter(Boolean)`)) if (!has(t)) missing.push(`ray: ${t}`);
for (const l of ["Tek grafik", "2 · yan yana", "2 · alt alta", "3 · bir büyük, iki küçük", "4 · 2 × 2", "İmleç eşitle", "Zaman eşitle"]) if (!has(l)) missing.push(`düzen: ${l}`);
for (const l of ["Alarm kur…", "Ayarlar…", "Metni düzenle", "Kopyala", "Çoğalt", "Öne getir", "Arkaya gönder", "Kilitle", "Gizle", "Sil"]) if (!has(l)) missing.push(`sağ tık: ${l}`);
for (const l of ["Firma", "Program", "Aşama", "Boyut", "Güncel bakiye", "Demo başlat", "Gerçek hesabımı izle", "Takibi başlat", "Bu kurallarla demo başlat", "Listede yok, kuralları ben gireceğim", "Bu hesapta daha önce işlem yaptım", "Hesabı değiştir", "Kuralları düzenle", "Faz 2'ye geçtim", "Hesabı kaldır", "Prop hesabım yok"]) if (!has(l)) missing.push(`prop: ${l}`);
for (const l of ["Keserse", "Üstüne çıkarsa", "Altına inerse", "Bölgeye girerse", "Bölgeden çıkarsa", "Bir kez", "Her seferinde", "Süresiz", "Deneme bildirimi"]) if (!has(l)) missing.push(`alarm: ${l}`);
check("G11 sitedeki her tıklanabilir öğe kılavuzda anlatılıyor", missing.length === 0, missing.join(" | "));

// 5. Leaves cleanly: back to the chart, chart still works.
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
const chartOk = await js(`!document.getElementById('view-chart').hidden && document.getElementById('view-guide').hidden`);
check("G12 sekmeye tıklayınca kılavuzdan çıkıldı", chartOk);

// 6. Phone width.
await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(800);
// On a phone the top bar scrolls sideways and "?" sits past its right edge,
// as theme and account do: it is brought into view first, as a thumb would.
await js(`document.getElementById('help-btn').scrollIntoView({ inline: 'end', block: 'nearest' })`); await sleep(300);
await js(`document.getElementById('guide-menu-btn').click()`); await sleep(1000);
const ph = await js(`(() => { const r = document.querySelector('.guide-body').getBoundingClientRect(); return { open: !document.getElementById('view-guide').hidden, sw: document.documentElement.scrollWidth, w: innerWidth, toc: getComputedStyle(document.querySelector('.guide-toc')).flexDirection, bodyW: Math.round(r.width), left: Math.round(r.left) }; })()`);
check("G13 telefonda kılavuz açıldı, yatay taşma yok, içindekiler yatay şerit", ph.open && ph.sw <= ph.w + 1 && ph.toc === "row" && ph.left >= 0 && ph.bodyW <= ph.w, JSON.stringify(ph));
await shot("G-phone");
await send("Emulation.clearDeviceMetricsOverride");
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(300);

console.log(results.join("\n"));
console.log(issues.length ? "SORUNLAR:\n" + issues.join("\n") : "konsol temiz");
ws.close(); chrome.kill();
process.exit(0);
