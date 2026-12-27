// The Görünüm page: the themes by their previews, the system's light and
// dark, and the choices beside the theme.
import { open, tally, sleep } from "./lib.mjs";

const b = await open({ port: 19303, width: 1280, height: 860, scale: 1 });
const { check, print } = tally();
const root = () => b.js(`(() => { const r = document.documentElement; return { ...r.dataset, up: getComputedStyle(r).getPropertyValue('--up').trim(), bg: getComputedStyle(document.body).backgroundColor }; })()`);
const pressed = () => b.js(`[...document.querySelectorAll('.th-pick[aria-pressed="true"]')].map((n) => n.dataset.id + (n.querySelector('.th-slot').textContent ? ':' + n.querySelector('.th-slot').textContent : ''))`);
const pick = async (id) => { await b.js(`document.querySelector('.th-pick[data-id="${id}"]').click()`); await sleep(300); };
const press = async (what) => { await b.js(`document.querySelector('${what}').click()`); await sleep(300); };
const system = async (scheme) => { await b.send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: scheme }] }); await sleep(300); };
const candle = () => b.js(`${b.MOD("chart.js")}.then((m) => { const o = m.chartState().main.options(); return { body: o.upColor, edge: o.borderUpColor, last: o.priceLineColor }; })`);

await b.js(`document.getElementById('look-menu-btn').click()`); await sleep(500);
const page = await b.js(`({ path: location.pathname, cards: document.querySelectorAll('.th-pick').length, looks: new Set([...document.querySelectorAll('.th-view')].map((n) => getComputedStyle(n).backgroundColor + getComputedStyle(n).color + getComputedStyle(n).getPropertyValue('--up'))).size })`);
check("GR1 hesap menüsünden açılır; 16 tema kendi renkleriyle önizlenir", page.path === "/gorunum" && page.cards === 16 && page.looks === 16, JSON.stringify(page));

await pick("krem");
const krem = await root();
check("GR2 seçilen tema hemen takılır", krem.theme === "krem" && krem.bg === "rgb(233, 227, 216)" && (await pressed()).join() === "krem", JSON.stringify([krem, await pressed()]));
await b.send("Page.reload"); await sleep(4000);
const back = await root();
check("GR3 yenilemede tema da sayfa da kalır", back.theme === "krem" && await b.js(`!document.getElementById('view-look').hidden && document.querySelectorAll('.th-pick').length === 16`), JSON.stringify(back));

// With the system: a dark theme picked is the night's, a light one the day's.
await system("light");
await press(".lk-switch");
const day = [(await root()).theme, await pressed()];
await pick("lacivert");
const still = (await root()).theme;
await system("dark");
const night = [(await root()).theme, await pressed()];
await b.send("Page.reload"); await sleep(4000);
const booted = (await root()).theme;
await system("light");
const again = (await root()).theme;
check("GR4 sistemle değişir: gündüz ve gece teması ayrı seçilir, açılışta da tutar",
  day[0] === "krem" && day[1].join() === "krem:gündüz,grafit:gece" && still === "krem" && night[0] === "lacivert" && night[1].join() === "krem:gündüz,lacivert:gece" && booted === "lacivert" && again === "krem",
  JSON.stringify({ day, still, night, booted, again }));
await press(".lk-switch");
await pick("grafit");
await system("dark");
check("GR5 kapatılınca sistem temaya karışmaz", (await root()).theme === "grafit", JSON.stringify(await root()));

// The candle is the chart's, which is made when the chart is first opened.
await b.js(`document.querySelector('.tab[data-view="chart"]').click()`); await sleep(2500);
await b.js(`document.getElementById('look-menu-btn').click()`); await sleep(500);
const green = await root(), hollow = await candle();
await press('.lk-seg [data-value="blue"]');
const blue = await root(), blueCandle = await candle();
check("GR6 mavi · turuncu yazıyı ve mumu birlikte değiştirir", blue.rise === "blue" && blue.up !== green.up && blueCandle.edge === blue.up && hollow.edge === green.up, JSON.stringify({ green: green.up, blue: blue.up, blueCandle }));
await press('.lk-seg [data-value="full"]');
const full = await candle();
await press('.lk-seg [data-value="hollow"]');
const empty = await candle();
check("GR7 yükselen mum dolu ya da içi boş", full.body === blue.up && empty.body === "transparent" && empty.edge === blue.up, JSON.stringify({ full, empty }));

await press('.lk-switch[aria-label="Hareketi azalt"]');
const calm = await b.js(`${b.MOD("core.js")}.then((m) => m.calm())`);
await b.send("Page.reload"); await sleep(4000);
const kept = await root();
check("GR8 hareketi azalt ve öteki seçimler yenilemede kalır", calm && kept.motion === "less" && kept.rise === "blue" && kept.candle === "hollow", JSON.stringify(kept));

await b.send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }); await sleep(600);
const phone = await b.js(`({ over: document.querySelector('#view-look').scrollWidth - document.querySelector('#view-look').clientWidth, title: document.getElementById('m-title').textContent, slides: document.querySelector('.th-row').scrollWidth > innerWidth })`);
check("GR9 telefonda sayfa taşmaz, temalar kendi satırında kayar", phone.over <= 0 && phone.title === "Görünüm" && phone.slides, JSON.stringify(phone));

// Opened from an iPhone's home screen the page lies under a clock that is
// always white: a light theme puts a dark strip behind it.
await b.js(`localStorage.setItem('terminal-theme', 'kagit')`);
await b.send("Page.addScriptToEvaluateOnNewDocument", { source: "Object.defineProperty(navigator, 'standalone', { get: () => true });" });
await b.send("Emulation.setSafeAreaInsetsOverride", { insets: { top: 59, topMax: 59, bottom: 34, bottomMax: 34 } });
await b.send("Page.reload"); await sleep(4000);
const strip = await b.js(`(() => { const s = getComputedStyle(document.body, '::before'), t = document.querySelector('.topbar').getBoundingClientRect(); return { app: document.documentElement.classList.contains('ios-app'), h: s.height, bg: s.backgroundColor, bar: Math.round(t.height) }; })()`);
check("GR10 iPhone uygulamasında açık temada saatin arkası koyu", strip.app && strip.h === "59px" && strip.bg === "rgb(17, 18, 20)" && strip.bar === 111, JSON.stringify(strip));

// The look is the account's: another device signs in and opens in it from its
// first paint, and what is chosen on one turns the other, open meanwhile.
await b.send("Emulation.setDeviceMetricsOverride", { width: 1280, height: 860, deviceScaleFactor: 1, mobile: false });
await b.send("Page.navigate", { url: (await b.js("location.origin")) + "/gorunum" }); await sleep(3500);
await pick("sepya"); await sleep(900);
const kept2 = await b.js(`fetch('/api/auth/me').then((r) => r.json()).then((m) => m.look)`);
check("GR11 seçilen görünüm hesaba kaydolur", kept2?.theme === "sepya" && kept2.rise === "blue" && kept2.candle === "hollow" && kept2.motion === "less", JSON.stringify(kept2));
const phone2 = await open({ port: 19304, width: 390, height: 844, scale: 1, theme: null });
const worn = () => phone2.js(`(() => { const d = document.documentElement.dataset; return [d.theme, d.rise, d.candle, d.motion].join(); })()`);
const at = async (id, ms = 4000) => { for (let t = 0; t < ms; t += 200) { if ((await worn()).startsWith(id)) return true; await sleep(200); } return false; };
check("GR12 yeni bir cihazda giriş yapınca aynı görünüm açılır", (await worn()) === "sepya,blue,hollow,less", await worn());
await phone2.js(`fetch('/api/auth/logout', { method: 'POST' }).then(() => { localStorage.clear(); })`);
await phone2.send("Page.addScriptToEvaluateOnNewDocument", { source: "addEventListener('DOMContentLoaded', () => { if (!/login/.test(location.pathname)) sessionStorage.first ??= document.documentElement.dataset.theme; });" });
await phone2.send("Page.navigate", { url: (await b.js("location.origin")) + "/login" }); await sleep(1500);
await phone2.js(`(() => { document.getElementById('login-email').value = '${process.env.E2E_EMAIL || "e2e@example.com"}'; document.getElementById('login-password').value = '${process.env.E2E_PASSWORD || "e2e-test-sifre-uzun-4417"}'; document.getElementById('login-submit').click(); })()`); await sleep(3500);
check("GR13 ilk sayfa bile o temayla çizilir", (await phone2.js(`sessionStorage.first`)) === "sepya", await phone2.js(`sessionStorage.first`));
await pick("los");
check("GR14 birinde seçilen, açık duran ötekine de geçer", await at("los"), await worn());
// Chosen while the server was out of reach, it is this device's until it can be sent.
await phone2.send("Network.enable"); await phone2.send("Network.emulateNetworkConditions", { offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0 });
await phone2.js(`import('@/core.js').then((m) => m.setTheme('orman'))`); await sleep(900);
await phone2.send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
await phone2.send("Page.reload"); await sleep(4000);
check("GR15 bağlantı yokken yapılan seçim kaybolmaz, bağlanınca hesaba gider", (await worn()).startsWith("orman") && (await root()).theme === "orman", JSON.stringify([await worn(), (await root()).theme]));
phone2.close();

print(b.issues);
b.close();
process.exit(0);
