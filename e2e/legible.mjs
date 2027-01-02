// What is drawn, read back: every visible text on the main pages and panes, in
// every theme, against the ground it really stands on, and no page pushed
// sideways on a narrow screen. web/tests/themes_test.js holds the colours to
// each other; this holds the page to them — a figure on a coloured button kept
// a colour that was meant for the page, and no other suite saw it.
import { open, tally, sleep, faint, odd } from "./lib.mjs";

const { check, print } = tally();
const b = await open({ port: 19305, width: 1440, height: 1000, scale: 1 });
const { js } = b;
await js(`fetch('/api/auth/logout', { method: 'POST' })`);
// The sample account has something on every page; it is built after start.
for (let i = 0; i < 20 && !(await js(`fetch('/api/auth/guest', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"sample":true}' }).then((r) => r.ok)`)); i++) await sleep(1000);

const go = async (path, ms = 900) => { await js(`history.pushState(null, '', '${path}'); dispatchEvent(new PopStateEvent('popstate'))`); await sleep(ms); };
const pane = (name) => js(`${b.MOD("sidebar.js")}.then((m) => m.setPane('${name}'))`);

const PLACES = [
  ["Pano", () => go("/pano", 2000)], ["Haberler", () => go("/haberler")],
  ["Denemeler", () => go("/journal/denemeler")],
  ["Journal takvimi", () => go("/journal", 1500)], ["Journal listesi", () => go("/journal/liste")],
  ["İstatistik", async () => { await go("/journal/istatistik"); await js(`document.querySelectorAll('#view-book details').forEach((d) => { d.open = true; })`); }],
  ["Görünüm", () => go("/gorunum")], ["Kılavuz", () => go("/kilavuz", 1500)],
  ["Grafik ve izleme listesi", async () => { await go("/grafik/BTCUSDT/15m", 3500); await js(`if (document.getElementById('demo-quick').hidden) document.getElementById('btn-demo').click()`); await pane("watch"); await sleep(600); }],
  ["demo hesap", () => pane("demo")], ["alarmlar", () => pane("alerts")], ["takvim", () => pane("calendar")],
];
await b.send("Page.navigate", { url: (await js("location.origin")) + "/pano" }); await sleep(4000);
// A price that just moved lies on its own flash for half a second; what is
// read here is the page at rest.
await js(`${b.MOD("core.js")}.then((m) => m.setLook('motion', 'less'))`);
const themes = await js(`${b.MOD("themes.js")}.then((m) => m.THEMES.map((t) => t.id))`);
let read = 0;
const voice = {};
// A phone's own: the demo account as a page, and its sheets.
const tapped = (sel) => js(`document.querySelector(${JSON.stringify(sel)})?.click()`);
const PHONE = [
  ["Pozisyonlar", () => go("/pozisyonlar", 2000)], ["pozisyonun ayrıntısı", () => tapped(".pz-card")], ["demo hesaplar", () => tapped(".pz-account")],
  ["emirler", async () => { await pane(""); await tapped(".pz-tabs button:nth-child(2)"); }], ["geçmiş", () => tapped(".pz-tabs button:nth-child(3)")],
];
const phone = async (on) => { await b.send("Emulation.setDeviceMetricsOverride", { width: on ? 390 : 1440, height: on ? 844 : 1000, deviceScaleFactor: 1, mobile: on }); await b.send("Emulation.setTouchEmulationEnabled", { enabled: on, maxTouchPoints: 5 }); await sleep(500); };
for (const [name, reach] of [...PLACES, ["", () => phone(true)], ...PHONE]) {
  if (!name) { await reach(); continue; }
  await reach(); await sleep(400);
  const off = await odd(js); if (off.length) voice[name] = off;
  const found = {};
  for (const id of themes) {
    await js(`${b.MOD("core.js")}.then((m) => m.setTheme('${id}'))`); await sleep(60);
    const ink = id === "tradingview";
    let seen = await faint(js, ink);
    // Read again a moment later when something is faint: a colour still on
    // its way from the last theme is not one the page keeps.
    if (Object.keys(seen).length) { await sleep(400); const still = await faint(js, ink); seen = Object.fromEntries(Object.entries(still).filter(([k]) => k in seen)); }
    for (const [what, how] of Object.entries(seen)) (found[what] ||= []).push(`${id} ${how}`);
    read++;
  }
  check(`OK ${name}: her temada yazı okunuyor`, !Object.keys(found).length, JSON.stringify(found).slice(0, 700));
}
check("OK bütün temalar bütün yerlerde okundu", read === themes.length * (PLACES.length + PHONE.length) && themes.length === 16, `${read}`);

// The same places on a phone.
await pane("");
for (const [name, reach] of PLACES) {
  await reach(); await sleep(400);
  const off = await odd(js); if (off.length) voice[`${name}, telefon`] = off;
}
check("OK tek ses: ölçek dışı boyut, büyük harf, kesik yazı, tireli eksi ve işaretli sıfır yok", !Object.keys(voice).length, JSON.stringify(voice).slice(0, 1500));

await pane("");
const wide = [];
// The bar on top is measured with the longest countdown it can hold: the next
// release is often days away, which the fixtures' never is.
const bar = () => js(`(() => { document.querySelector('.cal-pill .cp-full').textContent = '13 g 23 sa'; document.querySelector('.cal-pill .cp-about').textContent = '~23 sa';
  const top = document.querySelector('.topbar'); return Math.max(top.scrollWidth - top.clientWidth, document.documentElement.scrollWidth - innerWidth); })()`);
for (const [w, h] of [[320, 640], [360, 780], [390, 844], [600, 960], [820, 1180], [1024, 768], [844, 390]]) {
  await b.send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: w < 1024 });
  await b.send("Emulation.setTouchEmulationEnabled", { enabled: w < 1024, maxTouchPoints: 5 });
  for (const p of ["/pano", "/haberler", "/journal", "/journal/liste", "/journal/istatistik", "/journal/denemeler", "/journal/ayarlar", "/gorunum", "/pozisyonlar", "/grafik/BTCUSDT/15m"]) {
    await go(p, 350);
    const over = await js(`(() => { const v = [...document.querySelectorAll('.view')].find((x) => !x.hidden); return Math.max(document.documentElement.scrollWidth - innerWidth, v.scrollWidth - v.clientWidth, (document.getElementById('bk-body')?.offsetParent ? document.getElementById('bk-body').scrollWidth - document.getElementById('bk-body').clientWidth : 0)); })()`);
    if (over > 0) wide.push(`${w}×${h} ${p} +${over}`);
  }
  const top = await bar(); if (top > 0) wide.push(`${w}×${h} üst çubuk +${top}`);
}
check("OK 320 pikselden tablete, dik ve yatay hiçbir sayfa yana taşmıyor", !wide.length, wide.join(" · "));

print(b.issues);
b.close();
process.exit(0);
