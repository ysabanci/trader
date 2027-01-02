// End-to-end check of step 1b (alerts) with real input and a live trigger.
import { spawn } from "node:child_process";
import { writeFileSync, mkdirSync } from "node:fs";
import { ownPort, QUIET } from "./lib.mjs";
// Settings come from e2e/run.sh, which starts a fresh server for the suites.
const E2E_EMAIL = process.env.E2E_EMAIL || "e2e@example.com";
const E2E_PASSWORD = process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417";


const CHROME = process.env.E2E_CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const BASE = process.env.E2E_BASE || "http://127.0.0.1:18750";
const TMP = process.env.E2E_TMP || "/tmp/trader-e2e";
const OUT = TMP + "/shots-1b";
mkdirSync(OUT, { recursive: true });
const port = ownPort(19251);
const chrome = spawn(CHROME, ["--headless=new", "--disable-gpu", "--no-first-run", ...QUIET, `--remote-debugging-port=${port}`,
  `--user-data-dir=${TMP}/chrome-1b-${Date.now()}`, "--window-size=1440,900", "about:blank"], { stdio: "ignore" });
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
  if (m.method === "Runtime.consoleAPICalled" && (m.params.type === "error" || m.params.type === "warning")) issues.push(m.params.type + ": " + JSON.stringify(m.params.args.map((a) => a.value ?? a.description)).slice(0, 300));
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
const mouse = async (type, x, y, button = "left") =>
  send("Input.dispatchMouseEvent", { type, x, y, button, clickCount: 1, buttons: type === "mouseReleased" ? 0 : (button === "left" ? 1 : 2) });
const click = async (x, y, button = "left") => { await mouse("mouseMoved", x, y, "none"); await mouse("mousePressed", x, y, button); await mouse("mouseReleased", x, y, button); await sleep(200); };
const drag = async (x0, y0, x1, y1) => {
  await mouse("mouseMoved", x0, y0, "none"); await mouse("mousePressed", x0, y0);
  for (let i = 1; i <= 6; i++) await send("Input.dispatchMouseEvent", { type: "mouseMoved", x: x0 + (x1 - x0) * i / 6, y: y0 + (y1 - y0) * i / 6, button: "left", buttons: 1 });
  await mouse("mouseReleased", x1, y1); await sleep(400);
};
const key = async (k, code, { alt = false, meta = false } = {}) => {
  const modifiers = (alt ? 1 : 0) | (meta ? 4 : 0);
  await send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: k, code, modifiers });
  await send("Input.dispatchKeyEvent", { type: "keyUp", key: k, code, modifiers });
  await sleep(300);
};
const results = [];
const check = (name, ok, detail = "") => { results.push(`${ok ? "✓" : "✗"} ${name}${detail ? " — " + detail : ""}`); console.error(`· ${ok ? "ok" : "FAIL"} ${name}`); };
const L = `import('@/chart.js').then((m) => m.chartState().layer)`;
const layer = (body) => js(`${L}.then(async (L) => { ${body} })`);
const apiGet = (p) => js(`fetch('${p}').then(r => r.json())`);
const alerts = async () => (await apiGet("/api/alerts")).alerts;

for (const d of ["Runtime", "Page"]) await send(`${d}.enable`);
await send("Page.navigate", { url: BASE + "/login" }); await sleep(1500);
await js(`(() => { localStorage.setItem('layers.v1','1'); document.getElementById('login-email').value='${E2E_EMAIL}'; document.getElementById('login-password').value='${E2E_PASSWORD}'; document.getElementById('login-submit').click(); })()`);
await sleep(4000);
await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(800);
await js(`import('@/chart.js').then((m) => m.loadSymbol('binance:BTCUSDT', '1m'))`); await sleep(4500);
await layer(`if (L.items.length) await L.clearAll();`);
for (const a of await alerts()) await js(`fetch('/api/alerts?id=${a.id}', { method: 'DELETE' })`);

const box = JSON.parse(await js(`JSON.stringify(document.getElementById('chart-stage').getBoundingClientRect())`));
const X = (f) => Math.round(box.left + (box.width - 90) * f);
const Y = (f) => Math.round(box.top + box.height * f);

// 1. Horizontal line with H, then right-click → "Alarm kur…" → set.
await key("h", "KeyH");
await click(X(0.5), Y(0.3));
const lineId = await layer(`return L.items[0]?.id`);
const lp = JSON.parse(await layer(`return JSON.stringify(L.toXY(L.items[0].points[0]))`));
await click(box.left + X(0.3) - box.left, box.top + lp.y, "right");
const ctxItems = await js(`JSON.stringify([...document.querySelectorAll('.draw-ctx button')].map(b => b.textContent))`);
check("yatay çizgiye sağ tık menüsünde 'Alarm kur…' var", /Alarm kur/.test(ctxItems || ""), ctxItems);
await js(`[...document.querySelectorAll('.draw-ctx button')].find(b => /Alarm kur/.test(b.textContent)).click()`); await sleep(500);
await shot("01-alarm-penceresi");
const condOpts = await js(`[...document.querySelectorAll('#alert-pop .alert-cond option')].map(o => o.value + (o.selected ? '*' : '')).join(',')`);
check("koşul TradingView'deki gibi: Kesişme varsayılan, yukarı/aşağı listede", condOpts === "cross*,up,down", condOpts);
await js(`document.querySelector('#alert-pop .alert-note').value = 'kırılım bekle'`);
await js(`[...document.querySelectorAll('#alert-pop button')].find(b => b.textContent === 'Kur').click()`); await sleep(800);
let list = await alerts();
const linePrice = await layer(`return L.items[0].points[0].price`);
const la = list.find((a) => a.drawingId === lineId);
check("çizime alarm kuruldu (fiyat çizgiden, not, koşul)", !!la && la.kind === "price" && Math.abs(la.price - linePrice) < 1e-6 && la.cond === "cross" && la.note === "kırılım bekle",
  la ? `${la.kind} ${la.price} ${la.cond}` : "yok");

// 2. Dragging the line moves its alert.
await drag(X(0.3), box.top + lp.y, X(0.3), box.top + lp.y + 60);
const newLinePrice = await layer(`return L.items[0].points[0].price`);
list = await alerts();
const moved = list.find((a) => a.drawingId === lineId);
check("çizgi sürüklenince alarm da taşındı", Math.abs(moved.price - newLinePrice) < 1e-6 && Math.abs(moved.price - linePrice) > 1e-6,
  `${linePrice.toFixed(2)} → ${moved.price.toFixed(2)}`);

// 3. Empty-area right click offers an alert at that price; ⌥A opens the dialog.
await click(X(0.7), Y(0.6), "right");
const priceMenu = await js(`[...document.querySelectorAll('.draw-ctx button')].map(b => b.textContent).join('|')`);
check("boş alana sağ tık: 'Alarm kur · fiyat'", /Alarm kur ·/.test(priceMenu || ""), priceMenu);
await key("Escape", "Escape");
await js(`document.querySelectorAll('.draw-ctx').forEach(m => m.remove())`);
await mouse("mouseMoved", X(0.6), Y(0.5), "none"); await sleep(200);
await key("å", "KeyA", { alt: true });
const dlgPrice = await js(`document.querySelector('#alert-pop .alert-price')?.value`);
check("⌥A imleçteki fiyatla alarm penceresi açtı", !!dlgPrice && Number(dlgPrice) > 0, dlgPrice);
const form0 = await js(`({ label: document.querySelector('#alert-pop .alert-form > span')?.textContent, adv: document.querySelector('#alert-pop .alert-adv')?.open,
  sum: document.querySelector('#alert-pop .alert-sum')?.textContent || '', hint: document.querySelector('#alert-pop .alert-hint')?.textContent || '' })`);
check("form: 'Fiyat', şu andan uzaklık, koşul Gelişmiş'te kapalı, Kur'un üstünde tek cümle",
  form0.label === "Fiyat" && form0.adv === false && /^şu andan [▲▼] \d/.test(form0.hint) &&
  /^BTCUSDT \S+ (üstüne çıkarsa|altına inerse) · bir kez · süresiz · yalnız bu sayfa$/.test(form0.sum), JSON.stringify(form0));
await key("Escape", "Escape");

// 3b. An alert on the chart, as on TradingView: its label dragged to a new
// price, clicked open to edit, its own menu on a right click, its ✕ with an
// undo. The price scale follows the live price, so every position is read
// again just before it is used.
const yOf = (p) => js(`import('@/chart.js').then((m) => m.chartState().main.priceToCoordinate(${p}))`);
const priceAt = (yl) => js(`import('@/chart.js').then((m) => m.chartState().main.coordinateToPrice(${yl}))`);
const alertHere = (xl, yl) => js(`import('@/alerts.js').then((m) => m.alertAt(${xl}, ${yl})?.id ?? null)`);
// labelAt finds the label on the line at y: its ✕ is the part whose tip
// says so, right by the axis; the part left of it opens the alert.
const labelAt = (yl) => js(`import('@/alerts.js').then((m) => {
  const w = document.getElementById('chart-stage').clientWidth;
  let rm = null;
  for (let x = w - 1; x > w / 2; x -= 2) {
    const t = m.alertTipAt(x, ${yl});
    if (t === 'Alarmı sil') rm = x;
    else if (rm !== null) return { rm, edit: x - 8, tip: m.alertTipAt(x - 8, ${yl}) };
  }
  return { rm };
})`);
const pA = await priceAt(Math.round(box.height * 0.55));
const made = await js(`fetch('/api/alerts', { method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ symbol: 'binance:BTCUSDT', kind: 'price', price: ${pA}, cond: 'cross' }) }).then((r) => r.json())`);
await js(`import('@/alerts.js').then((m) => m.refresh())`); await sleep(500);
let yA = await yOf(made.price);
let lab = await labelAt(yA);
check("fiyat alarmı grafikte: çizgi, etiket ve ✕, ipucunda koşul", !!lab.rm && / (üstüne çıkarsa|altına inerse|seviyesini keserse)/.test(lab.tip || "") && /sürükle: taşı/.test(lab.tip || "") &&
  (await alertHere(Math.round(box.width * 0.3), yA)) === made.id, JSON.stringify(lab));
await shot("01b-grafikte-alarm");

yA = await yOf(made.price);
await drag(box.left + lab.edit, box.top + yA, box.left + lab.edit, box.top + yA + 50);
const want = await priceAt(yA + 50), px = Math.abs((await priceAt(yA + 51)) - want);
let mv = (await alerts()).find((a) => a.id === made.id);
check("etiket sürüklenince alarm yeni fiyata taşındı", !!mv && Math.abs(mv.price - want) <= px * 4 && Math.abs(mv.price - made.price) > px * 20,
  mv ? `${made.price.toFixed(2)} → ${mv.price.toFixed(2)} (beklenen ~${want.toFixed(2)})` : "yok");

yA = await yOf(mv.price);
lab = await labelAt(yA);
await click(box.left + lab.edit, box.top + yA); await sleep(400);
const dlg = await js(`(() => { const p = document.getElementById('alert-pop');
  return p && !p.hidden ? { head: p.querySelector('.pop-head span')?.textContent, price: p.querySelector('.alert-price')?.value,
    btns: [...p.querySelectorAll('.alert-foot button')].map((b) => b.textContent).join('|') } : null; })()`);
check("etikete tık: düzenleme penceresi o alarmla açıldı", !!dlg && /Alarmı düzenle/.test(dlg.head) && Math.abs(Number(dlg.price) - mv.price) < mv.price * 1e-7 && dlg.btns === "Sil|Durdur|Kaydet",
  JSON.stringify(dlg));
await js(`(() => { const s = document.querySelector('#alert-pop .alert-cond'); s.value = 'up'; s.dispatchEvent(new Event('change'));
  document.querySelector('#alert-pop .alert-note').value = 'düzenlendi';
  [...document.querySelectorAll('#alert-pop button')].find((b) => b.textContent === 'Kaydet').click(); })()`); await sleep(900);
mv = (await alerts()).find((a) => a.id === made.id);
check("Kaydet: koşul ve not değişti, alarm kurulu", !!mv && mv.cond === "up" && mv.note === "düzenlendi" && mv.active, mv ? `${mv.cond} ${mv.note}` : "yok");

yA = await yOf(mv.price);
await click(X(0.4), box.top + yA, "right");
const amenu = await js(`[...document.querySelectorAll('.draw-ctx button')].map((b) => b.textContent).join('|')`);
check("alarm çizgisine sağ tık: Alarmı düzenle / Durdur / Sil", amenu === "Alarmı düzenle…|Durdur|Sil", amenu);
await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => b.textContent === 'Durdur')?.click()`); await sleep(900);
mv = (await alerts()).find((a) => a.id === made.id);
yA = await yOf(mv.price);
check("Durdur: alarm durdu ve grafikten kalktı", !mv.active && (await alertHere(Math.round(box.width * 0.4), yA)) === null, `active=${mv.active}`);

await js(`fetch('/api/alerts?id=${made.id}', { method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ active: true }) })
  .then(() => import('@/alerts.js')).then((m) => m.refresh())`); await sleep(500);
yA = await yOf(mv.price);
lab = await labelAt(yA);
await click(box.left + lab.rm, box.top + yA); await sleep(300);
const goneNow = (await alertHere(Math.round(box.width * 0.4), yA)) === null;
const undo = await js(`(() => { const b = document.querySelector('#toast.toast-undo button'); b?.click(); return !!b; })()`); await sleep(400);
yA = await yOf(mv.price);
const back = (await alertHere(Math.round(box.width * 0.4), yA)) === made.id;
check("✕: alarm hemen kalktı, Geri al geri getirdi", goneNow && undo && back, JSON.stringify({ goneNow, undo, back }));
lab = await labelAt(yA);
await click(box.left + lab.rm, box.top + yA);
await sleep(5800);
check("✕ ve 5 sn: alarm sunucudan da silindi", !(await alerts()).some((a) => a.id === made.id));

// 4. Live trigger: price alerts a hair above and below BTC's price. An alert
// fires on a cross from the last price the server saw, so the pair is set the
// moment a quote reaches the page — the price the server has just seen too —
// and the next quote, moved off it either way, crosses one of them. Set around
// the chart's last close, the pair could be a poll behind the server: at a
// turn the price had already left it and, on synthetic prices, did not come
// back within the 90 s. A pair still untouched after 15 s is set again.
const loose = (list) => list.filter((a) => a.kind === "price" && !a.drawingId);
await js(`window.__alertToasts = []; new MutationObserver(() => { const t = document.getElementById('toast'); if (t && !t.hidden) window.__alertToasts.push(t.textContent); }).observe(document.getElementById('toast'), { attributes: true, childList: true, characterData: true, subtree: true })`);
let spent = null;
let live = 0;
for (let round = 0; round < 6 && !spent; round++) {
  for (const a of loose(await alerts())) await js(`fetch("/api/alerts?id=${a.id}", { method: "DELETE" })`);
  live = await js(`import('@/core.js').then(async (c) => {
    const was = c.quotes.get('binance:BTCUSDT')?.price;
    const post = (p) => fetch('/api/alerts', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ symbol: 'binance:BTCUSDT', kind: 'price', price: p, cond: 'cross' }) });
    for (let i = 0; i < 100; i++) {
      await new Promise((r) => setTimeout(r, 50));
      const q = c.quotes.get('binance:BTCUSDT');
      if (q && q.price > 0 && q.price !== was) {
        await Promise.all([post(q.price + 0.01), post(q.price - 0.01)]);
        return q.price;
      }
    }
    return 0;
  })`);
  for (let i = 0; i < 15 && !spent; i++) {
    await sleep(1000);
    spent = loose(await alerts()).find((a) => a.fired === 1) || null;
  }
}
await sleep(500);
// The drawn line's alert (note "kırılım bekle") may fire meanwhile too.
const fired = ((await js(`window.__alertToasts.join('\\n')`)) || "").split("\n")
  .find((t) => /🔔 BTC /.test(t) && !/kırılım bekle/.test(t));
check("canlı fiyat alarmı tetiklendi, sayfaya düştü ve kapandı", !!fired && !!spent && !spent.active,
  spent ? `"${fired}" · ${spent.price}` : `90 sn içinde tetiklenmedi (son fiyat ${live})`);
// The level on the other side, crossed or not since: out of the way.
for (const a of loose(await alerts()).filter((a) => a.id !== spent?.id)) {
  await js(`fetch("/api/alerts?id=${a.id}", { method: "DELETE" })`);
}
await sleep(500);
await shot("02-tetiklendi");

// 5. Bell list, the sweep switch and the test message.
await js(`document.getElementById('btn-alerts').click()`); await sleep(700);
const rows = await js(`document.querySelectorAll('#sp-alerts .alert-row').length`);
const badge = await js(`document.getElementById('btn-alerts').dataset.count`);
// The spent alert and the line's, which the moving price may have set off.
const armed = (await alerts()).filter((a) => a.active).length;
check("zil listesi açıldı, rozet aktif alarm sayısını gösteriyor", rows === 2 && (badge || "0") === String(armed),
  `${rows} satır, rozet ${badge}, etkin ${armed}`);
// The armed ones first, the rest folded under Geçmiş; each says its state in
// words and how far its level is from the price. None is armed once the line's rang.
const view = await js(`(() => { const p = document.querySelector('#sp-alerts .alert-past'); return {
  heads: [...document.querySelectorAll('#sp-alerts .alert-group-head')].map((h) => h.textContent),
  pastOpen: p ? p.open : null,
  metas: [...document.querySelectorAll('#sp-alerts .alert-meta')].map((m) => m.textContent),
  dists: [...document.querySelectorAll('#sp-alerts .alert-dist')].map((d) => d.textContent) }; })()`);
check("liste: Aktif üstte, Geçmiş kapalı ve durumu yazılı, fiyata uzaklık ▲/▼ %",
  /^Aktif \(\d+\)$/.test(view.heads[0] || "") && view.pastOpen !== true && view.metas.length === 2 &&
  (view.heads[0].endsWith("(0)") ? /^çaldı · / : /^bir kez/).test(view.metas[0]) && /^çaldı · /.test(view.metas[1]) && view.dists.some((d) => /^[▲▼] \d+\.\d+%$/.test(d)), JSON.stringify(view));
// From the list, + Fiyat alarmı opens the form atop the list, not over it.
await js(`document.querySelector('#sp-alerts .alert-add').click()`); await sleep(300);
const inl = await js(`({ inline: !!document.querySelector('#sp-alerts .alert-inline .alert-price'), pop: !!document.getElementById('alert-pop') && !document.getElementById('alert-pop').hidden,
  first: document.querySelector('#sp-alerts .alert-body')?.firstElementChild?.className })`);
check("+ Fiyat alarmı formu listenin üstünde açıyor, açılır pencere değil", inl.inline && !inl.pop && inl.first === "alert-inline", JSON.stringify(inl));
await js(`document.querySelector('#sp-alerts .alert-inline .pop-head button').click()`); await sleep(300);
const tab = (t) => js(`document.querySelector('#sp-alerts [data-alert-tab="${t}"]').click()`).then(() => sleep(400));
await tab("auto");
check("sekme hatırlanıyor (Otomatik)", await js(`localStorage.getItem('alerts.tab') === 'auto' && document.querySelector('#sp-alerts .alert-tab.on')?.textContent === 'Otomatik'`));
await js(`document.querySelector('#sp-alerts .alert-sweep input').click()`); await sleep(800);
list = await alerts();
check("süpürme alarmı anahtarı alarm kurdu", list.some((a) => a.kind === "sweep" && a.active));
await shot("03-alarm-listesi");
// A tap on a section's "?" says what its short names mean; a level's
// switch says it under the name.
await js(`[...document.querySelectorAll('#sp-alerts .alert-q')][1].click()`); await sleep(300);
const help = await js(`({ help: document.querySelector('#sp-alerts .alert-help')?.textContent || '', sub: document.querySelector('#sp-alerts [data-level="pdh"] small')?.textContent || '' })`);
check("Otomatik: ? açıklamayı açıyor, PDH düğmesinin altında 'dünün yükseği'", /PDH \/ PDL: dünün yükseği/.test(help.help) && /^dünün yükseği/.test(help.sub), JSON.stringify(help));
// The e2e server has no bot: the foot says so instead of offering a link.
await tab("notify");
const tgFoot = await js(`document.querySelector('#sp-alerts .alert-foot')?.textContent || ''`);
check("Telegram kurulu değilken alt satır bunu söylüyor, bağla düğmesi yok",
  /Telegram bu sunucuda kurulu değil/.test(tgFoot) && !/Telegram'ı bağla/.test(tgFoot), tgFoot);
const link = await js(`fetch('/api/telegram/link').then(r => r.json())`);
check("bağlantı durumu: bot yok, yönetici, bağlı değil", link && link.available === false && link.admin === true && link.linked === false, JSON.stringify(link));
await js(`window.__alertToasts = []`);
await js(`[...document.querySelectorAll('#sp-alerts button')].find(b => b.textContent === 'Deneme bildirimi').click()`); await sleep(1500);
const testToast = await js(`window.__alertToasts.join(' | ')`);
check("deneme bildirimi sayfaya geldi", /Deneme bildirimi geldi/.test(testToast || ""), testToast);
await tab("list");

// 6. Marker painted, then deleting the drawing deletes its alert.
const painted = await js(`import('@/chart.js').then(m => { const s = m.chartState(); return true; })`);
await layer(`L.selected = '${lineId}'`);
await js(`document.body.click()`);
await key("Delete", "Delete");
await sleep(600);
list = await alerts();
check("çizim silinince alarmı da silindi", !list.some((a) => a.drawingId === lineId), `${list.length} alarm kaldı`);

// 7. A close alert: the dialog's trigger picks a timeframe whose candle has
// to close beyond the level; the list says so, and an unknown one is refused.
await mouse("mouseMoved", X(0.6), Y(0.45), "none"); await sleep(200);
await key("å", "KeyA", { alt: true }); await sleep(300);
const closeOpts = await js(`[...document.querySelectorAll('#alert-pop .alert-close option')].map(o => o.value).join(',')`);
await js(`(() => { const s = document.querySelector('#alert-pop .alert-close'); s.value = '15m'; s.dispatchEvent(new Event('change')); })()`);
await js(`[...document.querySelectorAll('#alert-pop button')].find(b => b.textContent === 'Kur').click()`); await sleep(800);
list = await alerts();
const ca = list.find((a) => a.close === "15m");
await sleep(300);
const closeRow = await js(`[...document.querySelectorAll('#sp-alerts .alert-meta, #sp-alerts .alert-main')].map(n => n.textContent).join(' | ')`);
check("Tetik: 15 dk mum kapanışı alarmı kuruldu ve listede yazıyor", closeOpts === ",1m,5m,15m,30m,1h,4h,1d" && !!ca && ca.active && /15 dk kapanışta/.test(closeRow || ""),
  `${closeOpts} · ${ca ? ca.close : "yok"} · ${(closeRow || "").slice(0, 160)}`);
const badClose = await js(`fetch('/api/alerts', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ symbol: 'binance:BTCUSDT', kind: 'price', price: 1, cond: 'up', close: '2h' }) }).then(r => r.status)`);
check("bilinmeyen kapanış periyodu reddedildi", badClose === 400, String(badClose));
if (ca) await js(`fetch('/api/alerts?id=${ca.id}', { method: 'DELETE' })`);

// 8. Level alerts: one click on a level's switch sets an alert that follows
// it; a second click removes it. The levels themselves come from BTC's real
// candles.
const lv = await apiGet("/api/alerts/levels?symbol=binance:BTCUSDT");
const kinds = (lv?.levels || []).map((l) => l.kind);
check("seviyeler okundu (PDH, PDL, gece yarısı açılışı)", ["pdh", "pdl", "dopen"].every((k) => kinds.includes(k)), kinds.join(","));
await tab("auto");
await sleep(500);
await js(`document.querySelector('#sp-alerts [data-level="pdh"]')?.click()`); await sleep(900);
list = await alerts();
const pdh = list.find((a) => a.kind === "level" && a.level === "pdh");
const lit = await js(`document.querySelector('#sp-alerts [data-level="pdh"]')?.classList.contains('on')`);
check("PDH düğmesi seviye alarmı kurdu (dokununca, her yeni seviyede)", !!pdh && pdh.cond === "cross" && pdh.mode === "every" && pdh.active && lit === true,
  pdh ? `${pdh.cond} ${pdh.mode} yanık=${lit}` : "yok");
await js(`document.querySelector('#sp-alerts [data-level="pdh"]')?.click()`); await sleep(900);
list = await alerts();
check("yanan düğmeye ikinci tık alarmı kaldırdı", !list.some((a) => a.kind === "level"), `${list.filter((a) => a.kind === "level").length} seviye alarmı`);

// 9. ICT alerts: the administrator who never chose sees the old BTC 1h/4h
// reading folded to one line; a click on a frame is saved at once.
const ict0 = await apiGet("/api/alerts/ict");
const sum0 = await js(`document.querySelector('#sp-alerts .alert-ict-sum')?.textContent || ''`);
check("ICT: yöneticinin varsayılanı BTC 1h 4h, özet satırında", ict0 && ict0.chosen === false && ict0.prefs.symbols.join() === "binance:BTCUSDT" &&
  ict0.prefs.frames.join() === "1h,4h" && /BTCUSDT · 1h 4h · tüm olaylar/.test(sum0), `${JSON.stringify(ict0?.prefs)} · ${sum0}`);
await js(`document.querySelector('#sp-alerts .alert-ict summary')?.click()`); await sleep(300);
await js(`[...document.querySelectorAll('#sp-alerts .alert-ict .tf-chip')].find(b => b.textContent === '15m')?.click()`); await sleep(900);
const ict1 = await apiGet("/api/alerts/ict");
const sum1 = await js(`document.querySelector('#sp-alerts .alert-ict-sum')?.textContent || ''`);
check("ICT: 15m tıklanınca kaydedildi ve özet güncellendi", ict1?.chosen === true && ict1.prefs.frames.join() === "15m,1h,4h" && /15m 1h 4h/.test(sum1),
  `${JSON.stringify(ict1?.prefs)} · ${sum1}`);
await js(`fetch('/api/alerts/ict', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ symbols: ['binance:BTCUSDT'], frames: ['1h', '4h'] }) })`);
await tab("list");

console.log(results.join("\n"));
console.log(issues.length ? "KONSOL:\n  " + [...new Set(issues)].join("\n  ") : "konsol temiz");
ws.close(); chrome.kill(); process.exit(0);
