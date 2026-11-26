// e2e_v11: the simpler chart — the clean start, the layers menu, favourite
// timeframes, the overflow menu, the command palette, tips and the version.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, send, shot, MOD, issues } = b;
const mouse = (type, x, y, extra = {}) => send("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1, ...extra });
const center = (sel) => js(`(() => { const r = document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; })()`);

try {
  // A first visit after v1.1: the one-time clean start runs.
  await js(`(() => { for (const k of ['layers.v1', 'keylevels.v1', 'kz']) localStorage.removeItem(k); location.reload(); })()`);
  await sleep(4000);
  await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(500);
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(4000);
  const layers = await js(`${MOD("chart.js")}.then((m) => m.LAYERS.map((l) => [l.key, l.on()]))`);
  const on = Object.fromEntries(layers);
  check("U1 sade başlangıç: seviyeler, tablo, seans kutuları kapalı", !on.levels && !on.table && !on.killzones, JSON.stringify(layers));

  const tb = await js(`(() => { const vis = (id) => { const n = document.getElementById(id); return !!n && !n.hidden && n.getBoundingClientRect().width > 0; };
    return { layers: vis('btn-layers'), more: vis('btn-more'), kz: vis('btn-killzone'), layout: vis('btn-layout'), focus: vis('btn-focus'), shot: vis('btn-screenshot'), journal: vis('btn-journal') }; })()`);
  check("U2 araç çubuğu: Katmanlar ve … görünür, diğerleri menüde", tb.layers && tb.more && !tb.kz && !tb.layout && !tb.focus && !tb.shot && !tb.journal, JSON.stringify(tb));

  await js(`document.getElementById('btn-layers').click()`); await sleep(400);
  const rows = await js(`[...document.querySelectorAll('.layers-menu .layer-row span')].map((s) => s.textContent)`);
  check("U3 katmanlar menüsü 5 satır", rows.length === 5 && rows[0] === "Anahtar seviyeler", JSON.stringify(rows));
  await js(`document.querySelector('.layers-menu .layer-row input').click()`); await sleep(1500);
  const after = await js(`${MOD("chart.js")}.then((m) => ({ levels: m.LAYERS[0].on(), news: m.LAYERS[3].on(), inds: m.chartState().ind.list.length, badge: document.getElementById('btn-layers').dataset.count }))`);
  const want = String(1 + (after.news ? 1 : 0) + (after.inds ? 1 : 0));
  check("U4 anahtar seviyeler açıldı, rozet açık katman sayısı", after.levels === true && after.badge === want, JSON.stringify(after));
  await js(`document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`); await sleep(200);

  const tfs = await js(`[...document.querySelectorAll('#tf-group .tf')].filter((b) => b.getBoundingClientRect().width > 0).map((b) => b.textContent || '▾')`);
  check("U5 görünen periyotlar favoriler + ▾", tfs.join(",") === "1m,5m,15m,1h,4h,1d,▾", tfs.join(","));
  await js(`document.querySelector('#tf-group .tf-more').click()`); await sleep(300);
  await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => b.textContent.includes('30m')).click()`); await sleep(3000);
  const iv = await js(`${MOD("chart.js")}.then((m) => m.chartState().interval)`);
  const shown30 = await js(`[...document.querySelectorAll('#tf-group .tf')].some((b) => b.textContent === '30m' && b.getBoundingClientRect().width > 0)`);
  check("U6 ▾ menüsünden 30m seçildi ve görünür oldu", iv === "30m" && shown30, `${iv} ${shown30}`);

  await js(`document.getElementById('btn-more').click()`); await sleep(300);
  const more = await js(`[...document.querySelectorAll('.draw-ctx button')].map((b) => b.firstChild.textContent)`);
  check("U7 … menüsü", ["Çoklu grafik düzeni", "Odak modu", "Grafiği kaydet (ekran görüntüsü)", "Bu bardan işlem kaydet", "Grafik ayarları", "Komut çubuğu"].every((t) => more.includes(t)), JSON.stringify(more));
  await js(`[...document.querySelectorAll('.draw-ctx button')].find((b) => b.textContent.startsWith('Odak modu')).click()`); await sleep(500);
  const focused = await js(`document.body.classList.contains('chart-focus')`);
  check("U8 … → Odak modu çalışıyor", focused === true);
  await js(`${MOD("chart.js")}.then((m) => m.setFocus(false))`); await sleep(500);

  // The palette: a tab by name, then a symbol.
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "k", code: "KeyK", modifiers: 4, windowsVirtualKeyCode: 75 });
  await sleep(400);
  const pal = await js(`!!document.querySelector('.pal')`);
  check("U9 ⌘K komut çubuğunu açtı", pal);
  await js(`(() => { const i = document.querySelector('.pal-input'); i.value = 'journal'; i.dispatchEvent(new Event('input')); })()`); await sleep(700);
  const first = await js(`document.querySelector('.pal-item.on .pal-label')?.textContent`);
  await js(`document.querySelector('.pal-input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`); await sleep(1200);
  const bookOpen = await js(`!document.getElementById('view-book').hidden`);
  check("U10 'journal' → Journal sekmesi", first === "Journal" && bookOpen, `${first} ${bookOpen}`);
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "k", code: "KeyK", modifiers: 4, windowsVirtualKeyCode: 75 });
  await sleep(300);
  await js(`(() => { const i = document.querySelector('.pal-input'); i.value = 'ETHUSDT'; i.dispatchEvent(new Event('input')); })()`); await sleep(1500);
  const symItem = await js(`[...document.querySelectorAll('.pal-item')].map((x) => x.querySelector('.pal-kind').textContent + ':' + x.querySelector('.pal-label').textContent)[0]`);
  await shot("v11_palette");
  await js(`document.querySelector('.pal-input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`); await sleep(4000);
  const sym = await js(`${MOD("chart.js")}.then((m) => m.chartState().symbol)`);
  const chartOpen = await js(`!document.getElementById('view-chart').hidden`);
  check("U11 'ETHUSDT' → sembol grafiği açtı", /Sembol:ETH/.test(symItem || "") && sym === "binance:ETHUSDT" && chartOpen, `${symItem} → ${sym}`);

  // Tips: rest on the layers button, then on a timeframe.
  const lc = await center("#btn-layers");
  await mouse("mouseMoved", lc.x, lc.y, { button: "none" }); await sleep(600);
  const tip1 = await js(`(() => { const t = document.querySelector('.tip'); return t && !t.hidden ? t.textContent : ''; })()`);
  check("U12 Katmanlar düğmesinde ipucu", /^Katmanlar:/.test(tip1), tip1);
  await shot("v11_tip");
  const tc = await js(`(() => { const b = [...document.querySelectorAll('#tf-group .tf')].find((x) => x.textContent === '15m'); const r = b.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; })()`);
  await mouse("mouseMoved", tc.x, tc.y, { button: "none" }); await sleep(600);
  const tip2 = await js(`(() => { const t = document.querySelector('.tip'); return t && !t.hidden ? t.textContent : ''; })()`);
  check("U13 periyotta ipucu '15 dakika'", tip2 === "15 dakika", tip2);
  const native = await js(`[document.getElementById('btn-layers').hasAttribute('title'), document.getElementById('btn-layers').dataset.tip ? 1 : 0].join()`);
  check("U14 üstüne gelinen düğmede tarayıcının ipucu çıkmıyor (title data-tip'e taşındı)", native === "false,1", native);

  // The account menu names the version the server reports.
  const ver = await js(`fetch('/api/health').then((r) => r.json()).then((h) => [h.version, document.getElementById('app-version').textContent])`);
  check("U15 sürüm hesap menüsünde", /^\d+\.\d+\.\d+$/.test(ver[0]) && ver[1].startsWith(`Terminal v${ver[0]}`), JSON.stringify(ver));
  await shot("v11_chart");
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
