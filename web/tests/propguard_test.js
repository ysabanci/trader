// deno run --allow-read web/tests/propguard_test.js
//
// The live arithmetic of the prop guard: equity from the open positions at the
// side of the book they would close on, the floor that binds first, and what
// the open stops would leave.
import { measure, propRisk, _guard } from "../propguard.js";
import { quotes } from "../core.js";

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

_guard.state.view = view;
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

if (failed) {
  console.log(`${failed} kontrol başarısız`);
  Deno.exit(1);
}
console.log("hepsi geçti");
