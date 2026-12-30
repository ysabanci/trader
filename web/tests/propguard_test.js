// deno run --allow-read web/tests/propguard_test.js
//
// The live arithmetic of the prop guard: equity from the open positions at the
// side of the book they would close on, the floor that binds first, and what
// the open stops would leave.
import { measure, propRisk, fromDemo, inUse, news, _guard } from "../propguard.js";
import { quotes, standBar } from "../core.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const near = (a, b) => Math.abs(a - b) < 1e-6;

const view = {
  profile: { name: "FTMO 100k", initialBalance: 100000, currency: "USD" },
  account: { balance: 101000 },
  standing: {
    dayKey: "2026-10-24", balance: 100400, dayStart: 101000,
    dailyLimit: 5000, dailyFloor: 96000, maxLimit: 10000, maxFloor: 90000, target: 110000,
    today: -600, booked: 1, sinceAnchor: -600,
  },
  positions: [
    // Long gold, 1 lot of 100 oz, closes at the bid.
    { symbol: "binance:PAXGUSDT", side: "long", lots: 1, entry: 4100, stop: 4080, contractSize: 100, rate: 1, stopLoss: -2000 },
    // Short USDJPY, 1 lot, quoted in yen: closes at the ask, converted at 1/150.
    { symbol: "yahoo:USDJPY=X", side: "short", lots: 1, entry: 150, stop: 151, contractSize: 100000, rate: 1 / 150, stopLoss: -666.67 },
  ],
};
quotes.set("binance:PAXGUSDT", { symbol: "binance:PAXGUSDT", price: 4090, bid: 4089, ask: 4091 });
quotes.set("yahoo:USDJPY=X", { symbol: "yahoo:USDJPY=X", price: 150.3, bid: 150.29, ask: 150.31 });

let m = measure(view);
const gold = (4089 - 4100) * 100;          // −1,100
const yen = (150 - 150.31) * 100000 / 150; // −206.67
check("açık K/Z doğru taraftan ve kurla", near(m.open, gold + yen), `${m.open} vs ${gold + yen}`);
check("net değer = bakiye + açık K/Z", near(m.equity, 100400 + gold + yen), String(m.equity));
check("günlük kalan net değerden", near(m.daily.left, m.equity - 96000), String(m.daily.left));
check("günlük kullanım gün başından ölçülür", near(m.daily.used, (101000 - m.equity) / 5000), String(m.daily.used));
check("bağlayan taban günlük", m.kind === "günlük" && m.binding === m.daily);
check("stoplar vurursa", near(m.daily.afterStops, 100400 - 2000 - 666.67 - 96000), String(m.daily.afterStops));
check("hedefe kalan", near(m.target.left, 110000 - m.equity));

_guard.state.real = view;
const r = propRisk(1000);
check("fişte limitten pay", near(r.share, 1000 / m.daily.left) && r.kind === "günlük", JSON.stringify(r));
check("seviye: yarıdan fazlası duruyor → ok", _guard.level(m) === "ok", _guard.level(m));

// The market drops through the daily floor.
quotes.set("binance:PAXGUSDT", { symbol: "binance:PAXGUSDT", price: 4040, bid: 4039, ask: 4041 });
m = measure(view);
check("taban altı → İHLAL", m.daily.left < 0 && _guard.level(m) === "breach", `${m.daily.left} ${_guard.level(m)}`);

// No quote for a position: it is not valued, and that is said.
quotes.delete("yahoo:USDJPY=X");
m = measure(view);
check("fiyatı olmayan pozisyon sayılır", m.unpriced === 1);

// Without a daily limit the overall floor binds.
m = measure({ ...view, standing: { ...view.standing, dailyFloor: null, dailyLimit: 0 } });
check("günlük limit yoksa toplam bağlar", m.daily === null && m.kind === "toplam" && m.binding === m.overall);

check("hesap yokken ölçüm yok", measure(null) === null && measure({ positions: [] }) === null);

// The demo in use, in a followed account's shape: 53.92 lost today of the 150
// the day allows leaves 96.08, whatever a real account of the same programme
// has left.
const demo = {
  account: { id: 8, name: "Breakout 5K #2", state: "open", start: 5000, balance: 4946.08, created: "2026-12-23T23:25:09Z", picked: "2026-12-24T11:13:07Z",
    rules: { name: "Breakout 5K", initialBalance: 5000, currency: "USD", maxLossPct: 3, maxLossMode: "static" } },
  equity: 4946.08, positions: [],
  trial: { dayStart: 5000, dayFloor: 4850, maxFloor: 4850, nextReset: "2026-12-25T00:30:00Z", today: -53.92, progress: { target: 450 } },
};
const used = fromDemo(demo);
m = measure(used);
check("demonun kalanı bugünkü zararı sayar", near(m.binding.left, 96.08) && m.kind === "günlük" && near(used.standing.today, -53.92) && near(m.target.left, 503.92), JSON.stringify({ left: m.binding?.left, kind: m.kind, today: used.standing.today, target: m.target }));
quotes.set("X", { symbol: "X", price: 100, bid: 100, ask: 100 });
m = measure(fromDemo({ ...demo, positions: [{ symbol: "X", side: "long", lots: 2, entry: 110, stop: 105, contract: 1, rate: 1, fee: 1 }] }));
check("demonun açık pozisyonu komisyonuyla sayılır, stopu da", near(m.equity, 4946.08 - 22) && near(m.binding.left, 74.08) && near(m.binding.afterStops, 4946.08 - 12 - 4850), JSON.stringify({ e: m.equity, b: m.binding }));
m = measure(fromDemo({ ...demo, positions: [{ symbol: "X", side: "long", lots: 2, entry: 110, stop: 105, contract: 1, rate: 1, fee: 1, swap: -3, nights: 4 }] }));
check("geceleri de sayılır, stopa kadar olanda da", near(m.equity, 4946.08 - 22 - 24) && near(m.binding.afterStops, 4946.08 - 12 - 24 - 4850), JSON.stringify({ e: m.equity, b: m.binding }));
check("biten ya da kuralsız demo izlenmez", fromDemo({ ...demo, account: { ...demo.account, state: "passed" } }) === null && fromDemo({ ...demo, trial: undefined }) === null && fromDemo(null) === null);
const real = (balanceAt) => ({ account: { balanceAt }, standing: {}, profile: {} });
const older = real("2026-12-23T23:23:47Z"), newer = real("2026-12-24T12:00:00Z");
const press = (of, r) => ({ of, when: `${Date.parse(r.account.balanceAt)}|${Date.parse(used.picked)}` });
check("hangi hesap: tek olan, yoksa en son kurulan ya da dönülen", inUse(older, null, null) === older && inUse({ account: null }, used, null) === used && inUse(older, used, null) === used && inUse(newer, used, null) === newer);
check("seçilen sekme, ikisinden biri yeniden kurulana kadar geçerli", inUse(older, used, press("real", older)) === older && inUse(newer, used, press("demo", newer)) === used && inUse(newer, used, press("demo", older)) === newer);

// A stop moved to the entry costs nothing, and is a stop.
m = measure(fromDemo({ ...demo, positions: [{ symbol: "X", side: "long", lots: 2, entry: 100, stop: 100, contract: 1, rate: 1 }] }));
check("girişe çekilen stop, stop sayılır", m.unstopped === 0 && near(m.ifStops, 0), JSON.stringify({ u: m.unstopped, s: m.ifStops }));

// Both accounts are watched whichever is shown, and each level is said once.
_guard.state.crossed.clear();
const at = (equity, trial) => trial ? fromDemo({ ...demo, account: { ...demo.account, balance: equity }, equity }) : { ...view, positions: [], standing: { ...view.standing, balance: equity } };
check("açılışta aşılmış seviye haber değil", news(at(4920, true)) === null && news(at(98400)) === null);
const said = [news(at(4875, true)), news(at(4875, true)), news(at(96900)), news(at(95900)), news(at(4849, true))];
check("yarı ve beşte dört iki hesap için de bir kez söylenir", said[0]?.text === "⚠ Demo: günlük zarar limitinin %80'i kullanıldı · kalan 25.00" && said[1] === null && /^⚠ Günlük zarar limitinin %80'i/.test(said[2]?.text || ""), JSON.stringify(said));
check("limitin dolması: gerçek hesapta burada, demoda sunucudan", /^⛔/.test(said[3]?.text || "") && said[3].bad && said[4] === null, JSON.stringify(said));
_guard.state.demo = used; _guard.state.view = used;
check("Journal fişi demoya değil gerçek hesaba bakar", propRisk(1000)?.left === measure(view).binding.left);
_guard.state.real = null;
check("gerçek hesap yokken fişte limit yok", propRisk(1000) === null);

// Where an account stands on its bar: the floor on the left, the target on the
// right, what was made between the start and now. A node is all it needs of a page.
globalThis.document = { createElement: () => ({ style: {}, parts: [], append(n) { this.parts.push(n); }, setAttribute() {} }) };
const bar = (s, mini) => { const n = standBar(s, mini), at = Object.fromEntries([...n.style.cssText.matchAll(/--(\w):([\d.]+)%/g)].map((m) => [m[1], +m[2]])); return { ...at, kind: n.className, tick: n.parts.length }; };
const down = bar({ floor: 4850, start: 5000, target: 5450, now: 4950, day: 4860 });
check("zarar başlangıcın soluna dolar", down.kind === "stand neg" && down.s === 25 && down.b === 25 && near(down.a, 16.7) && down.tick === 1 && near(down.d, 1.7), JSON.stringify(down));
const up = bar({ floor: 4850, start: 5000, target: 5450, now: 5150, day: 4850 });
check("kâr sağına dolar, tabandaki günlük limitin işareti olmaz", up.kind === "stand pos" && up.a === 25 && up.b === 50 && up.tick === 0, JSON.stringify(up));
const past = bar({ floor: 4850, start: 5000, target: 5450, now: 4800 }), won = bar({ floor: 4850, start: 5000, target: 5450, now: 5500 }, true);
check("sınırların ötesi uçta biter", past.a === 0 && won.b === 100 && won.kind === "stand mini pos", JSON.stringify({ past, won }));
const funded = bar({ floor: 4850, start: 5000, now: 5000, day: 4900 });
check("hedefsiz hesapta başlangıç ortada", funded.s === 50 && funded.kind === "stand" && funded.tick === 1, JSON.stringify(funded));
const trailed = bar({ floor: 5000, start: 5000, target: 5450, now: 5200 });
check("taban başlangıca kadar çıkınca çizgi sol uçta", trailed.s === 0 && trailed.a === 0 && near(trailed.b, 44.4), JSON.stringify(trailed));
// A floor that climbed with the best balance: a bar full at the first cent of
// profit, or one that measures the room from the start, says nothing true.
const locked = bar({ floor: 5000, start: 5000, now: 5050 });
check("başlangıca kilitli tabanda hedefsiz çubuk hemen dolmaz", locked.s === 0 && near(locked.b, 10), JSON.stringify(locked));
const above = bar({ floor: 5200, start: 5000, target: 6000, now: 5400 });
check("başlangıcı geçmiş tabanda oda tabandan ölçülür", above.s === 0 && near(above.b, 25), JSON.stringify(above));

if (failed) {
  console.log(`${failed} kontrol başarısız`);
  Deno.exit(1);
}
console.log("hepsi geçti");
