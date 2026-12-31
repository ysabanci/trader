// e2e_v111: three tabs with their pages under ▾, the dashboard, the account
// menu's guide and theme, and a top bar that no longer overflows.
import { open, tally, sleep, BASE } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, shot, issues } = b;
const tabLabels = () => js(`[...document.querySelectorAll('.tab')].filter((t) => !t.hidden).map((t) => t.querySelector('.tab-label')?.textContent || t.textContent)`);
const selected = () => js(`[...document.querySelectorAll('.tab')].filter((t) => t.getAttribute('aria-selected') === 'true' && !t.hidden).map((t) => t.querySelector('.tab-label')?.textContent)`);
const view = () => js(`[...document.querySelectorAll('main > .view, .view')].filter((v) => !v.hidden).map((v) => v.id).join()`);
const DEMO = `[...document.querySelectorAll('#home-root .home-card')].find((c) => c.querySelector('h3').textContent === 'Açık pozisyonlar')`;
const menuPick = async (text) => { await js(`[...document.querySelectorAll('.group-menu button')].find((b) => b.textContent === ${JSON.stringify(text)}).click()`); await sleep(1200); };

try {
  check("T1 üç sekme", JSON.stringify(await tabLabels()) === JSON.stringify(["Pano", "Grafik", "Journal"]), JSON.stringify(await tabLabels()));

  {
    // The bare address is home: Pano, whatever was open last. A page's own
    // address opens that page, so a reload stays, and the name leads home.
    const visit = async (path) => { await b.send("Page.navigate", { url: BASE + path }); await sleep(3500); return { view: await view(), path: await js("location.pathname"), kept: await js("document.documentElement.dataset.first || ''") }; };
    const onChart = await visit("/grafik/BTCUSDT/15m"), home = await visit("/");
    await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(800);
    await b.send("Page.reload"); await sleep(3500);
    const stay = await view();
    await js(`document.querySelector('.brand').click()`); await sleep(800);
    const led = { view: await view(), path: await js("location.pathname") };
    check("T1b site Pano ile açılır; yenilenen sayfa yerinde kalır; Terminal yazısı Pano'ya döner",
      onChart.view === "view-chart" && home.view === "view-home" && home.path === "/pano" && !home.kept && stay === "view-book" && led.view === "view-home" && led.path === "/pano", JSON.stringify({ onChart, home, stay, led }));
  }

  await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(300);
  await js(`document.querySelector('.group-menu')?.remove()`); await sleep(2200);
  const cards = await js(`[...document.querySelectorAll('#home-root .home-card h3')].map((h) => h.textContent)`);
  check("T2 Pano: açık olan, limit, alarmlar; biten, haber; liste", (await view()) === "view-home" && cards.join("|") === "Açık pozisyonlar|Prop hesabı|Son çalan alarmlar|Son işlemler|Sıradaki haber|İzleme listesi|Son haberler", `${await view()} ${cards.join("|")}`);
  const top = await js(`(() => { const r = document.getElementById('home-root'); const first = r.firstElementChild;
    return { hero: !!first?.classList.contains('home-hero'), worth: first?.querySelector('.hh-value')?.textContent || '', wide: first ? Math.round(first.getBoundingClientRect().width) : 0, all: Math.round(r.getBoundingClientRect().width),
      ctas: [...r.querySelectorAll('.home-cta')].map((b) => b.textContent) }; })()`);
  check("T2b Pano net değerle açılır, tam genişlik; boş bölümlerde düğme", top.hero && /\d \$$/.test(top.worth) && top.wide > top.all * 0.9 && top.ctas.length >= 1, JSON.stringify(top));
  await shot("home_dashboard");
  const demo = await js(`${DEMO}.textContent`);
  const watch = await js(`document.querySelectorAll('#home-watch .home-row').length`);
  check("T3 demo kartı ve izleme listesi dolu", /Açık pozisyon yok|Long|Short/.test(demo) && !/Bakiye|Net değer/.test(demo) && watch > 0, `${demo.slice(0, 60)} · ${watch} satır`);
  // The chart's list gets its prices with the chart, which opens when it is shown.
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(3500);
  await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(1500);
  // One price, one way of writing it: Pano's list wrote XAGUSDT 57.3 where
  // the chart's wrote 57.30000 (ux-rapor 1.2). Prices move, so the places
  // are compared, not the text.
  const places = await js(`(() => {
    const dec = (s) => /\\d\\.\\d/.test(s) ? s.split('.').pop().replace(/\\D/g, '').length : 0;
    const chart = {};
    for (const t of document.querySelectorAll('.tick')) { const last = t.parentElement.parentElement.querySelector('.last'); if (last && /\\d/.test(last.textContent)) chart[t.textContent] = dec(last.textContent); }
    const out = [];
    for (const r of document.querySelectorAll('#home-watch .home-row')) {
      const sym = r.querySelector('.home-link')?.textContent, px = r.querySelector('b.home-num')?.textContent || '';
      if (sym in chart && /\\d/.test(px)) out.push([sym, dec(px), chart[sym]]);
    }
    return out; })()`);
  check("T3b Pano ve izleme listesi fiyatı aynı haneyle yazar", places.length > 0 && places.every(([, a, b]) => a === b), JSON.stringify(places));
  await shot("v111_pano");

  {
    // An answer that does not come is not "no account": Pano keeps the figures
    // it had and never offers to open what is already there. nginx's page, not
    // the app's JSON, is what a page gets while the app restarts or past the
    // limit on requests.
    const failing = (paths, times) => `(() => { const real = window.__fetch ||= window.fetch; const left = {}; window.__tries = {};
      window.fetch = (p, o) => { const k = String(p).split('?')[0]; if (!${JSON.stringify(paths)}.includes(k) || (left[k] ??= ${times}) <= 0) return real(p, o);
        left[k]--; window.__tries[k] = (window.__tries[k] || 0) + 1; return Promise.resolve(new Response('<html>503</html>', { status: 503 })); }; })()`;
    const demoCard = () => js(`${DEMO}?.textContent || ''`);
    const reload = () => js(`import('@/home.js').then((m) => m.loadHome())`);
    await js(failing(["/api/demo", "/api/prop/account"], 99));
    await reload();
    const kept = await demoCard();
    check("T3c demo yanıtı gelmeyince Pano son rakamları koruyor, 'hesap aç' demiyor", /Açık pozisyon yok|Long|Short/.test(kept) && !/hesabı aç/.test(kept), kept.slice(0, 90));
    await js(failing(["/api/demo"], 1));
    await reload();
    const second = await js(`({ tries: window.__tries['/api/demo'], text: ${DEMO}.textContent.slice(0, 90) })`);
    check("T3d bir kez düşen okuma kendiliğinden yeniden soruluyor", second.tries === 1 && /Açık pozisyon yok|Long|Short/.test(second.text), JSON.stringify(second));
    // Never seen on this device: the card says so and asks again on a press.
    await js(`Object.keys(localStorage).filter((k) => k.startsWith('home.cache:')).forEach((k) => localStorage.removeItem(k))`);
    const early = (await b.send("Page.addScriptToEvaluateOnNewDocument", { source: failing(["/api/demo"], 99) })).result.identifier;
    await b.send("Page.reload"); await sleep(6000);
    const none = await demoCard();
    await b.send("Page.removeScriptToEvaluateOnNewDocument", { identifier: early });
    await js(`window.fetch = window.__fetch`);
    await js(`${DEMO}.querySelector('button.home-cta').click()`); await sleep(1500);
    const back = await demoCard();
    check("T3e hiç görülmemişse 'yüklenemedi', Yeniden dene getiriyor", /yüklenemedi.*Yeniden dene/.test(none) && /Açık pozisyon yok|Long|Short/.test(back), JSON.stringify({ none, back: back.slice(0, 40) }));
  }

  await js(`[...document.querySelectorAll('.home-card header button')].find((b) => b.textContent.startsWith('Tüm haberler')).click()`); await sleep(1500);
  check("T4 Tüm haberler → Haberler, sekme 'Pano · Haberler'", (await view()) === "view-news" && (await selected())[0] === "Pano · Haberler", `${await view()} ${await selected()}`);

  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1500);
  check("T5 Grafik → canlı grafik", (await view()) === "view-chart" && (await selected())[0] === "Grafik", `${await view()} ${await selected()}`);
  // The day stands in the bar on every page, in words and on the chart's clock;
  // the time beside it, but for the chart's own page, whose bottom bar has it.
  const barSays = () => js(`(() => { const shown = (id) => { const n = document.getElementById(id); return n.getClientRects().length ? n.textContent : ''; }, bar = document.querySelector('.topbar');
    return { day: shown('top-date'), clock: shown('top-clock'), want: new Intl.DateTimeFormat('tr-TR', { timeZone: 'Etc/GMT-3', weekday: 'long', day: 'numeric', month: 'long' }).format(new Date()), over: bar.scrollWidth - bar.clientWidth }; })()`);
  const barOnChart = await barSays();
  await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(1500);
  const barOnHome = await barSays();
  check("T5b üst çubukta bugünün tarihi: grafikte tek başına, öteki sayfalarda saatle", barOnChart.day === barOnChart.want && !barOnChart.clock && barOnHome.day === barOnHome.want && /^\d\d:\d\d:\d\d /.test(barOnHome.clock) && barOnChart.over <= 0 && barOnHome.over <= 0, JSON.stringify({ barOnChart, barOnHome }));
  // Full screen is the browser's to give: the button asks for it, and is not
  // there where the browser would refuse.
  const full = await js(`(() => { const b = document.getElementById('full-btn'); if (!document.fullscreenEnabled) return { none: b.hidden };
    const was = Element.prototype.requestFullscreen; let asked = ''; Element.prototype.requestFullscreen = function () { asked = this.tagName; return Promise.resolve(); };
    b.click(); Element.prototype.requestFullscreen = was; return { asked, shown: b.getClientRects().length > 0, name: b.getAttribute('aria-label'), pressed: b.getAttribute('aria-pressed') }; })()`);
  check("T5c tam ekran düğmesi tarayıcıdan bütün sayfa için ister", full.none || (full.asked === "HTML" && full.shown && full.name === "Tam ekran" && full.pressed === "false"), JSON.stringify(full));
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1500);
  await js(`document.querySelector('.tab[data-group="chart"] .tab-caret').click()`); await sleep(300);
  const chartPages = await js(`[...document.querySelectorAll('.group-menu button')].map((b) => b.textContent)`);
  await menuPick("ChartGo");
  check("T6 ▾ → ChartGo, sekme 'Grafik · ChartGo'", chartPages.join("|") === "Canlı grafik|ChartGo|Kayıtlı grafikler" && (await selected())[0] === "Grafik · ChartGo", `${chartPages.join("|")} → ${await selected()}`);
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(300);
  await menuPick("Canlı grafik");

  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(1500);
  check("T7 Journal → Journal sayfası", (await view()) === "view-book", await view());
  // The old Günlük and Araştırma pages left the menu: the Journal is the one
  // place trades live.
  // It has four pages and its settings behind the gear, and no menu: pressed again,
  // the tab goes back to the first of them.
  const pages = await js(`[...document.querySelectorAll('.bk-tab')].map((b) => b.textContent)`);
  await js(`document.getElementById('bk-settings').click()`); await sleep(700);
  const gear = await js(`({ path: location.pathname, on: document.getElementById('bk-settings').classList.contains('on'), tab: document.querySelector('.bk-tab.on')?.textContent || '' })`);
  await js(`document.querySelector('.bk-tab[data-page="backtest"]').click()`); await sleep(700);
  await js(`document.querySelector('#bk-bt [data-page="analysis"]').click()`); await sleep(700);
  const side = await js(`({ path: location.pathname, tab: document.querySelector('.bk-tab.on')?.textContent, on: document.querySelector('#bk-bt .on')?.textContent })`);
  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(900);
  const again = { path: await js("location.pathname"), menu: await js(`!!document.querySelector('.group-menu')`), sides: await js(`!document.getElementById('bk-bt').hidden`) };
  check("T8 Journal dört sayfa, Ayarlar çarkta, Analiz Backtest'in içinde; sekmeye yeniden basmak ilk sayfaya döner",
    pages.join("|") === "İşlemler|İstatistik|Denemeler|Backtest" && gear.path === "/journal/ayarlar" && gear.on && !gear.tab && side.path === "/journal/bt-analiz" && side.tab === "Backtest" && side.on === "Analiz"
      && again.path === "/journal" && !again.menu && !again.sides, JSON.stringify({ pages, gear, side, again }));

  await js(`document.getElementById('account-btn')?.click() ?? document.querySelector('.account button').click()`); await sleep(300);
  const acct = await js(`[...document.querySelectorAll('#account-menu button')].map((b) => b.textContent.trim())`);
  check("T9 hesap menüsünde Profil, Kılavuz, Görünüm", ["Profil", "Kılavuz ?", "Görünüm"].every((t) => acct.includes(t)), JSON.stringify(acct));
  await js(`document.getElementById('guide-menu-btn').click()`); await sleep(1500);
  check("T10 Kılavuz açıldı", (await view()) === "view-guide", await view());

  const bar = await js(`(() => { const n = document.querySelector('.tabs'); const h = document.querySelector('header') || document.body.firstElementChild; return { help: !document.getElementById('help-btn').hidden, theme: !document.getElementById('theme-toggle').hidden, over: n.scrollWidth > n.clientWidth + 1 }; })()`);
  check("T11 üst çubuk sade ve taşmıyor", !bar.help && !bar.theme && !bar.over, JSON.stringify(bar));
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1200);
  await shot("v111_chart");
  const ver = await js(`fetch('/api/health').then((r) => r.json()).then((h) => h.version)`);
  check("T12 sürüm bildiriliyor", /^\d+\.\d+\.\d+$/.test(ver || ""), ver);
  // Errors carry a code beside the sentence; no connection says so in words.
  const errs = await js(`${b.MOD("core.js")}.then(async (C) => {
    const grab = (p) => p.then(() => null, (e) => ({ name: e.name, code: e.code, status: e.status, msg: e.message }));
    return { gone: await grab(C.api('/api/journal/999999999', { method: 'DELETE' })), net: await grab(C.api('http://127.0.0.1:1/x')) }; })`);
  check("T12b hatalar kodlu: olmayan kayıt not_found, bağlantı yok network ve Türkçe",
    errs.gone?.name === "ApiError" && errs.gone.code === "not_found" && errs.gone.status === 404 && !/^HTTP/.test(errs.gone.msg) && errs.net?.code === "network" && /Bağlantı kurulamadı/.test(errs.net.msg),
    JSON.stringify(errs));

  // The administrator's Sistem page: one table, a dot on every line. The
  // news lines depend on the network, so only the fixed groups are asked for.
  await js(`document.getElementById('account-btn').click()`); await sleep(300);
  await js(`document.getElementById('system-btn').click()`); await sleep(1500);
  const sys = await js(`(() => { const d = document.getElementById('sys-dialog'); const rows = [...d.querySelectorAll('tr[data-key]')];
    const state = (k) => d.querySelector('tr[data-key="' + k + '"]')?.dataset.state;
    return { open: d.open, groups: [...d.querySelectorAll('.sys-group th')].map((t) => t.textContent), rows: rows.length,
      dots: rows.filter((r) => r.querySelector('.sys-dot')).length, build: state('build'), poller: state('poller'), tg: state('telegram'),
      alerts: d.querySelector('tr[data-key="alerts"]')?.textContent, summary: document.getElementById('sys-summary').textContent }; })()`);
  const g = sys.groups.join();
  check("T12c Sistem: tek tablo, her satırda nokta; sürüm iyi, Telegram kapalı",
    sys.open && g.startsWith("Sunucu,Veri,Bildirim") && g.endsWith("Hesaplar") && sys.rows >= 10 && sys.dots === sys.rows &&
      sys.build === "ok" && sys.poller === "ok" && sys.tg === "off" && /kurulu/.test(sys.alerts || "") && /^\d+ iyi · \d+ uyarı · \d+ hata/.test(sys.summary),
    JSON.stringify(sys));
  await shot("system");
  await js(`document.getElementById('sys-close').click()`); await sleep(200);

  // The administrator's Kullanıcılar page: who came, and who came back.
  await js(`document.getElementById('account-btn').click()`); await sleep(200);
  await js(`document.getElementById('returns-btn').click()`); await sleep(800);
  const ret = await js(`(() => { const d = document.getElementById('ret-dialog'); const tr = d.querySelector('tbody tr');
    return { open: d.open, rows: d.querySelectorAll('tbody tr').length, cells: [...tr.children].map((c) => c.textContent), days: tr.querySelectorAll('.ret-days i').length,
      today: tr.querySelector('.ret-days i:last-child').className, over: d.scrollWidth - d.clientWidth, summary: document.getElementById('ret-summary').textContent }; })()`);
  check("T12d Kullanıcılar: hesap bugün burada, son 28 gün şeridi, özet yazıyor",
    ret.open && ret.rows >= 1 && ret.cells[2] === "bugün" && ret.cells[3] === "yönetici" && ret.days === 28 && ret.today === "on" && ret.over <= 0 && /örnek hesap son 7 günde \d+/.test(ret.summary), JSON.stringify(ret));
  await shot("returns");
  await js(`document.getElementById('ret-close').click()`); await sleep(200);

  // The price strip: on by default on a desktop, the favourites (or the
  // whole watchlist) with live prices; the star beside the symbol puts a
  // symbol on it; a click opens one; the account menu hides it.
  await js(`document.querySelector('.tab[data-group="chart"]').click()`); await sleep(1500);
  const strip = () => js(`(() => { const t = document.getElementById('ticker'); const items = [...t.querySelectorAll('.tk-item')];
    return { on: document.body.classList.contains('ticker-on') && !t.hidden && t.getBoundingClientRect().height > 20,
      label: document.getElementById('ticker-favs-label').textContent, syms: items.map((i) => i.dataset.symbol),
      priced: items.filter((i) => /\\d/.test(i.querySelector('.tk-px').textContent)).length,
      fav: document.getElementById('chart-fav').getAttribute('aria-pressed') === 'true' ? '★' : '☆' }; })()`);
  await sleep(2500);
  const s1 = await strip();
  const wl = await js(`fetch('/api/watchlist').then((r) => r.json())`);
  const favs0 = wl.filter((w) => w.favorite).map((w) => w.symbol);
  const want0 = (favs0.length ? favs0 : wl.map((w) => w.symbol)).join();
  check("T21 fiyat şeridi açık; favoriler ya da izleme listesi, fiyatlı",
    s1.on && s1.syms.join() === want0 && s1.priced === s1.syms.length && s1.label === (favs0.length ? "Favoriler" : "İzleme listesi"),
    JSON.stringify({ ...s1, want0 }));

  // Star the symbol on the chart: it joins the favourites on the strip.
  const chartSym = await js(`${b.MOD("chart.js")}.then((c) => c.chartState().symbol)`);
  const wasFav = favs0.includes(chartSym);
  if (wasFav) { await js(`document.getElementById('chart-fav').click()`); await sleep(1200); }
  await js(`document.getElementById('chart-fav').click()`); await sleep(1500);
  const s2 = await strip();
  check("T22 ★ sembolü favorilere ve şeride ekliyor", s2.fav === "★" && s2.label === "Favoriler" && s2.syms.includes(chartSym),
    JSON.stringify({ chartSym, ...s2 }));
  if (!wasFav) { await js(`document.getElementById('chart-fav').click()`); await sleep(1500); }
  const s3 = await strip();
  check("T22b ★ geri alınca eski hal", s3.syms.join() === want0 && s3.fav === (wasFav ? "★" : "☆"), JSON.stringify({ want0, ...s3 }));

  // A click on the strip opens that symbol, from another page too.
  const other = s3.syms.find((x) => x !== chartSym);
  if (other) {
    await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(1200);
    await js(`document.querySelector('#ticker .tk-item[data-symbol="${other}"]').click()`); await sleep(2500);
    const opened = await js(`${b.MOD("chart.js")}.then((c) => ({ sym: c.chartState().symbol, view: [...document.querySelectorAll('.view')].filter((v) => !v.hidden).map((v) => v.id).join() }))`);
    check("T23 şeritten tıklanan sembol grafikte açılıyor", opened.sym === other && opened.view === "view-chart", JSON.stringify({ other, ...opened }));
    await js(`${b.MOD("chart.js")}.then((c) => c.loadSymbol(${JSON.stringify(chartSym)}))`); await sleep(1500);
  }
  await shot("ticker");

  // Hidden from the account menu: the page takes the room back.
  const mainH = () => js(`Math.round(document.querySelector('main').getBoundingClientRect().height)`);
  const h1 = await mainH();
  await js(`document.getElementById('account-btn').click()`); await sleep(200);
  await js(`document.getElementById('ticker-menu-btn').click()`); await sleep(500);
  const tOff = await js(`({ hidden: document.getElementById('ticker').hidden, label: document.getElementById('ticker-menu-btn').textContent })`);
  const h2 = await mainH();
  await js(`document.getElementById('ticker-menu-btn').click()`); await sleep(300);
  await js(`document.body.click()`); await sleep(200);
  check("T24 menüden gizlenince sayfa yer kazanıyor, geri açılıyor", tOff.hidden && h2 > h1 && /göster/.test(tOff.label) && (await strip()).on,
    JSON.stringify({ ...tOff, h1, h2 }));

  // Privacy mode: ⌥P blurs the amounts (not the percentages), the top bar's
  // eye says it is on and turns it off, and a reload keeps it.
  await js(`document.querySelector('.tab[data-group="home"]').click()`); await sleep(1500);
  const blurOf = (sel) => `getComputedStyle(document.querySelector(${JSON.stringify(sel)})).filter`;
  await js(`document.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyP', key: 'π', altKey: true, bubbles: true }))`); await sleep(300);
  const on = await js(`({ fig: ${blurOf("#home-root .home-fig b")}, eye: !document.getElementById('privacy-btn').hidden, html: document.documentElement.classList.contains('privacy'), wl: getComputedStyle(document.querySelector('#home-watch .home-row') || document.body).filter })`);
  await js(`location.reload()`); await sleep(3500);
  const kept = await js(`document.documentElement.classList.contains('privacy')`);
  await js(`document.getElementById('privacy-btn').click()`); await sleep(300);
  const off = await js(`({ html: document.documentElement.classList.contains('privacy'), eye: !document.getElementById('privacy-btn').hidden })`);
  check("T12c ⌥P tutarları bulanıklaştırıyor, liste fiyatları kalıyor; yenilemede hatırlanıyor; göz kapatıyor",
    on.html && /blur/.test(on.fig) && on.eye && !/blur/.test(on.wl) && kept && !off.html && !off.eye, JSON.stringify({ on, kept, off }));

  // Every page has an address (a real path): back and forward move between
  // pages, a reload stays put, deep places open from their address, an old
  // #address still works, and signing in lands where a link pointed.
  const at = () => js(`({ path: location.pathname, hash: location.hash, view: [...document.querySelectorAll('.view')].filter((v) => !v.hidden).map((v) => v.id).join(), page: document.querySelector('.bk-tab.on')?.dataset.page || '' })`);
  const go = async (url, wait = 3500) => { await js(`location.assign(${JSON.stringify(url)})`); await sleep(wait); };
  await go("/pano");
  const a1 = await at();
  await js(`document.querySelector('.tab[data-group="book"]').click()`); await sleep(900);
  await js(`document.querySelector('.bk-tab[data-page="journal"]').click()`); await sleep(500);
  await js(`document.querySelector('#bk-mode [data-mode="list"]').click()`); await sleep(500);
  await js(`document.querySelector('.bk-tab[data-page="stats"]').click()`); await sleep(700);
  const a3 = await at();
  check("T13 yollar: /pano, /journal/istatistik", a1.path === "/pano" && a1.view === "view-home" && a3.path === "/journal/istatistik" && a3.page === "stats", JSON.stringify({ a1, a3 }));
  // Back walks the places: İstatistik, then the list (with the trade it
  // picked), then — the Journal's other steps replaced in place — Pano.
  await js(`history.back()`); await sleep(900);
  const b1 = await at();
  let b2 = b1;
  for (let i = 0; i < 3 && b2.path !== "/pano"; i++) { await js(`history.back()`); await sleep(900); b2 = await at(); }
  await js(`history.forward()`); await sleep(900);
  const f1 = await at();
  check("T14 geri: İstatistik → Liste → … → Pano; ileri: Journal", b1.path.startsWith("/journal/liste") && b1.page === "journal" && b2.view === "view-home" && b2.path === "/pano" && f1.view === "view-book",
    JSON.stringify({ b1, b2, f1 }));
  await go("/journal/istatistik");
  await js(`location.reload()`); await sleep(3500);
  const r1 = await at();
  check("T15 yolla yenileyince aynı sayfa", r1.view === "view-book" && r1.page === "stats" && r1.path === "/journal/istatistik", JSON.stringify(r1));

  await go("/journal/2026-11-05");
  const day = await js(`({ path: location.pathname, title: document.querySelector('#bk-body .cal-title')?.textContent || '' })`);
  check("T16 /journal/2026-11-05 o günün sayfası", day.path === "/journal/2026-11-05" && /5 Kasım 2026/.test(day.title), JSON.stringify(day));
  await go("/grafik/ETHUSDT/1h", 5000);
  const chart = await js(`${b.MOD("chart.js")}.then((C) => { const s = C.chartState(); return { sym: s.symbol, iv: s.interval, path: location.pathname }; })`);
  check("T17 /grafik/ETHUSDT/1h o sembol ve periyot", chart.sym === "binance:ETHUSDT" && chart.iv === "1h" && chart.path === "/grafik/ETHUSDT/1h", JSON.stringify(chart));
  await go("/grafik/EURUSD/1h", 5000);
  const pair = await js(`${b.MOD("chart.js")}.then((C) => { const s = C.chartState(); return { sym: s.symbol, path: location.pathname, name: document.getElementById('chart-symbol').textContent }; })`);
  check("T17b parite adresi sade: /grafik/EURUSD", pair.sym === "yahoo:EURUSD=X" && pair.path === "/grafik/EURUSD/1h" && pair.name === "EURUSD", JSON.stringify(pair));
  // until waits for the page to be ready rather than for a fixed time: a
  // fresh load of the app takes as long as it takes.
  const until = async (cond, ms = 8000) => { for (let t = 0; t < ms; t += 300) { try { if (await js(cond)) { await sleep(200); return; } } catch { /* the page is between documents */ } await sleep(300); } };
  await go("/kilavuz/demo-hesap", 300);
  await until(`!document.getElementById('view-guide').hidden && (document.getElementById('kilavuz-demo-hesap')?.getBoundingClientRect().top ?? 9999) < 300`);
  const guide = await js(`(() => { const s = document.getElementById('kilavuz-demo-hesap'); const r = s?.getBoundingClientRect(); return { path: location.pathname, view: !document.getElementById('view-guide').hidden, top: r ? Math.round(r.top) : null }; })()`);
  check("T18 /kilavuz/demo-hesap o bölümde", guide.view && guide.path === "/kilavuz/demo-hesap" && guide.top !== null && guide.top < 300, JSON.stringify(guide));
  await go("/#journal/istatistik", 500);
  await until(`location.pathname === '/journal/istatistik' && !!document.querySelector('.bk-tab.on')`, 40000);
  const legacy = await at();
  check("T19 eski #journal/istatistik yola çevrildi", legacy.path === "/journal/istatistik" && legacy.hash === "" && legacy.page === "stats", JSON.stringify({ ...legacy, dbg: await js(`({ body: (document.getElementById("bk-body")?.textContent || "").slice(0, 80), toast: document.getElementById("toast")?.textContent, tabs: [...document.querySelectorAll(".bk-tab")].map((t) => t.className).join("|") })`) }));
  // Seven pages opened in this tab, and the browser still has connections
  // to spare: on plain HTTP/1.1 it opens six to the server, one is this
  // page's stream, five requests at once must all get through. Kept by the
  // back/forward cache, the pages left behind held their streams open and
  // took every connection: the sign-out below then never left the browser.
  const spare = await js(`(async () => { const t0 = performance.now();
    const r = await Promise.race([Promise.all(Array.from({ length: 5 }, () => fetch('/api/auth/me', { cache: 'no-store' }).then((x) => x.status))), new Promise((res) => setTimeout(() => res('bekledi'), 4000))]);
    return { r, ms: Math.round(performance.now() - t0) }; })()`);
  check("T19b bırakılan sayfaların canlı akışı kapanıyor, bağlantılar boşta", Array.isArray(spare.r) && spare.r.every((s) => s === 200), JSON.stringify(spare));

  // Signing in goes where the link pointed, never to another site: signed
  // out through the form, and signed in straight on.
  const home = await js(`location.origin`);
  // Signing out ends the live stream, and the page then leaves for the
  // sign-in page on its own; that may cut the request's answer short.
  await js(`fetch('/api/auth/logout', { method: 'POST' }).then(() => 'out', () => 'left')`); await sleep(500);
  await go("/journal/istatistik", 2000);
  const toLogin = await js(`location.pathname + location.search`);
  // The sign-in page: its boxes one height, the password's eye shows and
  // hides what was typed.
  const signin = await js(`(() => { const e = document.getElementById('login-email'), p = document.getElementById('login-password'), eye = document.querySelector('.pw-eye');
    const h = [e, p].map((x) => Math.round(x.getBoundingClientRect().height)); eye.click(); const shown = p.type; eye.click();
    return { h, shown, back: p.type, tag: !!document.querySelector('.login-tag')?.textContent }; })()`);
  check("T20b giriş sayfası: kutular aynı yükseklikte, göz şifreyi gösterip gizliyor", signin.h[0] === signin.h[1] && signin.shown === "text" && signin.back === "password" && signin.tag, JSON.stringify(signin));
  await js(`(() => { document.getElementById('login-email').value = ${JSON.stringify(process.env.E2E_EMAIL || "")}; document.getElementById('login-password').value = ${JSON.stringify(process.env.E2E_PASSWORD || "")}; document.getElementById('login-submit').click(); })()`);
  await sleep(3500);
  const landed = await js(`location.pathname`);
  await go("/login?next=%2Fjournal%2Fbt-analiz", 3000);
  const signedIn = await js(`location.pathname`);
  await go("/login?next=%2F%2Fevil.example%2Fx", 3000);
  const evil = await js(`location.origin`);
  check("T20 girişe next ile gidilir, girişten sonra oraya dönülür; başka siteye gidilmez",
    toLogin === "/login?next=%2Fjournal%2Fistatistik" && landed === "/journal/istatistik" && signedIn === "/journal/bt-analiz" && evil === home,
    JSON.stringify({ toLogin, landed, signedIn, evil }));
} catch (err) {
  check("betik", false, err.message);
}
print(issues);
b.close();
