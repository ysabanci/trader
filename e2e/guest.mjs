// Without an account: one press on the sign-in page opens an empty, passing
// account of the visitor's own. They choose a firm, start a demo and trade in it
// as a new user would; what reaches past them is refused, and signing out leaves
// nothing. The sample account, full and read-only, is a second press away.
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

const letIn = async (id) => {
  await go("/login"); await until(`!!document.getElementById('${id}')`);
  let inside = null;
  // The sample is built after the server starts; a press before that says so.
  for (let i = 0; i < 20 && !inside; i++) {
    await js(`document.getElementById('${id}')?.click()`);
    inside = await until(`location.pathname !== '/login' && document.documentElement.classList.contains('guest')`, 3000);
  }
  return inside;
};
const pill = () => js(`(() => { const p = document.querySelector('.guest-pill'); const r = p.getBoundingClientRect(); return { text: p.textContent, href: p.getAttribute('href'), w: r.width }; })()`);

try {
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);
  await go("/login");
  await js(`localStorage.clear()`); // a visitor's browser: lib.mjs shuts the first steps for the suites
  const buttons = await until(`[document.getElementById('login-guest')?.textContent, document.getElementById('login-sample')?.textContent].join(' | ')`);
  await shot("guest-login");
  // The front page says what this is, and a shared link shows it.
  const front = await js(`(async () => { const og = (p) => document.querySelector('meta[property="og:' + p + '"]')?.content || ''; const view = document.querySelector('.front-view'); await view.decode().catch(() => 0);
    const lost = await fetch('/boyle-bir-sayfa-yok', { headers: { Accept: 'text/html' } }), pic = await fetch(new URL(og('image')).pathname);
    return { said: document.querySelector('.front-about').innerText, view: view.naturalWidth, title: og('title'), pic: pic.status + ' ' + pic.headers.get('content-type'), lost: new URL(lost.url).pathname, icon: (await fetch('/favicon.ico')).status }; })()`);
  check("ÖR0 giriş sayfası ne olduğunu, ücretsiz olduğunu ve deneme hesabının silineceğini söylüyor; paylaşılan bağlantının başlığı ve resmi var",
    /Ücretsiz/.test(front.said) && /silinir/.test(front.said) && front.view > 600 && front.title.startsWith("Terminal") && front.pic === "200 image/jpeg" && front.lost === "/login" && front.icon === 200, JSON.stringify(front));
  // A small screen, or one with the keyboard up, shows a part of these pages: they
  // scroll to the rest, to the button at the end of the form. By the wheel, which a
  // page that does not scroll ignores as it does a finger; the runner has no touch.
  await send("Emulation.setDeviceMetricsOverride", { width: 360, height: 420, deviceScaleFactor: 2, mobile: true });
  const reach = {};
  for (const [page, last] of [["/register", "#auth-submit"], ["/login", "#login-form [type=submit]"], ["/forgot", "#auth-submit"]]) {
    await go(page);
    const at = () => js(`(() => { const r = document.querySelector('${last}').getBoundingClientRect(); return { top: Math.round(r.top), seen: r.top >= 0 && r.bottom <= innerHeight, y: Math.round(scrollY) }; })()`);
    let now = await at();
    for (let i = 0; i < 12 && !now.seen; i++) { await send("Input.dispatchMouseEvent", { type: "mouseWheel", x: 180, y: 300, deltaX: 0, deltaY: 200 }); await sleep(250); now = await at(); }
    reach[page] = now;
  }
  check("ÖR0b küçük ekranda kayıt ve giriş sayfaları kayıyor, düğmeye ulaşılıyor", Object.values(reach).every((x) => x.seen) && reach["/register"].y > 0 && reach["/login"].y > 0, JSON.stringify(reach));
  await send("Emulation.clearDeviceMetricsOverride");
  await go("/login"); await until(`!!document.getElementById('login-guest')`);
  let inside = await letIn("login-guest");
  await until(`!!document.querySelector('.guest-pill b')`);
  let top = await pill();
  check("ÖR1 giriş sayfasındaki düğme hesap açmadan içeri alıyor; üstte Deneme hesabı ve Kayıt ol duruyor",
    buttons === "Hesap açmadan dene | ya da dolu hâlini gör" && !!inside && /Deneme hesabı/.test(top.text) && top.href === "/register" && top.w > 60, JSON.stringify({ buttons, inside, top }));

  // Empty, as a new account is, with the first steps at its head.
  await go("/pano");
  await until(`document.querySelectorAll('#home-root .home-card').length > 4 && document.querySelectorAll('#steps li').length === 4`);
  await sleep(800);
  await shot("guest-pano");
  const fresh = await js(`({ steps: [...document.querySelectorAll('#steps .steps-label')].map((n) => n.textContent), done: document.querySelectorAll('#steps li.done').length, text: document.getElementById('home-root').innerText.replace(/\\s+/g, ' ') })`);
  const kept = await js(`Promise.all(['/api/journal', '/api/prop/profiles', '/api/demo/trials'].map((p) => fetch(p).then((r) => r.json()))).then((x) => x.map((v) => (v || []).length))`);
  check("ÖR2 boş başlıyor: işlem, profil ve deneme yok; ilk adımlar yapılacakları söylüyor",
    kept.join() === "0,0,0" && fresh.done === 0 && fresh.steps.join() === "Prop firmanı seç,Kendi sembolünü aç,Bir alarm kur,Kayıt ol" && /Prop firmanı seç/.test(fresh.text) && /0 alarm kurulu/.test(fresh.text), JSON.stringify({ kept, ...fresh }).slice(0, 700));

  // They choose for themselves: a firm, and its demo, from the first step.
  await js(`document.querySelector('#steps li button').click()`);
  await until(`document.querySelectorAll('#guard-pop .pp-firm optgroup').length > 0`);
  for (const [cls, v] of [["pp-firm", "Breakout"], ["pp-program", "1-Step Turbo"]]) await js(`(() => { const s = document.querySelector('#guard-pop .${cls}'); s.value = '${v}'; s.dispatchEvent(new Event('change')); })()`);
  await js(`[...document.querySelectorAll('#guard-pop .pp [aria-label="Boyut"] button')].find((x) => x.textContent.startsWith('5K')).click()`);
  await js(`document.getElementById('guard-demo').click()`);
  const begun = await until(`!document.getElementById('demo-dock').hidden && /Breakout 1-Step Turbo 5K/.test(document.getElementById('dd-demo').selectedOptions[0]?.textContent || '')`, 20000);
  await sleep(2500);
  const order = await ask("POST", "/api/demo/orders", { symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.01 });
  const alert = await ask("POST", "/api/alerts", { symbol: "binance:BTCUSDT", kind: "price", cond: "up", price: 1000000, mode: "once" });
  await sleep(1200);
  await shot("guest-chart");
  const mine = await js(`fetch('/api/demo').then((r) => r.json()).then((v) => ({ name: v.account.name, start: v.account.start, open: v.positions.length }))`);
  check("ÖR3 firmasını kendisi seçiyor, demosu başlıyor, işlem ve alarm açılıyor", !!begun && order.status === 200 && alert.status === 200 && mine.name === "Breakout 1-Step Turbo 5K" && mine.start === 5000 && mine.open === 1, JSON.stringify({ begun, order: order.status, alert, mine }));

  const refused = {
    watch: await ask("POST", "/api/watchlist", { symbol: "binance:PEPEUSDT" }),
    symbol: await ask("GET", "/api/candles?symbol=binance:PEPEUSDT&interval=1h&days=2"),
    picture: await ask("POST", "/api/snapshots", { title: "x" }),
    telegram: await ask("POST", "/api/telegram/link", {}),
    admin: await ask("GET", "/api/admin/health"),
  };
  check("ÖR4 listede olmayan sembolü ve hesabın dışına çıkanı sunucu reddediyor, nedeni yazıyor",
    Object.values(refused).every((r) => r.status === 403 && r.code === "guest") && /izleme listesindeki/.test(refused.watch.error) && /izleme listesindeki/.test(refused.symbol.error) && /hesap gerekir/.test(refused.telegram.error), JSON.stringify(refused));

  await js(`document.getElementById('account-btn').click()`); await sleep(200);
  const menu = await js(`[...document.querySelectorAll('#account-menu > *')].filter((e) => e.getClientRects().length).map((e) => e.textContent.trim())`);
  await shot("guest-menu");
  check("ÖR5 hesap menüsünde kayıt ve giriş var, hesaba ait olanlar yok",
    menu.some((m) => m === "Kayıt ol") && menu.some((m) => m === "Giriş yap") && menu.some((m) => /Çık ve denemeyi sil/.test(m)) && /Deneme hesabı · .* silinir/.test(menu.join(" ")) &&
      !menu.some((m) => /^Profil|Tüm cihazlardan|Kayıt istekleri|^Sistem/.test(m)), JSON.stringify(menu));
  await js(`document.getElementById('logout-btn').click()`);
  const out = await until(`location.pathname === '/login'`);
  const me = await js(`fetch('/api/auth/me').then((r) => r.status)`);
  // The next visitor starts from nothing again.
  await letIn("login-guest");
  const next = await js(`fetch('/api/demo').then((r) => r.json()).then((v) => ({ name: v.account.name, demos: v.demos.length }))`);
  check("ÖR6 çıkınca oturum kapanıyor; yeniden giren yine boş başlıyor", !!out && me === 401 && next.name === "Demo" && next.demos === 1, JSON.stringify({ out, me, next }));
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);

  // The sample: something on every page, and nothing in it can be changed.
  inside = await letIn("login-sample");
  await until(`/Örnek hesap/.test(document.querySelector('.guest-pill')?.textContent || '')`);
  top = await pill();
  await go("/pano");
  await until(`document.querySelectorAll('#home-root .card, #home-root > *').length > 5 && !document.querySelector('#home-root > .skel')`);
  await sleep(800);
  const pano = await js(`document.getElementById('home-root').textContent`);
  await shot("sample-pano");
  await go("/journal/istatistik");
  await until(`/Trend takibi/.test(document.getElementById('view-book').textContent)`);
  await sleep(600);
  const stats = await js(`document.getElementById('view-book').textContent`);
  const shut = await ask("POST", "/api/demo/orders", { symbol: "binance:BTCUSDT", side: "long", type: "market", lots: 0.1 });
  check("ÖR6b dolu hâli: örnek hesap her sayfada dolu ve salt okunur", !!inside && /Örnek hesap/.test(top.text) && ["Prop hesabı", "Açık K/Z", "90,000", "110,000", "Direnç"].every((t) => pano.includes(t))
    && /Trend takibi/.test(stats) && /Geri dönüş/.test(stats) && shut.status === 403 && /kendi hesabını/.test(shut.error), JSON.stringify({ top, shut, pano: pano.slice(0, 300) }));
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);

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
