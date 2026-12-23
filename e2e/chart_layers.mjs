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
  check("U3 katmanlar menüsü 6 satır", rows.length === 6 && rows[0] === "Anahtar seviyeler" && rows[5] === "İşlem okları", JSON.stringify(rows));
  await js(`document.querySelector('.layers-menu .layer-row input').click()`); await sleep(1500);
  const after = await js(`${MOD("chart.js")}.then((m) => ({ levels: m.LAYERS[0].on(), news: m.LAYERS[3].on(), inds: m.chartState().ind.list.length,
    trades: m.LAYERS[5].on() && m.tradeMarksShown().length > 0, badge: document.getElementById('btn-layers').dataset.count }))`);
  const want = String(1 + (after.news ? 1 : 0) + (after.inds ? 1 : 0) + (after.trades ? 1 : 0));
  check("U4 anahtar seviyeler açıldı, rozet açık katman sayısı", after.levels === true && after.badge === want, JSON.stringify(after));
  await js(`document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`); await sleep(200);

  // Trade arrows: a closed long in the journal is a buy ↑ at its entry and a
  // sell ↓ at its exit, on the bars its times fall in; the layer hides them.
  const trade = await js(`(async () => { const px = (await (await fetch('/api/quote?symbol=binance:BTCUSDT')).json()).price;
    const t = (h) => new Date(Date.now() - h * 3600e3).toISOString();
    const r = await fetch('/api/journal', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ symbol: 'binance:BTCUSDT', side: 'long', entryTime: t(3), entryPrice: px, stopPrice: px * 0.999, exitTime: t(1), exitPrice: px * 1.001, outcome: 'manual', lots: 0.01, pnl: 5 }) });
    return { status: r.status, id: (await r.json()).id, px }; })()`);
  await js(`document.dispatchEvent(new Event('journal-changed'))`); await sleep(2500);
  const marks = () => js(`${MOD("chart.js")}.then((m) => m.tradeMarksShown().filter((x) => x.id.endsWith('-${trade.id}')).map((x) => x.id.split('-')[0] + ':' + x.shape + ':' + x.position))`);
  const m1 = await marks();
  await js(`${MOD("chart.js")}.then((m) => m.toggleLayer('trades'))`); await sleep(300);
  const m2 = await marks();
  await js(`${MOD("chart.js")}.then((m) => m.toggleLayer('trades'))`); await sleep(300);
  const m3 = await marks();
  await shot("trade_marks");
  check("U4b işlem okları: giriş ↑ fiyatın altında, çıkış ↓ üstünde; katman gizliyor",
    trade.status === 200 && m1.join() === "in:arrowUp:atPriceBottom,out:arrowDown:atPriceTop" && m2.length === 0 && m3.length === 2,
    JSON.stringify({ trade, m1, m2, m3 }));

  // The pointer on the entry arrow, then on the dashed line, names the trade.
  const spots = await js(`${MOD("chart.js")}.then((m) => { const st = m.chartState(), r = document.getElementById('chart-stage').getBoundingClientRect();
    const mk = m.tradeMarksShown().filter((x) => x.id.endsWith('-${trade.id}'));
    const pt = (x) => ({ x: r.left + st.chart.timeScale().timeToCoordinate(x.time), y: r.top + st.main.priceToCoordinate(x.price) });
    const a = pt(mk.find((x) => x.id.startsWith('in-'))), b = pt(mk.find((x) => x.id.startsWith('out-')));
    return { arrow: { x: a.x, y: a.y + 9 }, mid: { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 } }; })`);
  const tipText = async (p) => {
    await mouse("mouseMoved", p.x, p.y, { button: "none" }); await sleep(500);
    return js(`(() => { const t = document.querySelector('.tip'); return t && !t.hidden ? t.textContent : ''; })()`);
  };
  const tipArrow = await tipText(spots.arrow);
  const tipLine = await tipText(spots.mid);
  await shot("trade_tip");
  await mouse("mouseMoved", 5, 5, { button: "none" });
  check("U4e oka ve kesikli çizgiye gelince işlem: yön, lot, giriş → çıkış, K/Z, R",
    /^Long · 0\.01 lot/.test(tipArrow) && tipArrow.includes("→") && /\+5\.00 \$/.test(tipArrow) && /\+1\.00R/.test(tipArrow) && tipLine === tipArrow,
    JSON.stringify({ spots, tipArrow, tipLine }));
  await js(`fetch('/api/journal/${trade.id}', { method: 'DELETE' })`);
  await js(`document.dispatchEvent(new Event('journal-changed'))`); await sleep(2000);

  // Recent symbols: ETH then back to BTC puts ETH first under ▾; a row opens it.
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:ETHUSDT', '15m'))`); await sleep(2500);
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(2500);
  await js(`document.getElementById('chart-recent').click()`); await sleep(300);
  const rec = await js(`[...document.querySelectorAll('.recent-menu .recent-row')].map((r) => r.dataset.symbol)`);
  await shot("recent_menu");
  await js(`document.querySelector('.recent-menu .recent-row').click()`); await sleep(2500);
  const recSym = await js(`${MOD("chart.js")}.then((m) => m.chartState().symbol)`);
  check("U4c son bakılanlar: ETH en üstte, BTC (açık olan) yok, tıklayınca açılıyor",
    rec[0] === "binance:ETHUSDT" && !rec.includes("binance:BTCUSDT") && recSym === "binance:ETHUSDT", JSON.stringify({ rec, recSym }));
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:BTCUSDT', '15m'))`); await sleep(2500);

  // Percent scale: one mode at a time, remembered.
  const scale = () => js(`${MOD("chart.js")}.then((m) => ({ mode: m.chartState().chart.priceScale('right').options().mode,
    pct: document.getElementById('btn-pct').classList.contains('on'), log: document.getElementById('btn-log').classList.contains('on'), saved: localStorage.getItem('scale-mode') }))`);
  await js(`document.getElementById('btn-pct').click()`); await sleep(300);
  const s1 = await scale();
  await js(`document.getElementById('btn-log').click()`); await sleep(300);
  const s2 = await scale();
  await js(`document.getElementById('btn-log').click()`); await sleep(300);
  const s3 = await scale();
  check("U4d % ölçeği: % → log geçişi tek kip, kapatınca normal, kayıtlı",
    s1.mode === 2 && s1.pct && !s1.log && s1.saved === "pct" && s2.mode === 1 && s2.log && !s2.pct && s3.mode === 0 && !s3.log && !s3.pct && s3.saved === "normal",
    JSON.stringify({ s1, s2, s3 }));

  const tfs =await js(`[...document.querySelectorAll('#tf-group .tf')].filter((b) => b.getBoundingClientRect().width > 0).map((b) => b.textContent || '▾')`);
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

  // Opened empty, the palette offers the last symbol first: ⌘K ↵ goes back.
  await send("Input.dispatchKeyEvent", { type: "keyDown", key: "k", code: "KeyK", modifiers: 4, windowsVirtualKeyCode: 75 });
  await sleep(400);
  const recentTop = await js(`[...document.querySelectorAll('.pal-item')].slice(0, 2).map((x) => x.querySelector('.pal-kind').textContent + ':' + x.querySelector('.pal-label').textContent + ':' + x.querySelector('.pal-hint').textContent)`);
  await js(`document.querySelector('.pal-input').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))`); await sleep(3000);
  const back = await js(`${MOD("chart.js")}.then((m) => m.chartState().symbol)`);
  check("U11b boş ⌘K'da son bakılan en üstte, ↵ ona dönüyor (açık olan listede yok)",
    /^Sembol:BTCUSDT:Son bakılan/.test(recentTop[0] || "") && !recentTop.some((x) => x.includes(":ETHUSDT:")) && back === "binance:BTCUSDT",
    JSON.stringify({ recentTop, back }));
  await js(`${MOD("chart.js")}.then((m) => m.loadSymbol('binance:ETHUSDT', '15m'))`); await sleep(2500);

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

  // A saved chart with no picture and no window: its page and the strip over
  // the chart leave the missing parts out instead of writing something there.
  await js(`fetch('/api/snapshots', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'Sade kayıt', symbol: 'binance:BTCUSDT', interval: '15m', drawings: [] }) }).then((r) => r.status)`);
  await js(`history.pushState(null, '', '/kayitli'); dispatchEvent(new PopStateEvent('popstate'))`); await sleep(1500);
  const card = `[...document.querySelectorAll('.snap-card')].find((c) => c.querySelector('.nm')?.textContent === 'Sade kayıt')`;
  await js(`[...(${card})?.querySelectorAll('button') || []].find((x) => x.textContent === 'Düzenle')?.click()`); await sleep(1200);
  const page = await js(`(() => { const d = document.getElementById('detail-body'); return { loose: [...d.childNodes].filter((n) => n.nodeType === 3).map((n) => n.nodeValue), meta: d.querySelector('.detail-meta')?.innerText.replace(/\\s+/g, ' ') || '' }; })()`);
  await js(`document.getElementById('detail-body').closest('dialog').close()`);
  await js(`[...(${card})?.querySelectorAll('button') || []].find((x) => x.textContent === 'Aç')?.click()`); await sleep(3500);
  const strip = await js(`(() => { const h = document.getElementById('snap-banner'); return { shown: !h.hidden, loose: [...h.childNodes].filter((n) => n.nodeType === 3).length, text: h.innerText.replace(/\\s+/g, ' ') }; })()`);
  check("U16 resimsiz ve aralıksız kaydın sayfası ve grafiğin üstündeki şerit boş parça yazmıyor",
    page.loose.length === 0 && /^BTCUSDT 15m kayıt: /.test(page.meta) && !/→/.test(page.meta) && strip.shown && strip.loose === 0 && /Sade kayıt/.test(strip.text), JSON.stringify({ page, strip }));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
