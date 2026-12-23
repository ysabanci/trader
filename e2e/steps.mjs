// The first steps: a new account's card on the chart ticks off a symbol, an
// alert and a way to be reached, each wherever it is done, and leaves when it
// is closed.
import { execFileSync } from "node:child_process";
import { open, tally, sleep, TMP, BASE } from "./lib.mjs";
const { check, print } = tally();
const b = await open({ port: 19299 });
const { js, shot, send } = b;
const EMAIL = "yeni@example.com", PASSWORD = "mavi-defter-kalem-66";
const until = async (expr, ms = 15000) => {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(150)) {
    const v = await js(expr).catch(() => null);
    if (v) return v;
  }
  return null;
};
const go = async (path) => { await send("Page.navigate", { url: BASE + path }); await sleep(400); };
const card = () => js(`(() => { const c = document.getElementById('steps'); if (!c) return null; const r = c.getBoundingClientRect();
  return { hidden: c.hidden, count: c.querySelector('.steps-head span').textContent, done: [...c.querySelectorAll('li')].map((l) => l.classList.contains('done')), w: Math.round(r.width), h: Math.round(r.height), bottom: Math.round(innerHeight - r.bottom), right: Math.round(innerWidth - r.right) }; })()`);

try {
  execFileSync(`${TMP}/trader`, ["user", "add", "--email", EMAIL, "--username", "yeni", "--socket", `${TMP}/db/admin.sock`],
    { input: `${PASSWORD}\n${PASSWORD}\n`, stdio: ["pipe", "ignore", "inherit"] });
  await js(`fetch('/api/auth/logout', { method: 'POST' })`);
  await js(`localStorage.clear()`);
  await js(`fetch('/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ login: '${EMAIL}', password: '${PASSWORD}' }) }).then((r) => r.status)`);
  await go("/grafik");
  await until(`document.querySelectorAll('#steps li').length === 3`);
  const fresh = await card();
  await shot("steps-new");
  check("İA1 yeni hesabın grafiğinde üç adım duruyor, hiçbiri yapılmış değil", fresh?.count === "0/3" && !fresh.done.includes(true) && fresh.bottom > 60, JSON.stringify(fresh));

  // A new account lands on Pano: the steps stand at its head, and one leads to
  // the chart it is done on.
  await go("/");
  await until(`document.querySelectorAll('#view-home > #steps li').length === 3`); await sleep(600);
  await shot("steps-home");
  const home = await js(`({ path: location.pathname, over: document.getElementById('steps').getBoundingClientRect().bottom <= document.getElementById('home-root').getBoundingClientRect().top + 1 })`);
  await js(`document.querySelectorAll('#steps li button')[1].click()`); await sleep(900);
  const led = await js(`({ chart: !document.getElementById('view-chart').hidden, inChart: !!document.querySelector('#view-chart > #steps'), list: !!document.querySelector('#side-panel:not([hidden]) #sp-alerts .alert-add') })`);
  check("İA1b yeni hesap Pano'da başlıyor: adımlar sayfanın başında, basınca grafikte yapılacağı yer açılıyor", home.path === "/pano" && home.over && led.chart && led.inChart && led.list, JSON.stringify({ home, led }));
  await go("/grafik"); await until(`document.querySelectorAll('#steps li').length === 3`);

  // Each step opens the place it is done in.
  await js(`document.querySelectorAll('#steps li button')[1].click()`); await sleep(400);
  const list = await js(`document.querySelector('#side-panel:not([hidden]) #sp-alerts .alert-add')?.textContent`);
  await js(`document.querySelectorAll('#steps li button')[2].click()`); await sleep(400);
  const notify = await js(`document.getElementById('sp-alerts').textContent`);
  check("İA2 adıma basınca yapılacağı yer açılıyor: alarm listesi, Bildirimler", /Fiyat alarmı/.test(list || "") && /[Bb]ildirim/.test(notify), JSON.stringify({ list, notify: notify.slice(0, 200) }));

  // Done elsewhere counts as done.
  await js(`import('@/chart.js').then((m) => m.loadSymbol('binance:ETHUSDT', '1h'))`);
  await until(`document.querySelectorAll('#steps li.done').length === 1`);
  const one = await card();
  await js(`import('@/core.js').then((m) => m.post('/api/alerts', { symbol: 'binance:ETHUSDT', kind: 'price', cond: 'up', price: 999999, mode: 'once' }))`);
  await js(`import('@/alerts.js').then((m) => m.refresh())`);
  await until(`document.querySelectorAll('#steps li.done').length === 2`);
  const two = await card();
  await go("/grafik");
  await until(`document.querySelectorAll('#steps li.done').length === 2`);
  const kept = await card();
  await shot("steps-two");
  check("İA3 sembol ve alarm nerede yapılırsa yapılsın işaretleniyor, yenileyince duruyor",
    one?.count === "1/3" && one.done[0] && two?.count === "2/3" && two.done[1] && kept?.count === "2/3", JSON.stringify({ one, two, kept }));

  await send("Emulation.setDeviceMetricsOverride", { width: 375, height: 760, deviceScaleFactor: 2, mobile: true });
  await go("/grafik");
  await until(`document.getElementById('steps')`); await sleep(600);
  const line = await card();
  await shot("steps-phone");
  await js(`document.querySelector('#steps .steps-head').click()`); await sleep(200);
  const full = await card();
  await shot("steps-phone-open");
  await js(`document.querySelectorAll('#steps li button')[2].click()`); await sleep(500);
  const under = await card();
  check("İA4 telefonda tek satır; dokununca açılıyor, sayfanın altına taşmıyor, panel açılınca çekiliyor",
    line?.done.length === 0 && line.h < 60 && full?.done.length === 3 && full.right >= 0 && full.bottom > 60 && under?.hidden, JSON.stringify({ line, full, under }));

  await js(`import('@/sidebar.js').then((m) => m.setPane(''))`); await sleep(200);
  await js(`document.querySelector('#steps .steps-close').click()`);
  const closed = await card();
  await go("/grafik"); await until(`document.querySelectorAll('#view-chart canvas').length > 0`); await sleep(1500);
  check("İA5 × ile kapanınca bir daha gelmiyor", closed === null && (await card()) === null, JSON.stringify({ closed }));
} finally {
  print(b.issues.filter((i) => !/401/.test(i)));
  b.close();
}
