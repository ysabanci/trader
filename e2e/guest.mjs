// The sample account: one press on the sign-in page opens it without an
// account, with something to see on every page, nothing in it can be
// changed, and the way to an account of one's own stays in sight.
import { open, tally, sleep, BASE } from "./lib.mjs";
const { check, print } = tally();
const b = await open({ port: 19298 });
const { js, shot, send } = b;
const until = async (expr, ms = 15000) => {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(150)) {
    const v = await js(expr).catch(() => null);
    if (v) return v;
  }
  return null;
};
const go = async (path) => { await send("Page.navigate", { url: BASE + path }); await sleep(400); };
const ask = (method, path, body) => js(`fetch('${path}', { method: '${method}', headers: { 'Content-Type': 'application/json' }${body ? `, body: ${JSON.stringify(JSON.stringify(body))}` : ""} }).then(async (r) => ({ status: r.status, ...(await r.json().catch(() => ({}))) }))`);

try {
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);
  await go("/login");
  const button = await until(`document.getElementById('login-guest')?.textContent`);
  await shot("guest-login");
  // The sample is built after the server starts; a press before that says so.
  let inside = null;
  for (let i = 0; i < 20 && !inside; i++) {
    await js(`document.getElementById('login-guest')?.click()`);
    inside = await until(`location.pathname !== '/login' && document.documentElement.classList.contains('guest')`, 3000);
  }
  const pill = await js(`(() => { const p = document.querySelector('.guest-pill'); const r = p.getBoundingClientRect(); return { text: p.textContent, href: p.getAttribute('href'), w: r.width }; })()`);
  check("ÖR1 giriş sayfasındaki düğme hesap açmadan içeri alıyor; üstte Örnek hesap ve Kayıt ol duruyor",
    /Hesap açmadan dene/.test(button || "") && !!inside && /Örnek hesap/.test(pill.text) && pill.href === "/register" && pill.w > 60, JSON.stringify({ button, inside, pill }));

  await go("/pano");
  await until(`document.querySelectorAll('#home-root .card, #home-root > *').length > 5 && !document.querySelector('#home-root > .skel')`);
  await sleep(800);
  const pano = await js(`document.getElementById('home-root').textContent`);
  await shot("guest-pano");
  check("ÖR2 Pano dolu: bakiye, açık pozisyon, prop hesabı, çalan alarm",
    ["Kâr hedefi", "Açık K/Z", "Günlük limite", "Direnç"].every((t) => pano.includes(t)), pano.slice(0, 900));

  await go("/journal/istatistik");
  await until(`/Trend takibi/.test(document.getElementById('view-book').textContent)`);
  await sleep(600);
  await shot("guest-journal");
  const stats = await js(`document.getElementById('view-book').textContent`);
  check("ÖR3 Journal istatistiği örnek işlemlerle dolu", /Trend takibi/.test(stats) && /Geri dönüş/.test(stats), stats.slice(0, 300));

  await go("/grafik/BTCUSDT/1h");
  await until(`document.querySelectorAll('#chart canvas').length > 0`);
  await sleep(2500);
  await shot("guest-chart");
  const refused = {
    watch: await ask("POST", "/api/watchlist", { symbol: "binance:PEPEUSDT" }),
    order: await ask("POST", "/api/demo/orders", { symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1 }),
    alert: await ask("POST", "/api/alerts", { symbol: "binance:BTCUSDT", kind: "price", cond: "up", price: 1, mode: "once" }),
    symbol: await ask("GET", "/api/candles?symbol=binance:PEPEUSDT&interval=1h&days=2"),
    admin: await ask("GET", "/api/admin/health"),
  };
  check("ÖR4 sunucu her değişikliği ve listede olmayan sembolü reddediyor, nedeni yazıyor",
    Object.values(refused).every((r) => r.status === 403 && r.code === "guest") && /kendi hesabını/.test(refused.order.error) && /izleme listesindeki/.test(refused.symbol.error), JSON.stringify(refused));

  await js(`document.getElementById('account-btn').click()`); await sleep(200);
  const menu = await js(`[...document.querySelectorAll('#account-menu > *')].filter((e) => e.getClientRects().length).map((e) => e.textContent.trim())`);
  await shot("guest-menu");
  check("ÖR5 hesap menüsünde kayıt ve giriş var, hesaba ait olanlar yok",
    menu.some((m) => m === "Kayıt ol") && menu.some((m) => m === "Giriş yap") && menu.some((m) => /Örnek hesaptan çık/.test(m)) &&
      !menu.some((m) => /^Profil|Tüm cihazlardan|Kayıt istekleri|^Sistem/.test(m)), JSON.stringify(menu));
  await js(`document.getElementById('logout-btn').click()`);
  const out = await until(`location.pathname === '/login'`);
  const me = await js(`fetch('/api/auth/me').then((r) => r.status)`);
  check("ÖR6 çıkınca giriş sayfasına dönüyor, oturum kapanıyor", !!out && me === 401, JSON.stringify({ out, me }));

  // A phone, and the address to share.
  await send("Emulation.setDeviceMetricsOverride", { width: 375, height: 760, deviceScaleFactor: 2, mobile: true });
  await go("/demo");
  const direct = await until(`location.pathname !== '/login' && document.documentElement.classList.contains('guest')`);
  await sleep(1500);
  const bar = await js(`(() => { const t = document.querySelector('.topbar'); const p = document.querySelector('.guest-pill').getBoundingClientRect(); return { over: t.scrollWidth - t.clientWidth, left: p.left, right: p.right, w: innerWidth }; })()`);
  await shot("guest-phone");
  check("ÖR7 /demo adresi tek adımda açıyor; telefonda üst çubuk taşmıyor", !!direct && bar.over <= 0 && bar.w === 375 && bar.right <= bar.w && bar.left >= 0, JSON.stringify({ direct, bar }));
} finally {
  print(b.issues.filter((i) => !/401|403|503/.test(i)));
  b.close();
}
