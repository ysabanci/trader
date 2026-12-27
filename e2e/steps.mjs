// The first steps: a new account's card on the chart ticks off its prop firm
// (or that it has none), a symbol, an alert and a way to be reached, each
// wherever it is done, and leaves when it is closed.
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
  // Over the chart only the next step stands, so the card covers little of
  // it; its title opens the rest.
  const all = async () => { await until(`document.getElementById('steps')`); if ((await js(`document.querySelectorAll('#steps li').length`)) !== 4) await js(`document.querySelector('#steps .steps-head').click()`); await until(`document.querySelectorAll('#steps li').length === 4`); };
  await go("/grafik");
  await until(`document.querySelectorAll('#steps li').length === 1`);
  const next = await card();
  await shot("steps-new");
  await all();
  const fresh = await card();
  check("İA1 yeni hesabın grafiğinde yalnız sıradaki adım duruyor; başlık dördünü açıyor, hiçbiri yapılmış değil", next?.count === "0/4" && next.done.length === 1 && next.h < 150 && fresh?.done.length === 4 && !fresh.done.includes(true) && fresh.bottom > 60, JSON.stringify({ next, fresh }));

  // A new account lands on Pano: the steps stand at its head, and one leads to
  // the chart it is done on.
  await go("/");
  await until(`document.querySelectorAll('#view-home > #steps li').length === 4`); await sleep(600);
  await shot("steps-home");
  const home = await js(`({ path: location.pathname, over: document.getElementById('steps').getBoundingClientRect().bottom <= document.getElementById('home-root').getBoundingClientRect().top + 1 })`);
  // The prop firm is asked right there, under the top bar's shield.
  const step = (i) => js(`document.querySelectorAll('#steps li')[${i}].querySelector('button').click()`);
  await step(0); await sleep(1200);
  const asked = await js(`({ path: location.pathname, firms: document.querySelectorAll('#guard-pop:not([hidden]) .pp-firm optgroup').length })`);
  // Answered from Pano, the step is done and Pano's own card fills at once.
  for (const [cls, v] of [["pp-firm", "FTMO"], ["pp-program", "1-Step"]]) await js(`(() => { const s = document.querySelector('#guard-pop .${cls}'); s.value = '${v}'; s.dispatchEvent(new Event('change')); })()`);
  await js(`[...document.querySelectorAll('#guard-pop .pp [aria-label="Boyut"] button')].find((x) => x.textContent.startsWith('10K')).click()`);
  await js(`document.getElementById('guard-real').click()`); await js(`document.getElementById('guard-start').click()`);
  const filled = await until(`document.querySelector('#steps li')?.classList.contains('done') && /9,000.*11,000/.test([...document.querySelectorAll('#home-root .home-card')].find((c) => /Prop hesabı/.test(c.textContent))?.textContent || '')`, 6000);
  check("İA1a ilk adım prop firmasını soruyor, bulunduğun sayfada; seçince adım kapanıyor, Pano'daki kart doluyor", asked.path === "/pano" && asked.firms === 3 && filled, JSON.stringify({ ...asked, filled, card: await js(`[...document.querySelectorAll('#home-root .home-card')].find((c) => /Prop hesabı/.test(c.textContent))?.textContent.slice(0, 160)`) }));
  await js(`fetch('/api/prop/account', { method: 'DELETE' })`);
  await go("/"); await until(`document.querySelectorAll('#view-home > #steps li').length === 4 && !document.querySelector('#steps li.done')`);
  await step(2); await sleep(900);
  const led = await js(`({ chart: !document.getElementById('view-chart').hidden, inChart: !!document.querySelector('#view-chart > #steps'), list: !!document.querySelector('#side-panel:not([hidden]) #sp-alerts .alert-add') })`);
  check("İA1b yeni hesap Pano'da başlıyor: adımlar sayfanın başında, basınca grafikte yapılacağı yer açılıyor", home.path === "/pano" && home.over && led.chart && led.inChart && led.list, JSON.stringify({ home, led }));
  await go("/grafik"); await all();

  // No prop account is an answer too.
  await js(`document.querySelector('#steps .steps-skip').click()`); await sleep(200);
  const none = await card();
  check("İA1c Prop hesabım yok adımı kapatır", none?.count === "1/4" && none.done[0] && !(await js(`!!document.querySelector('#steps .steps-skip')`)), JSON.stringify(none));

  // Each step opens the place it is done in.
  await step(2); await sleep(400);
  const list = await js(`document.querySelector('#side-panel:not([hidden]) #sp-alerts .alert-add')?.textContent`);
  await step(3); await sleep(400);
  const notify = await js(`document.getElementById('sp-alerts').textContent`);
  check("İA2 adıma basınca yapılacağı yer açılıyor: alarm listesi, Bildirimler", /Fiyat alarmı/.test(list || "") && /[Bb]ildirim/.test(notify), JSON.stringify({ list, notify: notify.slice(0, 200) }));

  // Done elsewhere counts as done.
  await js(`import('@/chart.js').then((m) => m.loadSymbol('binance:ETHUSDT', '1h'))`);
  await until(`document.querySelectorAll('#steps li.done').length === 2`);
  const one = await card();
  await js(`import('@/core.js').then((m) => m.post('/api/alerts', { symbol: 'binance:ETHUSDT', kind: 'price', cond: 'up', price: 999999, mode: 'once' }))`);
  await js(`import('@/alerts.js').then((m) => m.refresh())`);
  await until(`document.querySelectorAll('#steps li.done').length === 3`);
  const two = await card();
  await go("/grafik"); await all();
  await until(`document.querySelectorAll('#steps li.done').length === 3`);
  const kept = await card();
  await shot("steps-two");
  check("İA3 sembol ve alarm nerede yapılırsa yapılsın işaretleniyor, yenileyince duruyor",
    one?.count === "2/4" && one.done[1] && two?.count === "3/4" && two.done[2] && kept?.count === "3/4", JSON.stringify({ one, two, kept }));

  await send("Emulation.setDeviceMetricsOverride", { width: 375, height: 760, deviceScaleFactor: 2, mobile: true });
  await go("/grafik");
  await until(`document.getElementById('steps')`); await sleep(600);
  const line = await card();
  await shot("steps-phone");
  await js(`document.querySelector('#steps .steps-head').click()`); await sleep(200);
  const full = await card();
  await shot("steps-phone-open");
  await step(3); await sleep(500);
  const under = await card();
  check("İA4 telefonda tek satır; dokununca açılıyor, sayfanın altına taşmıyor, panel açılınca çekiliyor",
    line?.done.length === 0 && line.h < 60 && full?.done.length === 4 && full.right >= 0 && full.bottom > 60 && under?.hidden, JSON.stringify({ line, full, under }));

  await js(`import('@/sidebar.js').then((m) => m.setPane(''))`); await sleep(200);
  await js(`document.querySelector('#steps .steps-close').click()`);
  const closed = await card();
  await go("/grafik"); await until(`document.querySelectorAll('#view-chart canvas').length > 0`); await sleep(1500);
  check("İA5 × ile kapanınca bir daha gelmiyor", closed === null && (await card()) === null, JSON.stringify({ closed }));
} finally {
  print(b.issues.filter((i) => !/401/.test(i)));
  b.close();
}
