// e2e_v111: three tabs with their pages under ▾, the dashboard, the account
// menu's guide and theme, and a top bar that no longer overflows.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, shot, issues } = b;
const tabLabels = () => js(`[...document.querySelectorAll('.tab')].filter((t) => !t.hidden).map((t) => t.querySelector('.tab-label')?.textContent || t.textContent)`);
const selected = () => js(`[...document.querySelectorAll('.tab')].filter((t) => t.getAttribute('aria-selected') === 'true' && !t.hidden).map((t) => t.querySelector('.tab-label')?.textContent)`);
const view = () => js(`[...document.querySelectorAll('main > .view, .view')].filter((v) => !v.hidden).map((v) => v.id).join()`);
const menuPick = async (text) => { await js(`[...document.querySelectorAll('.group-menu button')].find((b) => b.textContent === ${JSON.stringify(text)}).click()`); await sleep(1200); };

try {
  check("T1 üç sekme", JSON.stringify(await tabLabels()) === JSON.stringify(["Grafik", "Journal", "Pano"]), JSON.stringify(await tabLabels()));

  await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(2500);
  const cards = await js(`[...document.querySelectorAll('#home-root .home-card h3')].map((h) => h.textContent)`);
  check("T2 Pano 6 kart", (await view()) === "view-home" && cards.join("|") === "Sıradaki haber|Demo hesap|Prop hesabı|İzleme listesi|Son alarmlar|Son haberler", `${await view()} ${cards.join("|")}`);
  const top = await js(`(() => { const r = document.getElementById('home-root'); const first = r.firstElementChild;
    return { chart: !!first?.classList.contains('bc-card'), wide: first ? Math.round(first.getBoundingClientRect().width) : 0, all: Math.round(r.getBoundingClientRect().width),
      ctas: [...r.querySelectorAll('.home-cta')].map((b) => b.textContent) }; })()`);
  check("T2b Pano bakiye kartıyla açılır, tam genişlik; boş kartlarda düğme", top.chart && top.wide > top.all * 0.9 && top.ctas.length >= 1, JSON.stringify(top));
  await shot("home_dashboard");
  const demo = await js(`document.querySelectorAll('#home-root .home-card')[1].textContent`);
  const watch = await js(`document.querySelectorAll('#home-watch .home-row').length`);
  check("T3 demo kartı ve izleme listesi dolu", /Bakiye/.test(demo) && watch > 0, `${demo.slice(0, 60)} · ${watch} satır`);
  await shot("v111_pano");

  await js(`[...document.querySelectorAll('.home-card header button')].find((b) => b.textContent.startsWith('Tüm haberler')).click()`); await sleep(1500);
  check("T4 Tüm haberler → Haberler, sekme 'Pano · Haberler'", (await view()) === "view-news" && (await selected())[0] === "Pano · Haberler", `${await view()} ${await selected()}`);

  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1500);
  check("T5 Grafik → canlı grafik", (await view()) === "view-chart" && (await selected())[0] === "Grafik", `${await view()} ${await selected()}`);
  await js(`document.querySelector('.tab[data-group="chart"] .tab-caret').click()`); await sleep(300);
  const chartPages = await js(`[...document.querySelectorAll('.group-menu button')].map((b) => b.textContent)`);
  await menuPick("ChartGo");
  check("T6 ▾ → ChartGo, sekme 'Grafik · ChartGo'", chartPages.join("|") === "Canlı Chart|ChartGo|Kayıtlı Chartlar" && (await selected())[0] === "Grafik · ChartGo", `${chartPages.join("|")} → ${await selected()}`);
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(300);
  await menuPick("Canlı Chart");

  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(1500);
  check("T7 Journal → Journal sayfası", (await view()) === "view-book", await view());
  // The old Günlük and Araştırma pages left the menu: the Journal is the one
  // place trades live.
  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(300); // the open tab shows its menu
  const bookMenu = await js(`[...document.querySelectorAll('.group-menu button')].map((b) => b.textContent)`);
  await menuPick("Journal");
  check("T8 Journal menüsünde yalnız Journal; Günlük ve Araştırma yok", bookMenu.join() === "Journal" && (await view()) === "view-book", `${JSON.stringify(bookMenu)} ${await view()}`);

  await js(`document.getElementById('account-btn')?.click() ?? document.querySelector('.account button').click()`); await sleep(300);
  const acct = await js(`[...document.querySelectorAll('#account-menu button')].map((b) => b.textContent.trim())`);
  check("T9 hesap menüsünde Profil, Kılavuz, Tema", ["Profil", "Kılavuz ?", "Tema değiştir"].every((t) => acct.includes(t)), JSON.stringify(acct));
  await js(`document.getElementById('guide-menu-btn').click()`); await sleep(1500);
  check("T10 Kılavuz açıldı", (await view()) === "view-guide", await view());

  const bar = await js(`(() => { const n = document.querySelector('.tabs'); const h = document.querySelector('header') || document.body.firstElementChild; return { help: !document.getElementById('help-btn').hidden, theme: !document.getElementById('theme-toggle').hidden, over: n.scrollWidth > n.clientWidth + 1 }; })()`);
  check("T11 üst çubuk sade ve taşmıyor", !bar.help && !bar.theme && !bar.over, JSON.stringify(bar));
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1200);
  await shot("v111_chart");
  const ver = await js(`fetch('/api/health').then((r) => r.json()).then((h) => h.version)`);
  check("T12 sürüm bildiriliyor", /^\d+\.\d+\.\d+$/.test(ver || ""), ver);

  // Every page has an address: back and forward move between pages, a
  // reload stays put, the Journal's own pages included.
  const at = () => js(`({ hash: location.hash, view: [...document.querySelectorAll('.view')].filter((v) => !v.hidden).map((v) => v.id).join(), page: document.querySelector('.bk-tab.on')?.dataset.page || '' })`);
  // Typed into the address bar (the Pano tab would reopen its group's last
  // page, Haberler, from earlier in this suite).
  await js(`location.hash = '#pano'`); await sleep(900);
  const a1 = await at();
  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(900);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(500);
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(700);
  const a3 = await at();
  check("T13 adresler: #pano, #journal/istatistik", a1.hash === "#pano" && a1.view === "view-home" && a3.hash === "#journal/istatistik" && a3.page === "stats", JSON.stringify({ a1, a3 }));
  await js(`history.back()`); await sleep(900);
  const b1 = await at();
  await js(`history.back()`); await sleep(900);
  const b2 = await at();
  await js(`history.forward()`); await sleep(900);
  const f1 = await at();
  check("T14 geri: İstatistik → Journal → Pano; ileri: Journal", b1.view === "view-book" && b1.page === "journal" && b2.view === "view-home" && f1.view === "view-book" && f1.page === "journal",
    JSON.stringify({ b1, b2, f1 }));
  await js(`location.hash = '#journal/istatistik'`); await sleep(400);
  await js(`location.reload()`); await sleep(3500);
  const r1 = await at();
  check("T15 adresle yenileyince aynı sayfa", r1.view === "view-book" && r1.page === "stats" && r1.hash === "#journal/istatistik", JSON.stringify(r1));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
