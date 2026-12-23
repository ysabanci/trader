// sidebar: the panel at the chart's right — the rail's four icons, one pane
// at a time beside the chart (not over it), the chart giving and taking back
// the width, W for the watchlist, demo trading kept on while another pane is
// shown, the calendar pill opening the pane on the chart and a popover
// elsewhere, the choice kept across a reload, and the phone's stacked layout.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1600, height: 900 });
const { js, send, shot, issues } = b;

const box = (sel) => js(`(() => { const n = document.querySelector(${JSON.stringify(sel)}); if (!n || !n.getClientRects().length) return null; const r = n.getBoundingClientRect(); return { l: Math.round(r.left), r: Math.round(r.right), t: Math.round(r.top), b: Math.round(r.bottom), w: Math.round(r.width) }; })()`);
const rail = (pane) => js(`document.querySelector('.sr-btn[data-pane="${pane}"]').click()`);
const state = () => js(`(() => ({
  panel: !document.getElementById('side-panel').hidden,
  shown: [...document.querySelectorAll('.sp-pane')].filter((p) => !p.hidden).map((p) => p.dataset.pane),
  on: [...document.querySelectorAll('.sr-btn.on')].map((b) => b.dataset.pane),
}))()`);

try {
  await js(`localStorage.setItem('side.pane', ''); localStorage.setItem('demo.on', '0')`);
  await send("Page.reload"); await sleep(4500);

  const icons = await js(`[...document.querySelectorAll('#side-rail .sr-btn')].map((b) => b.dataset.pane).join(',')`);
  let s = await state();
  const closedChart = await box("#chart-host");
  check("S1 şeritte dört ikon, panel kapalı", icons === "watch,demo,alerts,calendar" && !s.panel, `${icons} · ${JSON.stringify(s)}`);

  await rail("watch"); await sleep(700);
  s = await state();
  const chart = await box("#chart-host"), panel = await box("#side-panel"), r = await box("#side-rail");
  check("S2 izleme listesi grafiğin sağında, grafik daraldı", s.panel && s.shown.join() === "watch" && s.on.join() === "watch" &&
    panel.l >= chart.r && r.l >= panel.r && closedChart.w - chart.w >= 300, `grafik ${closedChart.w}→${chart.w}, panel ${panel.l}-${panel.r}, şerit ${r.l}`);
  const rows = await js(`document.querySelectorAll('#watch-list .watch-row').length`);
  await js(`document.querySelectorAll('#watch-list .watch-row')[1]?.click()`); await sleep(1500);
  s = await state();
  check("S3 listede sembol seçince panel açık kalıyor", rows > 1 && s.shown.join() === "watch", `${rows} satır`);
  await shot("sidebar_watch");

  // The list is grouped by kind; a heading folds its group, and stays folded.
  const groups = () => js(`[...document.querySelectorAll('#watch-list .watch-group')].map((g) => ({ k: g.dataset.group, n: +g.querySelector('.wg-n').textContent, open: g.getAttribute('aria-expanded') === 'true' }))`);
  const gs = await groups();
  const counted = gs.reduce((a, g) => a + g.n, 0);
  const total = await js(`document.querySelectorAll('#watch-list .watch-row').length`);
  check("S3b türe göre gruplar, sayıları satırlarla tutuyor, sekme yok", gs.length >= 2 && gs[0].k === "crypto" && counted === total && !(await js(`!!document.getElementById('watch-tabs')`)),
    `${JSON.stringify(gs)} · ${total} satır`);
  const first = gs[0];
  await js(`document.querySelector('#watch-list .watch-group[data-group="${first.k}"]').click()`); await sleep(400);
  const afterFold = await js(`document.querySelectorAll('#watch-list .watch-row').length`);
  // The pane comes back open after a reload (S10), so it is not clicked again.
  await js(`location.reload()`); await sleep(3500);
  const kept = (await groups()).find((g) => g.k === first.k);
  check("S3c başlık grubu katlıyor, yenileyince katlı kalıyor", afterFold === total - first.n && kept && !kept.open, `${total} → ${afterFold} · ${JSON.stringify(kept)}`);
  await js(`document.querySelector('#watch-list .watch-group[data-group="${first.k}"]').click()`); await sleep(400);
  // The average shows once one of the group's symbols has a price, and is
  // left blank while none has (a feed still starting).
  const g = await js(`(() => { const h = document.querySelector('#watch-list .watch-group[data-group="${first.k}"]'); const rows = []; for (let n = h.nextElementSibling; n && !n.classList.contains('watch-group'); n = n.nextElementSibling) if (n.classList.contains('watch-row')) rows.push(n.querySelector('.chg').textContent);
    return { avg: h.querySelector('.wg-avg').textContent, priced: rows.filter((t) => /%$/.test(t)).length }; })()`);
  check("S3d grup açıldı, başlıkta ortalama değişim (fiyat varsa)", (g.priced ? /%$/.test(g.avg) : g.avg === "") && (await js(`document.querySelectorAll('#watch-list .watch-row').length`)) === total, JSON.stringify(g));

  await rail("watch"); await sleep(700);
  s = await state();
  const back = await box("#chart-host");
  check("S4 aynı ikon kapatıyor, grafik genişliği geri geliyor", !s.panel && Math.abs(back.w - closedChart.w) <= 2, `${back.w} / ${closedChart.w}`);

  await js(`document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'w', bubbles: true }))`); await sleep(500);
  const wOpen = (await state()).shown.join();
  await js(`document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`); await sleep(300);
  const escKeeps = (await state()).shown.join();
  await js(`document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'w', bubbles: true }))`); await sleep(500);
  check("S5 W açıp kapatıyor, Esc paneli kapatmıyor", wOpen === "watch" && escKeeps === "watch" && !(await state()).panel, `${wOpen} · ${escKeeps}`);

  await rail("demo"); await sleep(1500);
  s = await state();
  const demo = await js(`({ quick: !document.getElementById('demo-quick').hidden, figs: document.getElementById('dd-figs').textContent.replace(/\\s+/g, ' ').trim(), btn: document.getElementById('btn-demo').classList.contains('on') })`);
  check("S6 demo ikonu: bölme, bakiye özeti ve grafikte AL/SAT", s.shown.join() === "demo" && demo.quick && demo.btn && /Bakiye/.test(demo.figs) && /Net değer/.test(demo.figs), JSON.stringify(demo).slice(0, 160));
  await shot("sidebar_demo");

  await rail("alerts"); await sleep(1200);
  s = await state();
  const alerts = await js(`({ head: document.querySelector('#sp-alerts .pop-head')?.textContent || '', quick: !document.getElementById('demo-quick').hidden })`);
  check("S7 alarmlar bölmesi; demo bölmesi gizlendi ama AL/SAT duruyor", s.shown.join() === "alerts" && /^Alarmlar/.test(alerts.head) && alerts.quick, JSON.stringify(alerts));
  await js(`document.getElementById('btn-alerts').click()`); await sleep(500);
  check("S8 araç çubuğundaki zil de bölmeyi kapatıyor", !(await state()).panel);

  await js(`document.getElementById('cal-pill').click()`); await sleep(1500);
  s = await state();
  const cal = await js(`({ head: document.querySelector('#sp-cal .pop-head')?.textContent || '', pop: !!document.getElementById('cal-pop') && !document.getElementById('cal-pop').hidden })`);
  check("S9 grafikte takvim hapı yan paneli açıyor, popover değil", s.shown.join() === "calendar" && /Ekonomik takvim/.test(cal.head) && !cal.pop, JSON.stringify(cal));
  // An event's title is the row's text, not the Journal calendar's heading
  // (both are .cal-title): same size as the row, normal weight.
  const ft = await js(`(() => { const t = document.querySelector('#sp-cal .cal-row .cal-title'); if (!t) return null; const s = getComputedStyle(t);
    return { size: s.fontSize, weight: s.fontWeight, row: getComputedStyle(t.closest('.cal-row')).fontSize }; })()`);
  check("S9b haber adı satır boyunda, kalın değil", ft && ft.size === ft.row && Number(ft.weight) < 600, JSON.stringify(ft));
  await shot("sidebar_calendar");

  await send("Page.reload"); await sleep(4500);
  s = await state();
  check("S10 yenileyince açık bölme korunuyor", s.shown.join() === "calendar", JSON.stringify(s));

  await js(`document.querySelector('.tab[data-view="book"]').click()`); await sleep(1000);
  await js(`document.getElementById('cal-pill').click()`); await sleep(1200);
  const elsewhere = await js(`({ pop: !!document.getElementById('cal-pop') && !document.getElementById('cal-pop').hidden, head: document.querySelector('#cal-pop .pop-head')?.textContent || '' })`);
  check("S11 başka sekmede takvim hapı popover açıyor", elsewhere.pop && /Ekonomik takvim/.test(elsewhere.head), JSON.stringify(elsewhere));
  await js(`document.getElementById('cal-pop').hidden = true`);
  await js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(1000);

  // The phone: no rail; the instrument's name opens the watchlist as a sheet
  // over the chart, above the bottom bar (the rest is e2e/phone.mjs).
  await send("Emulation.setDeviceMetricsOverride", { width: 400, height: 860, deviceScaleFactor: 2, mobile: true });
  await sleep(1200);
  await js(`(async () => { const m = await ${b.MOD("sidebar.js")}; m.setPane(''); })()`); await sleep(300);
  await js(`document.getElementById('chart-symbol').click()`); await sleep(700);
  const area = await box(".chart-area"), row = await box("#side-rail"), pane = await box("#side-panel"), bar = await box("#mobile-nav");
  check("S12 telefonda şerit yok; izleme listesi grafiğin üstünde, alt çubuğun üstünde sayfa", area && !row && pane && bar && pane.b <= bar.t + 1 && pane.t > area.t && pane.w >= 398,
    `${JSON.stringify(area)} ${JSON.stringify(row)} ${JSON.stringify(pane)} ${JSON.stringify(bar)}`);
  await shot("sidebar_phone");
} catch (err) {
  check("betik", false, err.message);
} finally {
  await js(`localStorage.setItem('side.pane', ''); localStorage.setItem('demo.on', '0')`).catch(() => {});
}
print(issues);
b.close();
