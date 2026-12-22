// End-to-end check of the Haberler page's list: it says it is loading, comes
// in pages of 100 as its end scrolls into view, keeps its length when the same
// filter refreshes, and a source whose count stopped growing says why. The
// test server has no network, so the page's own fetch of /api/news* is
// answered from 250 made-up headlines, each pair in one millisecond so that a
// page can end inside a run published together.
import { open, tally, sleep } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ theme: "grafit", port: 19301, width: 1280, height: 800 });
const { js, issues, shot } = b;

const STUB = `(() => {
  const real = window.fetch.bind(window);
  const t0 = Date.parse('2026-12-14T12:00:00Z');
  const all = Array.from({ length: 250 }, (_, i) => ({ id: 'n' + String(1000 - i).padStart(4, '0'), source: i % 2 ? 'Ajans A' : 'Ajans B',
    title: 'Başlık ' + i, url: 'https://news.example/' + i, summary: '', symbols: [],
    published: new Date(t0 - Math.floor(i / 2) * 60000).toISOString(), fetched: new Date(t0).toISOString(), favorite: false }));
  const sources = [
    { name: 'Ajans A', url: 'https://a.example/rss', category: 'makro', tier: 'ajans', enabled: true, count: 125 },
    { name: 'Ajans B', url: 'https://b.example/rss', category: 'makro', tier: 'ajans', enabled: true, count: 125 },
    { name: 'FXStreet', url: 'https://www.fxstreet.com/rss/news', category: 'forex', tier: 'masa', enabled: false, count: 0 },
    { name: 'Kapalı Kapı', url: 'https://c.example/rss', category: 'makro', tier: 'ajans', enabled: true, refused: true, count: 0 },
  ];
  const json = (v) => new Response(JSON.stringify(v), { status: 200, headers: { 'Content-Type': 'application/json' } });
  window.__news = { asked: [], delay: 0 };
  window.fetch = async (input, init) => {
    const u = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (u.pathname === '/api/news/sources') return json(sources);
    if (u.pathname === '/api/news/trending') return json([]);
    if (u.pathname === '/api/news/refresh') return json({ added: 0 });
    if (u.pathname !== '/api/news') return real(input, init);
    const p = u.searchParams;
    window.__news.asked.push({ limit: +p.get('limit'), before: p.get('before'), id: p.get('before_id') });
    const names = (p.get('sources') || '').split(',');
    let list = all.filter((it) => names.includes(it.source));
    if (p.get('before')) {
      const at = Date.parse(p.get('before')), id = p.get('before_id');
      list = list.filter((it) => { const t = Date.parse(it.published); return t < at || (t === at && it.id < id); });
    }
    await new Promise((r) => setTimeout(r, window.__news.delay));
    return json(list.slice(0, +p.get('limit')));
  };
})()`;

try {
  await b.send("Page.addScriptToEvaluateOnNewDocument", { source: STUB });
  await b.send("Page.reload"); await sleep(4000);
  await js(`window.__news.delay = 1500`);
  await js(`document.querySelector('.tab[data-view="news"]').click()`); await sleep(400);
  const loading = await js(`({ count: document.getElementById('news-count').textContent, skel: document.querySelectorAll('#news-list .news-skel').length })`);
  check("N1 liste gelene kadar: 'yükleniyor…' ve gri satırlar", loading.count === "yükleniyor…" && loading.skel === 6, JSON.stringify(loading));
  await shot("news_loading");

  await sleep(1800);
  await js(`window.__news.delay = 0`);
  const rows = () => js(`[...document.querySelectorAll('#news-list .news-item .title')].map((t) => t.textContent)`);
  const count = () => js(`document.getElementById('news-count').textContent`);
  let got = await rows();
  check("N2 ilk sayfa 100 başlık, sayı '100+', sonunda devam işareti", got.length === 100 && (await count()) === "100+ başlık" && !!(await js(`document.querySelector('#news-list .news-more')`)),
    `${got.length} ${await count()}`);

  for (let i = 0; i < 2; i++) {
    await js(`document.querySelector('#news-list .news-more')?.scrollIntoView()`); await sleep(800);
  }
  got = await rows();
  const inOrder = got.every((t, i) => t === `Başlık ${i}`);
  const asked = await js(`window.__news.asked`);
  const pages = asked.slice(-2);
  check("N3 sona kaydırınca 100'er devam: 250 başlık, sırası bozulmadan, eksiksiz ve tekrarsız; son sayfada işaret yok",
    got.length === 250 && inOrder && (await count()) === "250 başlık" && !(await js(`document.querySelector('#news-list .news-more')`)) &&
    pages.every((p) => p.limit === 100 && p.before && p.id),
    JSON.stringify({ n: got.length, inOrder, count: await count(), pages }));

  await js(`document.getElementById('news-refresh').click()`); await sleep(1000);
  const again = await js(`window.__news.asked.at(-1)`);
  const btn = await js(`({ off: document.getElementById("news-refresh").disabled, toast: document.getElementById("toast")?.textContent, error: document.getElementById("toast")?.classList.contains("error") })`);
  check("N4 ↻ yenileme listeyi kısaltmıyor (250 başlık bir istekte), düğme yeniden açılıyor, hata yok",
    (await rows()).length === 250 && again.limit === 250 && !again.before && !btn.off && !btn.error && btn.toast === "Yeni başlık yok", JSON.stringify({ again, btn }));

  const off = await js(`(() => { const r = [...document.querySelectorAll('#news-sources .source-row')]; const by = (n) => r.find((x) => x.querySelector('.nm')?.textContent === n);
    const st = (n) => by(n)?.querySelector('.src-state'); return { fx: st('FXStreet')?.textContent, fxOff: by('FXStreet')?.classList.contains('off'), refused: st('Kapalı Kapı')?.textContent,
    warn: st('Kapalı Kapı')?.classList.contains('warn'), plain: !st('Ajans A') && !!by('Ajans A')?.querySelector('.cat') }; })()`);
  await shot("news_list");
  check("N5 kapalı kaynak 'kapalı', reddeden kaynak '⚠ erişim yok' yazıyor; çalışan kaynakta kategori duruyor",
    off.fx === "kapalı" && off.fxOff && off.refused === "⚠ erişim yok" && off.warn && off.plain, JSON.stringify(off));

  await js(`[...document.querySelectorAll('#news-sources .source-row')].find((x) => x.querySelector('.nm')?.textContent === 'Ajans B').querySelector('input').click()`);
  await sleep(800);
  got = await rows();
  check("N6 süzgeç değişince yeniden ilk 100 (yalnız Ajans A)", got.length === 100 && got.every((t) => Number(t.split(" ")[1]) % 2 === 1) && (await count()) === "100+ başlık",
    JSON.stringify(await js(`window.__news.asked.slice(-3).map((a) => a.limit + (a.before ? "b" : ""))`)) +
    `${got.length} ${await count()}`);

  // On a phone the headlines come first, the sources under their heading.
  await b.send("Emulation.setDeviceMetricsOverride", { width: 390, height: 800, deviceScaleFactor: 2, mobile: true }); await sleep(400);
  const side = () => js(`(() => { const s = document.querySelector('.news-side').getBoundingClientRect(), m = document.querySelector('.news-main').getBoundingClientRect();
    return { side: Math.round(s.height), main: Math.round(m.top), sources: document.getElementById('news-sources').offsetHeight, open: document.getElementById('news-fold').getAttribute('aria-expanded') }; })()`);
  const shut = await side();
  await js(`document.getElementById('news-fold').click()`);
  const opened = await side();
  await js(`document.getElementById('news-fold').click()`);
  check("N7 telefonda haberler önde; kaynaklar başlığa dokununca açılıyor", shut.side < 70 && shut.main < 140 && shut.sources === 0 && opened.sources > 60 && opened.open === "true", JSON.stringify({ shut, opened }));

  // Beside the headlines, the week's releases while the screen has room; on a
  // phone the list takes the width and nothing pushes it sideways.
  await b.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false }); await sleep(700);
  const week = await js(`(() => { const w = document.querySelector('.news-week'); return { shown: getComputedStyle(w).display !== 'none', rows: w.querySelectorAll('.cal-row').length, days: w.querySelectorAll('.cal-day').length, low: w.querySelectorAll('.imp-low').length }; })()`);
  await b.send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(700);
  const narrow = await js(`(() => { const l = document.getElementById('news-list'); return { over: l.scrollWidth - l.clientWidth, week: getComputedStyle(document.querySelector('.news-week')).display, page: document.documentElement.scrollWidth - innerWidth }; })()`);
  // The strips over the list, filled as a day of news fills them: one row
  // each, the first headline still in the upper half of the screen.
  const strips = await js(`(() => { const p = document.getElementById('news-primary'), t = document.getElementById('news-trending');
    p.hidden = t.hidden = false;
    p.innerHTML = Array.from({ length: 6 }, (_, i) => '<article class="pcard"><div class="phead"><span class="psrc">Kurum ' + i + '</span><span class="pwhen">4 gün</span></div><div class="ptitle"><a href="#">Uzunca bir kurum duyurusu başlığı, iki satıra sığmayacak kadar uzun olanlardan biri</a></div><button class="star">☆</button></article>').join('');
    t.innerHTML = Array.from({ length: 6 }, (_, i) => '<div class="tchip"><span class="tsym">SEM' + i + '</span><span class="tcount">6 haberde</span><button class="primary small">Ekle</button></div>').join('');
    const h = (n) => Math.round(n.getBoundingClientRect().height), first = document.querySelector('.news-item').getBoundingClientRect();
    return { primary: h(p), trend: h(t), first: Math.round(first.top), page: document.documentElement.scrollWidth - innerWidth }; })()`);
  check("N9 telefonda kurum duyuruları ve gündem birer satır; ilk başlık ekranın üst yarısında", strips.primary < 110 && strips.trend < 70 && strips.first < 422 && strips.page <= 0, JSON.stringify(strips));
  check("N8 geniş ekranda haftanın takvimi yanda; telefonda gizli ve liste yana taşmıyor", week.shown && week.rows > 0 && week.days > 0 && week.low === 0 && narrow.over === 0 && narrow.week === "none" && narrow.page <= 0, JSON.stringify({ week, narrow }));
} catch (err) {
  check("news suite", false, err.message);
}
b.close();
print(issues);
