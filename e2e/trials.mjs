// e2e_trials: demos under a firm's rules, end to end — one started from the
// chart, lost to the day's limit and locked, started again, passed, carried to
// its next phase and left; the chooser between it and the free demo; what the
// Denemeler page and the Pano make of them; and one deleted from there.
import { open, tally, sleep, syntheticPrice } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ width: 1440, height: 900 });
const { js, shot, load, send, issues } = b;
const api = (path, opts = {}) => js(`fetch(${JSON.stringify(path)}, ${JSON.stringify({ headers: { "Content-Type": "application/json" }, ...opts })}).then(async (r) => ({ status: r.status, body: await r.json().catch(() => null) }))`);
const postJSON = (path, body) => api(path, { method: "POST", body: JSON.stringify(body) });
const view = async () => (await api("/api/demo")).body;
const until = async (ok, ms) => { let v; for (const end = Date.now() + ms; Date.now() < end; await sleep(700)) { v = await view(); if (ok(v)) return v; } return v; };
const text = (sel) => js(`(document.querySelector(${JSON.stringify(sel)})?.innerText || '').replace(/\\s+/g, ' ').trim()`);
const click = async (sel, wait = 900) => { await js(`document.querySelector(${JSON.stringify(sel)}).click()`); await sleep(wait); };

const SYM = "binance:BTCUSDT";
const ahead = (ms) => syntheticPrice("BTCUSDT", 90000, ms);

// tradeThat waits for the moment from which the market goes one way by enough,
// and deals so that it makes (or, against it, loses) amount: the lots come from
// the move, and the way there never gives back half of what the limit allows.
async function tradeThat(wins, amount, room) {
  let best = null;
  const now = Date.now() + 2000;
  for (let from = now; from < now + 60e3; from += 1000) {
    for (const up of [1, -1]) {
      let back = 0;
      for (let t = 3; t <= 90; t++) {
        const move = up * (ahead(from + t * 1000) - ahead(from));
        back = Math.min(back, move);
        const lots = amount / (move * 0.8);
        if (move >= 25 && -back * lots < room / 2) { if (!best || from + t * 1000 < best.end) best = { from, end: from + t * 1000, up, lots, move }; break; }
      }
    }
  }
  if (!best) throw new Error("önümüzdeki dakikada yeterli hareket yok");
  await sleep(Math.max(0, best.from - Date.now()));
  const long = (best.up > 0) === wins, v = await view(), lots = Number(best.lots.toFixed(2));
  const o = await postJSON("/api/demo/orders", { demo: v.account.id, symbol: SYM, side: long ? "long" : "short", type: "market", lots });
  if (wins && o.status === 200) {
    const px = o.body.entry + (long ? 1 : -1) * amount / lots;
    await postJSON(`/api/demo/positions/${o.body.id}`, { stop: 0, target: +px.toFixed(2) });
  }
  return o;
}

try {
  await load(SYM, "15m", 5000);
  await js(`localStorage.setItem('demo.on','0')`);
  let v = await view();
  for (const p of v.positions) await postJSON(`/api/demo/positions/${p.id}/close`, {});
  await postJSON("/api/demo/reset", { balance: 100000 });
  if (await js(`document.getElementById('demo-quick').hidden`)) await click("#btn-demo", 1500);
  const near = await js(`fetch('/api/quote?symbol=${SYM}').then((r) => r.json()).then((q) => q.price)`).catch(() => 0);
  const told = Math.abs((near || 0) - ahead(Date.now()));
  check("T0 yapay fiyat testin hesabıyla aynı", near > 0 ? told < 60 : true, `${near} / ${ahead(Date.now()).toFixed(2)}`);
  check("T1 serbest demo: seçici ve limit yok, Sıfırla var", await js(`document.getElementById('dd-demo').hidden && document.getElementById('dd-trial').hidden && document.getElementById('dd-reset').textContent === 'Sıfırla'`));

  // A new demo, by firm, programme and size.
  await click("#dd-new", 1500);
  const pick = (sel, val) => js(`(() => { const s = document.querySelector('#demo-new ${sel}'); s.value = ${JSON.stringify(val)}; s.dispatchEvent(new Event('change', { bubbles: true })); return s.value; })()`);
  const empty = await js(`({ off: document.querySelector('#demo-new button.primary').disabled, own: !!document.querySelector('#demo-new option[value="own"]') })`);
  check("T2 boyut seçilmeden başlamıyor, elle kural girişi yok", empty.off && !empty.own, JSON.stringify(empty));
  await pick(".pp-firm", "Maven Trading"); await pick(".pp-program", "3-Step"); await sleep(200);
  await js(`[...document.querySelectorAll('#demo-new [aria-label="Boyut"] button')].find((x) => /^2K/.test(x.textContent)).click()`); await sleep(200);
  await shot("trials_new");
  await click("#demo-new button.primary", 1800);
  v = await view();
  check("T3 demo firmanın kurallarıyla başladı", v.account.name === "Maven Trading 3-Step 2K · Faz 1" && v.account.balance === 2000 && v.trial?.dayFloor === 1960 && v.trial?.maxFloor === 1940, JSON.stringify(v.account).slice(0, 200));
  // One bar from the balance that ends the demo to the one that passes it, the
  // start on it and today's own limit as a tick; what is left of each is its tip.
  const bars = await text("#dd-trial"), said = await js(`(() => { const n = document.querySelector('#dd-trial .standing'); return { tip: n.querySelector('b').title.replace(/\\s+/g, ' '), day: !!n.querySelector('.stand > u') }; })()`);
  check("T4 bölmede tek çubuk: taban, başlangıç, hedef; kalanlar ipucunda", /^0\.00 \$ 1,940 2,000 2,060/.test(bars) && said.day
    && /Günlük limite kalan: 40\.00 \$ \(yenilenme \d\d:\d\d\) Toplam limite kalan: 60\.00 \$ Hedefe kalan: 60\.00 \$/.test(said.tip), JSON.stringify({ bars, said }));
  const up = await js(`({ left: document.querySelector('#guard-pill .gp-val')?.textContent, label: document.querySelector('#guard-pill .gp-label')?.textContent })`);
  check("T4b üst çubuktaki kalan, demonunki", up.left === "40.00" && up.label === "demo günlük", JSON.stringify(up));
  check("T5 seçicide iki demo, düğme Bırak", await js(`!document.getElementById('dd-demo').hidden && document.getElementById('dd-demo').options.length === 2 && document.getElementById('dd-reset').textContent === 'Bırak'`));

  // Lost to the day's limit: closed, locked and said.
  await postJSON("/api/demo/fees", { fees: "none" });
  const lost = await tradeThat(false, 60, 1000);
  check("T6 işlem o demoya açıldı", lost.status === 200 && lost.body.demo === v.account.id, JSON.stringify(lost.body).slice(0, 160));
  v = await until((x) => x.account.state !== "open", 120e3); await sleep(1500);
  check("T7 günlük limit aşılınca kaldı, pozisyonu kapandı", v.account.state === "failed" && v.account.reason === "daily" && v.positions.length === 0 && v.account.balance < 1960, JSON.stringify(v.account).slice(0, 260));
  const over = { box: await text("#dd-trial"), sell: await js(`document.getElementById('dq-sell').disabled && document.getElementById('dq-buy').disabled`), why: await js(`document.getElementById('dq-buy').title`) };
  check("T8 bölmede Kaldı, AL/SAT kapalı", /^Kaldı −\d/.test(over.box) && /Günlük zarar limiti doldu/.test(over.box) && over.sell && /yeni demo başlat/.test(over.why), JSON.stringify(over));
  const refused = await postJSON("/api/demo/orders", { demo: v.account.id, symbol: SYM, side: "long", type: "market", lots: 0.01 });
  check("T9 sunucu da işlem almıyor", refused.status === 400 && /yeni demo başlat/.test(refused.body?.error || ""), JSON.stringify(refused.body));
  await shot("trials_failed");

  // Again from the first phase, and this time it passes.
  await js(`(() => { const x = [...document.querySelectorAll('#dd-trial button')].find((x) => x.textContent === 'Baştan başla'); x.click(); x.click(); })()`); await sleep(1800);
  v = await view();
  check("T10 iki kez basılınca bir kez baştan başladı", v.account.name === "Maven Trading 3-Step 2K · Faz 1 #2" && v.account.state === "open" && v.account.balance === 2000
    && v.demos.filter((d) => d.state === "open").length === 2, JSON.stringify(v.demos).slice(0, 260));
  check("T11 AL/SAT açık", await js(`!document.getElementById('dq-sell').disabled && !document.getElementById('dq-buy').disabled`));
  await postJSON("/api/demo/fees", { fees: "none" });
  const won = await tradeThat(true, 61, 38);
  v = await until((x) => x.account.state !== "open", 150e3); await sleep(1500);
  check("T12 hedef tamamlanınca geçti", won.status === 200 && v.account.state === "passed" && v.account.balance >= 2060 && v.trial?.next === "Faz 2", JSON.stringify(v.account).slice(0, 260));
  const good = await text("#dd-trial");
  const tally = await text("#dd-trials");
  check("T13 bölmede Geçti ve sıradaki aşama, altında sayılar", /^Geçti \+\d/.test(good) && /Faz 2 aşamasını başlat/.test(good) && tally === "1 geçti · 1 kaldı ›", `${good} | ${tally}`);
  await shot("trials_passed");
  await js(`[...document.querySelectorAll('#dd-trial button')].find((x) => /aşamasını başlat/.test(x.textContent)).click()`); await sleep(1800);
  v = await view();
  check("T14 Faz 2 temiz bakiyeyle başladı", v.account.name === "Maven Trading 3-Step 2K · Faz 2" && v.account.balance === 2000 && !v.account.price, JSON.stringify(v.account).slice(0, 200));

  // The free demo is a choice away.
  const free = v.demos.find((d) => d.name === "Demo").id;
  await js(`(() => { const s = document.getElementById('dd-demo'); s.value = '${free}'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(1200);
  v = await view();
  check("T15 seçilen demo öne geçti", v.account.id === free && await js(`document.getElementById('dd-trial').hidden`), String(v.account.name));

  // What they say together.
  await send("Page.navigate", { url: `${process.env.E2E_BASE || "http://127.0.0.1:18750"}/journal/denemeler` }); await sleep(3500);
  const page = await js(`({ tiles: [...document.querySelectorAll('#tr-kpis .bk-kpi')].map((n) => n.innerText.replace(/\\s+/g, ' ')), rows: document.querySelectorAll('.tr-row').length,
    chips: [...document.querySelectorAll('.tr-row .bk-flag')].map((n) => n.textContent), firm: document.querySelector('#tr-firms tbody')?.innerText.replace(/\\s+/g, ' '), why: document.querySelector('#tr-why')?.innerText.replace(/\\s+/g, ' '),
    say: document.querySelector('.tr-say')?.textContent, few: ((h) => h?.title || h?.dataset.tip)(document.querySelector('#tr-sides h3')), filter: document.getElementById('bk-accounts').hidden, tab: document.querySelector('.bk-tab.on')?.textContent })`);
  check("T16 sayfa: üç deneme, durumlarıyla", page.tab === "Denemeler" && page.rows === 3 && page.chips.join() === "sürüyor,geçti,kaldı" && page.filter, JSON.stringify(page.chips));
  check("T17 rakamlar", /^Geçen 1 1?/.test(page.tiles[0]) && /2 biten denemeden/.test(page.tiles[0]) && /^Kalan 1 1 günlük limitten/.test(page.tiles[1]) && /^Süren 1/.test(page.tiles[2]) && /^Gerçekte ödeyeceğin \d+ [$€]/.test(page.tiles[3]), JSON.stringify(page.tiles));
  check("T18 firma bazında ve neden", /^Maven Trading 1 1 1 /.test(page.firm || "") && /Günlük zarar limiti 1/.test(page.why || "") && /BTCUSDT/.test(page.why || ""), `${page.firm} | ${page.why}`);
  check("T19 az denemeyle hüküm vermiyor", !page.say && /en az 3 biten deneme/.test(page.few || ""), `${page.say} | ${page.few}`);
  await shot("trials_page");
  await js(`[...document.querySelectorAll('.tr-row')][2].querySelector('button').click()`); await sleep(1500);
  const led = await js(`({ at: location.pathname, filter: document.querySelector('#bk-accounts .on')?.dataset.account, tabs: [...document.querySelectorAll('.bk-acct')].map((b) => [b.dataset.state || '', b.innerText.replace(/\\s+/g, ' ').trim(), b.querySelector('.stand')?.className || ''].join(' ').trim()), rows: document.querySelectorAll('#bk-list-body tr.bk-row').length })`);
  check("T20 İşlemleri, Journal'da o demoyu açtı", /^\/journal\/liste/.test(led.at) && led.filter === "Maven Trading 3-Step 2K · Faz 1" && led.rows === 1, JSON.stringify(led));
  check("T20b her demonun kendi Journal'ı, başta toplam", /^Toplam \d+ işlem/.test(led.tabs[0]) && led.tabs.some((x) => /^passed Maven Trading 3-Step 2K · Faz 1 #2 \+.* stand mini pos$/.test(x)) && led.tabs.some((x) => /^failed Maven Trading 3-Step 2K · Faz 1 −.* stand mini neg$/.test(x)) && led.tabs.some((x) => /^open Maven Trading 3-Step 2K · Faz 2 .*stand mini/.test(x)), JSON.stringify(led.tabs));
  // Its statistics end where the demo did, by the limit it failed.
  await click('.bk-tab[data-page="stats"]', 1200);
  const end = (await api("/api/demo/trials")).body.find((t) => t.state === "failed");
  const own = await js(`(() => { const kv = (k) => [...document.querySelectorAll('.bk-kv')].find((x) => x.firstChild.textContent === k)?.querySelector('b').textContent || ''; return { balance: kv('Güncel bakiye'), how: kv('Durum'), left: kv('Kâr hedefi / kalan') }; })()`);
  check("T20c İstatistik'te bakiye ve sonuç demonun kendisinden, kalan yazmıyor", own.balance.replace(/[^\d.]/g, "") === (2000 + end.pnl).toFixed(2) && own.how === "Günlük limit aşıldı" && !own.left, JSON.stringify({ own, pnl: end.pnl }));

  // On a phone nothing sticks out, and the page says where the demo stands above
  // its positions.
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await click('.bk-tab[data-page="trials"]', 1500);
  const wide = await js(`({ page: document.documentElement.scrollWidth, over: [...document.querySelectorAll('#bk-body *')].filter((n) => n.getBoundingClientRect().right > 391 && !n.closest('.bk-wide, svg')).slice(0, 3).map((n) => n.className || n.tagName) })`);
  check("T21 telefonda taşma yok", wide.page <= 390 && !wide.over.length, JSON.stringify(wide));
  await shot("trials_phone");
  await js(`document.querySelector('.mn-btn[data-group="positions"]').click()`); await sleep(1500);
  const choose = async (name) => {
    await js(`document.querySelector('.pz-account').click()`); await sleep(500);
    const list = await js(`[...document.querySelectorAll('#sp-account .pz-demo')].map((x) => x.innerText.replace(/\\s+/g, ' '))`);
    await js(`[...document.querySelectorAll('#sp-account .pz-demo')].find((x) => x.textContent.includes(${JSON.stringify(name)})).click()`); await sleep(1300);
    return list;
  };
  const demos = await choose("Faz 2");
  // The page's name is read whole beside the largest figures the bar holds.
  const cut = [];
  for (const w of [360, 390]) {
    await send("Emulation.setDeviceMetricsOverride", { width: w, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(300);
    const by = await js(`(() => { document.querySelector('#guard-pill .gp-val').textContent = '5,000.00'; const c = document.querySelector('.cal-pill .cp-about'); if (c) c.textContent = '~23 sa'; const t = document.getElementById('m-title'); return t.scrollWidth - t.clientWidth; })()`);
    if (by > 0) cut.push(`${w}: ${by}`);
  }
  check("T21a dar ekranda sayfanın adı kısalmıyor", !cut.length, cut.join(" "));
  const poz = await js(`(() => { const say = (n) => n.innerText.replace(/\\s+/g, ' ').trim(), t = document.getElementById('m-title'); return { whose: say(document.querySelector('.pz-whose')), limits: [...document.querySelectorAll('.pz-limits .standing')].map(say),
    list: Math.round(document.querySelector('.pz-tabs').getBoundingClientRect().bottom), sheet: !document.getElementById('side-panel').hidden, title: t.scrollWidth <= t.clientWidth + 1,
    over: [...document.querySelectorAll('#view-positions *')].filter((n) => n.getBoundingClientRect().right > innerWidth + 1).length }; })()`);
  check("T21b telefonda sayfa: demo adından seçiliyor, limitler tek çubukta, başlık kesilmiyor, işlemler ekranın yarısında başlıyor, taşma yok",
    demos.some((x) => /^Serbest demo/.test(x)) && /^Net değer · .*Faz 2$/.test(poz.whose) && poz.limits.length === 1
    && /^0\.00 \$ 1,\d{3} (2,000 )?2,\d{3}( |$)/.test(poz.limits[0])
    && poz.list < 480 && !poz.sheet && poz.title && !poz.over, JSON.stringify({ demos, poz }));
  // One account stands in one place, on every page that draws it: the same bar on
  // the page, on Pano and in the pane. The pill's is what is left of the nearer
  // limit, full while nothing is lost.
  const bars2 = (within) => js(`[...document.querySelectorAll('${within} .stand:not(.mini)')].filter((n) => n.getClientRects().length).map((n) => ['--a', '--b', '--s', '--d'].map((k) => n.style.getPropertyValue(k)).join(' '))`);
  const onPage = await bars2(".pz-limits");
  await js(`document.querySelector('.mn-btn[data-group="home"]').click()`); await sleep(2500);
  const onPano = await bars2(".hp-list"), onPill = await js(`document.querySelector('#guard-pill .meter').style.getPropertyValue('--left')`);
  await send("Emulation.setDeviceMetricsOverride", { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false }); await sleep(500);
  await js(`import('@/demo.js').then((m) => m.openDemo())`); await sleep(1500);
  const onPane = await bars2("#dd-trial");
  const [from, to, line, today] = (onPage[0] || "").split(" ").map(parseFloat);
  check("T21c hesabın yeri her sayfada aynı çubuk: başlangıçta durur, günlük limit işareti tabanla arasında",
    onPage.length === 1 && from === to && to === line && today > 0 && today < line && onPano.join() === onPage.join() && onPane.join() === onPage.join() && onPill === "100.0%", JSON.stringify({ onPage, onPano, onPane, onPill }));
  await js(`import('@/sidebar.js').then((m) => m.setPane(''))`);
  await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await js(`document.querySelector('.mn-btn[data-group="positions"]').click()`); await sleep(1500);
  await shot("trials_phone_page");
  await choose("Serbest demo");
  await send("Emulation.clearDeviceMetricsOverride");
  // The Pano names them; the running one can be left without a result.
  await send("Page.navigate", { url: `${process.env.E2E_BASE || "http://127.0.0.1:18750"}/pano` }); await sleep(3500);
  const pano = await js(`['.home-hero', ...['Açık pozisyonlar', 'Son işlemler']].map((x) => (x[0] === '.' ? document.querySelector(x) : [...document.querySelectorAll('.home-card')].find((c) => c.querySelector('h3').textContent === x))?.innerText.replace(/\\s+/g, ' ')).join(' | ')`);
  check("T22 Pano'da öteki demo ve sayılar da var", /Serbest demo/.test(pano || "") && /Maven Trading 3-Step 2K · Faz 2/.test(pano || "") && /Denemeler 1 geçti · 1 kaldı/.test(pano || ""), pano);
  await shot("trials_pano");
  await js(`[...document.querySelectorAll('.home-card .home-link')].find((x) => /Faz 2/.test(x.textContent)).click()`); await sleep(3000);
  const there = await js(`({ open: !document.getElementById('demo-dock').hidden, demo: document.getElementById('dd-demo').selectedOptions[0]?.textContent, bars: !document.getElementById('dd-trial').hidden })`);
  check("T23 Pano'dan o demoya, bölmede de o", there.open && there.demo === "Maven Trading 3-Step 2K · Faz 2" && there.bars, JSON.stringify(there));
  await click("#dd-reset", 600);
  const asked = await text(".ask-dlg[open]");
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`); await sleep(1500);
  v = await view();
  check("T24 işlemsiz deneme sorulup silindi, serbest demo önde", /bırakılsın mı/.test(asked) && /silinir/.test(asked) && v.account.id === free && v.demos.length === 1
    && await js(`document.getElementById('dd-demo').hidden && document.getElementById('dd-trial').hidden`), `${asked} | ${v.account.name}`);
  // Trades made in the free demo are counted into a firm's evaluation: the one
  // that makes the target passes it, and what is open after goes on in the next.
  await postJSON("/api/demo/reset", { balance: 2000 }); await postJSON("/api/demo/fees", { fees: "none" }); await js(`location.reload()`); await sleep(5000);
  const plain = await tradeThat(true, 62, 1000);
  v = await until((x) => x.positions.length === 0 && x.history.length === 1, 150e3);
  const after = await postJSON("/api/demo/orders", { symbol: SYM, side: "long", type: "market", lots: 0.001 }); await sleep(1500);
  await click("#dd-new", 1500);
  await pick(".pp-firm", "Maven Trading"); await pick(".pp-program", "3-Step"); await sleep(200);
  const box = async (size) => { await js(`[...document.querySelectorAll('#demo-new [aria-label="Boyut"] button')].find((x) => x.textContent.startsWith('${size}')).click()`); await sleep(200); return js(`(() => { const n = document.querySelector('#demo-new .check-line'); return n.hidden ? '' : n.innerText.replace(/\\s+/g, ' '); })()`); };
  const other = await box("5K"), same = await box("2K");
  await shot("trials_count");
  await js(`document.getElementById('dn-count').click()`);
  await click("#demo-new button.primary", 2000);
  v = await view();
  const books = Object.entries(v.books).map(([n, x]) => `${n}: ${x.state}`);
  check("T26 serbest demodaki işlemler sayıldı: geçen deneme ayrıldı, açık işlem yenisinde", plain.status === 200 && after.status === 200 && other === "" && /Serbest demomdaki 2 işlemi/.test(same)
    && v.account.name === "Maven Trading 3-Step 2K · Faz 1 #4" && v.account.balance === 2000 && v.positions.length === 1 && v.books["Maven Trading 3-Step 2K · Faz 1 #3"]?.state === "passed" && !v.demos.some((d) => d.name === "Demo"),
    JSON.stringify({ other, same, name: v.account.name, books }));

  // With a trade open the top bar, its panel, the account's worth, its limits
  // and the demo's card say one thing and go on with the price, each figure
  // where it stands: one replaced under the pointer loses its tip and its press.
  await postJSON("/api/demo/orders", { symbol: SYM, side: "long", type: "market", lots: 0.05 });
  await send("Page.navigate", { url: `${process.env.E2E_BASE || "http://127.0.0.1:18750"}/pano` }); await sleep(4000);
  await click("#guard-pill", 600);
  const says = () => js(`(() => {
    const card = (t) => [...document.querySelectorAll('.home-card')].find((c) => c.querySelector('h3').textContent === t);
    const fig = (box, t) => [...box.querySelectorAll('.home-fig')].find((x) => x.querySelector('span').textContent === t).querySelector('b');
    const at = window.kept ||= { worth: document.querySelector('.hh-value'), open: fig(document.querySelector('.home-hero'), 'Açık K/Z'),
      made: card('Prop hesabı').querySelector('.standing > b'), panel: document.querySelector('#guard-pop .st-worth'), room: document.querySelector('#guard-pop .guard-end > b'),
      left: fig(document.querySelector('.home-hero'), 'Hedefe kalan'), toGo: document.querySelectorAll('#guard-pop .guard-end > b')[1] };
    const num = (n) => parseFloat(n.textContent.replace('−', '-').replace(/[^\\d.-]/g, ''));
    return { ...Object.fromEntries(Object.entries(at).map(([k, n]) => [k, num(n)])), rows: [...card('Açık pozisyonlar').querySelectorAll('.home-row')].filter((r) => r.querySelector('.home-side')).reduce((sum, r) => sum + num(r.querySelector('b.home-num')), 0), bar: num(document.querySelector('#guard-pill .gp-val')), standing: Object.values(at).every((n) => n.isConnected), tip: at.room.title };
  })()`);
  const { trial: { dayFloor: floor, progress: { target } }, account: { start } } = await view(), same2 = (...x) => x.every((n) => Math.abs(n - x[0]) < 0.016), opened = await says();
  const agree = (x) => x.worth !== opened.worth && same2(x.worth, x.panel) && Math.abs(x.open - x.rows) < 0.03 && same2(x.bar, x.room, x.worth - floor) && same2(x.made, x.worth - start) && same2(x.left, x.toGo, start + target - x.worth);
  let now = opened;
  for (let i = 0; i < 40 && !agree(now); i++) { await sleep(250); now = await says(); }
  check("T27 açık işlemde üst çubuk, panel ve Pano aynı sayıyı söylüyor (hedefe kalan da), fiyatla birlikte ve yerinde", agree(now) && now.standing
    && now.tip.includes(`− ${floor.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`), JSON.stringify({ floor, opened, now }));
  // One bar and two sentences; the rest is a list under them.
  const words = await js(`(() => { const say = (n) => n.innerText.replace(/\\s+/g, ' ').trim(), pop = document.getElementById('guard-pop');
    return { ends: [...pop.querySelectorAll('.guard-end')].map(say), rows: [...pop.querySelectorAll('.guard-rows > .gr')].map(say), bars: pop.querySelectorAll('.stand').length, meters: pop.querySelectorAll('.meter').length }; })()`);
  check("T27a panelde tek çubuk ve iki cümle: ne kaybedersen kalırsın, ne kazanırsan geçersin", words.bars === 1 && words.meters === 0 && /^[\d.,]+ \$ kaybedersen kalırsın günlük limit, yenilenme \d\d:\d\d$/.test(words.ends[0]) && /^[\d.,]+ \$ kazanırsan geçersin açık işlemler kapanınca sayılır$/.test(words.ends[1])
    && /stopu yok/.test(words.rows[0]) && /^Toplam limite kalan [\d.,]+ \$$/.test(words.rows[1]), JSON.stringify(words));
  await shot("trials_live");
  // The day by the hour: from midnight, or from when the demo began, to now, what is
  // open weighed all along.
  await js(`document.querySelector('.tab[data-view="home"]').click()`); await sleep(1500);
  await js(`document.querySelector('.hh-ranges [data-range="day"]').click()`); await sleep(1500);
  const hours = await js(`(async () => { const root = document.querySelector('.hh-line svg'), r = root.getBoundingClientRect(), hit = root.querySelector('.bc-hit');
    hit.dispatchEvent(new PointerEvent('pointermove', { clientX: r.right - 4, clientY: r.top + 30, bubbles: true })); const tip = document.querySelector('.hh-line .bc-tip').textContent;
    const pts = root.querySelector('.bl-line').getAttribute('points').split(' ').map((p) => p.split(',').map(Number));
    return { on: document.querySelector('.hh-ranges [aria-pressed="true"]').textContent, n: pts.length, forward: pts.every((p, i) => !i || p[0] >= pts[i - 1][0]), wide: pts.at(-1)[0] - pts[0][0] > r.width * 0.9,
      ticks: [...root.querySelectorAll('.bc-tick:not(.bl-name)')].map((t) => t.textContent), name: root.querySelector('.bl-name').textContent, tip, said: root.getAttribute('aria-label'), sent: (await (await fetch('/api/demo/day')).json()).points.length }; })()`);
  check("T27b Pano'da Gün: bakiye saat saat, son nokta şu anki net değer", hours.on === "Gün" && hours.n >= 2 && hours.n === hours.sent + 1 && hours.forward && hours.wide && hours.ticks.length === 2 && hours.ticks.every((t) => /^\d\d:\d\d$/.test(t))
    && /^Gün başı /.test(hours.name) && /Net değer/.test(hours.tip) && /^Bugün /.test(hours.said), JSON.stringify(hours));
  await shot("pano_day");
  await js(`localStorage.removeItem('home.range')`);
  // A firm deals in some markets only: what it has not is refused by the server, and
  // the buttons and the ticket say so before it is asked.
  for (const p of (await view()).positions) await postJSON(`/api/demo/positions/${p.id}/close`, {});
  await postJSON("/api/demo/leave", { id: (await view()).account.id });
  await js(`import('@/demotrials.js').then((m) => m.openNew())`); await sleep(1500);
  const picked = await js(`(async () => { const wait = (ms) => new Promise((r) => setTimeout(r, ms)), root = document.querySelector('dialog[open]');
    for (const [cls, v] of [['pp-firm', 'Breakout'], ['pp-program', '1-Step Classic']]) { const n = root.querySelector('.' + cls); n.value = v; n.dispatchEvent(new Event('change')); await wait(200); }
    [...root.querySelectorAll('[aria-label="Boyut"] button')][0].click(); await wait(200);
    const note = root.querySelector('.pp-note').textContent; [...root.querySelectorAll('button')].find((n) => /Başlat/.test(n.textContent)).click(); await wait(1500);
    return { note, open: !!document.querySelector('dialog[open]') }; })()`);
  const firm = (await view()).account.rules?.firm;
  await js(`document.querySelector('.tab[data-view="chart"]').click()`); await load("yahoo:EURUSD=X", "15m"); await sleep(1500);
  const euro = await js(`({ off: document.getElementById('dq-buy').disabled, why: document.getElementById('dq-buy').title || document.getElementById('dq-buy').dataset.tip })`);
  const refusedOrder = await postJSON("/api/demo/orders", { symbol: "yahoo:EURUSD=X", side: "long", type: "limit", lots: 0.1, price: 0.5 });
  await shot("trials_refused");
  await load(SYM, "15m"); await sleep(1500);
  const coin = await js(`({ off: document.getElementById('dq-buy').disabled, why: document.getElementById('dq-buy').title || document.getElementById('dq-buy').dataset.tip })`);
  check("T28 Breakout demosunda forex açılmıyor, nedeni düğmede; kripto açılıyor; firmanın notu piyasalarını yazıyor",
    firm === "Breakout" && /forex yokmetal XAUUSD, XAGUSD, COPPERenerji USOIL, UKOIL, NATGASendeks NAS100, US500kripto \d+/.test(picked.note) && euro.off && euro.why === "Breakout hesabında forex yok"
    && refusedOrder.status === 400 && /Breakout hesabında forex yok/.test(JSON.stringify(refusedOrder.body)) && !coin.off, JSON.stringify({ firm, picked, euro, refusedOrder, coin }));
  // A failed one is deleted from its row, once asked, and nothing counts it any more;
  // the one still running has no such button.
  await send("Page.navigate", { url: `${process.env.E2E_BASE || "http://127.0.0.1:18750"}/journal/denemeler` }); await sleep(3000);
  const row = (name) => `[...document.querySelectorAll('.tr-row')].find((r) => r.querySelector('.tr-name b').textContent === ${JSON.stringify(name)})`;
  const junk = "Maven Trading 3-Step 2K · Faz 1", was = await view(), list = (await api("/api/demo/trials")).body, running = list.find((t) => t.state === "open").name;
  const before = { rows: await js(`document.querySelectorAll('.tr-row').length`), sil: await js(`!!${row(junk)}.querySelector('.tr-del')`), open: await js(`!!${row(running)}.querySelector('.tr-del')`) };
  await js(`${row(junk)}.querySelector('.tr-del').click()`); await sleep(500);
  const q = await text(".ask-dlg[open]");
  await shot("trials_delete");
  await js(`document.querySelector('.ask-dlg button[value="cancel"]').click()`); await sleep(500);
  const stayed = await js(`!!${row(junk)}`) && (await api("/api/demo/trials")).body.length === list.length;
  await js(`${row(junk)}.querySelector('.tr-del').click()`); await sleep(400);
  await js(`document.querySelector('.ask-dlg button[value="ok"]').click()`); await sleep(1800);
  v = await view();
  const left = { rows: await js(`document.querySelectorAll('.tr-row').length`), there: await js(`!!${row(junk)}`), book: (await api("/api/journal")).body.filter((t) => t.account === junk).length };
  await js(`import('@/core.js').then((m) => m.goTo('/journal'))`); await sleep(1500);
  const sums = await js(`(() => { const num = (n) => Number((n?.textContent || '0').replace('−', '-').replace(/[^\\d.-]/g, '')); const tabs = [...document.querySelectorAll('.bk-acct')]; return { names: tabs.map((b) => b.dataset.account), total: num(tabs[0].querySelector('[data-money]')), rest: tabs.slice(1).reduce((s, b) => s + num(b.querySelector('[data-money]')), 0) }; })()`);
  check("T29 kalan deneme sorulup silindi: Denemeler, Journal ve sayılarda yok, toplam kalanların toplamı; sürende Sil yok",
    before.sil && !before.open && /silinsin mi/.test(q) && /1 işlemi ve notlarıyla/.test(q) && /Geri alınamaz/.test(q) && stayed && left.rows === before.rows - 1 && !left.there && left.book === 0
    && v.failed === was.failed - 1 && v.passed === was.passed && !sums.names.includes(junk) && Math.abs(sums.total - sums.rest) < 0.02, JSON.stringify({ before, q, stayed, left, sums, failed: [was.failed, v.failed] }));
  // The suites after this one find a free demo, as it did.
  for (const p of (await view()).positions) await postJSON(`/api/demo/positions/${p.id}/close`, {});
  await postJSON("/api/demo/leave", { id: (await view()).account.id }); await postJSON("/api/demo/reset", { balance: 100000 });

  check("T25 konsolda hata yok", issues.filter((x) => !/^http 400|status of 400|favicon/.test(x)).length === 0, JSON.stringify(issues.slice(0, 4)));
} catch (e) {
  check("beklenmedik hata", false, e.stack || String(e));
  await shot("trials_error").catch(() => {});
}
print(issues);
b.close();
process.exit(0);
