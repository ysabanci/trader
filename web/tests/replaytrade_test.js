// deno run --allow-read web/tests/replaytrade_test.js
//
// Trading over bars that have been shown, worked out by hand.
import { practiceDesk, endedIn, filledAt, asTrade } from "../replaytrade.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const near = (a, b, eps = 1e-9) => Math.abs(a - b) < eps;
const refuses = (fn) => { try { fn(); return ""; } catch (err) { return err.message; } };

// One bar a minute: open, high, low, close.
const T0 = 1_700_000_000;
const bars = [
  [100, 101, 99, 100],   // 0: the session begins here
  [100, 104, 99, 103],   // 1
  [103, 106, 102, 105],  // 2
  [105, 105, 96, 97],    // 3: falls through 98
  [97, 99, 95, 98],      // 4
  [90, 92, 88, 91],      // 5: opens far below
  [91, 111, 91, 110],    // 6: rises through everything
].map(([open, high, low, close], i) => ({ time: T0 + i * 60, open, high, low, close }));
const at = (i) => bars[i].time;
const lot = { symbol: "X", contract: 1, rate: 1, fee: () => 0 };
const desk = (more = {}) => practiceDesk({ balance: 1000, candles: () => bars, at: 0, lot, ...more });

// A market order deals at the bar's close, and the bars that follow end it.
let d = desk();
const long = d.place({ side: "long", type: "market", lots: 10, stop: 98, target: 120 });
check("piyasa emri barın kapanışından açılır", long.entry === 100 && long.practice && d.view().positions.length === 1 && d.view().account.balance === 1000, JSON.stringify(long));
d.go(at(1));
check("açıkken görülen en kötü ve en iyi", d.view().positions[0].mae === 99 && d.view().positions[0].mfe === 104 && d.price() === 103, JSON.stringify(d.view().positions[0]));
d.go(at(2));
let out = d.go(at(3));
let done = d.view().history[0];
check("SL sonraki barda kapatır", d.view().positions.length === 0 && done.outcome === "stop" && done.exit === 98 && done.pnl === -20 && d.view().account.balance === 980 && out.told[0]?.what === "stop", JSON.stringify({ done, out }));
check("çıkış barın zamanıyla", done.exitTime === new Date(at(3) * 1000).toISOString() && done.entryTime === new Date(at(0) * 1000).toISOString());

// Going back a bar, it is open again; going on, it closes the same way.
out = d.go(at(2));
check("geri gidince işlem yeniden açık", d.view().positions.length === 1 && d.view().history.length === 0 && d.view().account.balance === 1000 && out.undone === 0, JSON.stringify(out));
d.go(at(3));
check("ileri gidince yine kapanır", d.view().history[0]?.pnl === -20);

// What was done on a bar goes when it is gone back over.
d = desk();
d.go(at(1));
d.place({ side: "short", type: "market", lots: 1 });
d.modify(1, { stop: 107, target: 96 });
out = d.go(at(0));
check("bardan geri gidince o barda yapılan geri alınır", out.undone === 2 && !d.view().positions.length && !d.view().orders.length, JSON.stringify(out));
d.go(at(3));
check("geri alınan emir kendiliğinden dönmez", !d.view().positions.length && !d.view().history.length);

// A target, and a bar with both: the stop is taken.
d = desk();
d.place({ side: "short", type: "market", lots: 1, stop: 107, target: 96 });
d.go(at(3));
check("short'un hedefi", d.view().history[0]?.outcome === "target" && d.view().history[0].exit === 96 && d.view().history[0].pnl === 4, JSON.stringify(d.view().history[0]));
const both = { side: "long", stop: 98, target: 104 };
check("aynı barda ikisi de değerse stop", endedIn(both, { open: 100, high: 105, low: 97, close: 101 }).outcome === "stop");
check("barın açılışı seviyenin ötesindeyse açılıştan", endedIn(both, bars[5]).price === 90 && endedIn(both, { open: 106, high: 107, low: 90, close: 95 }).outcome === "target"
  && endedIn(both, { open: 106, high: 107, low: 90, close: 95 }).price === 106);
check("değmeyen bar bitirmez", endedIn(both, { open: 100, high: 103, low: 99, close: 101 }) === null && endedIn({ side: "long" }, bars[5]) === null);

// Waiting orders.
check("emirler doğru taraftan dolar", filledAt({ side: "long", type: "limit", price: 98 }, bars[3]) === 98 && filledAt({ side: "long", type: "limit", price: 94 }, bars[3]) === null
  && filledAt({ side: "long", type: "stop", price: 104 }, bars[1]) === 104 && filledAt({ side: "short", type: "limit", price: 104 }, bars[1]) === 104
  && filledAt({ side: "short", type: "stop", price: 98 }, bars[3]) === 98);
check("bar fiyatı atlayarak açıldıysa açılıştan dolar", filledAt({ side: "long", type: "limit", price: 94 }, bars[5]) === 90 && filledAt({ side: "short", type: "stop", price: 94 }, bars[5]) === 90);
d = desk();
d.go(at(2));
d.place({ side: "long", type: "limit", lots: 2, price: 98, stop: 94, target: 108 });
check("limit emri bekler", d.view().orders.length === 1 && !d.view().positions.length);
out = d.go(at(3));
check("dolunca pozisyon olur", !d.view().orders.length && d.view().positions[0]?.entry === 98 && out.told[0]?.what === "fill" && d.view().positions[0].mae === 97, JSON.stringify(d.view().positions[0]));
d.go(at(4)); d.go(at(5));
check("açılış stop'un altındaysa oradan kapanır", d.view().history[0]?.exit === 90 && d.view().history[0].pnl === -16, JSON.stringify(d.view().history[0]));
d = desk();
d.go(at(2));
d.place({ side: "long", type: "limit", lots: 1, price: 100, stop: 97 });
d.go(at(3));
check("limitin dolduğu bar stop'a da indiyse aynı barda kapanır", d.view().history[0]?.exit === 97 && d.view().history[0].outcome === "stop", JSON.stringify(d.view()));
d = desk();
d.place({ side: "long", type: "stop", lots: 1, price: 103, stop: 99.5 });
d.go(at(1));
check("kırılma emrinin barında önceki dip stop sayılmaz", d.view().positions[0]?.entry === 103, JSON.stringify(d.view()));
d.move && d.go(at(0));
check("yanlış taraftaki emir ve seviye reddedilir", /buy limit/.test(refuses(() => d.place({ side: "long", type: "limit", lots: 1, price: 101 }))) && /SL/.test(refuses(() => d.place({ side: "long", type: "market", lots: 1, stop: 101 })))
  && /TP/.test(refuses(() => d.place({ side: "short", type: "market", lots: 1, target: 101 }))) && /lot/.test(refuses(() => d.place({ side: "long", type: "market", lots: 0 }))) && /artık/.test(refuses(() => d.close(99))));

// Part of a position, the commission, and the book they end in.
d = desk({ lot: { ...lot, fee: () => 0.5 } });
d.place({ side: "long", type: "market", lots: 2 });
d.go(at(1));
d.close(1, 1);
check("yarısı hemen deftere", d.view().positions[0].lots === 1 && d.view().positions[0].realized === 2.5 && d.view().account.balance === 1002.5, JSON.stringify(d.view().positions[0]));
d.modify(1, { stop: 101 });
d.go(at(2));
let [whole] = d.finish();
check("bitirince açık kalan imlecin fiyatından kapanır, çıkış ortalama", whole.lots === 2 && whole.exit === 104 && whole.pnl === 7 && whole.outcome === "manual", JSON.stringify(whole));
let t = asTrade(whole, "1m");
check("kâr tarafındaki ilk stop R'ye girmez", t.stopPrice === 0 && t.mfeR === null && t.book === "backtest" && t.interval === "1m", JSON.stringify(t));
d = desk();
d.place({ side: "long", type: "market", lots: 10, stop: 98, target: 120 });
d.go(at(2));
d.modify(1, { stop: 100, target: 120 });
d.go(at(3));
[whole] = d.finish();
t = asTrade(whole, "15m");
check("deftere ilk stop, MFE R ve risk gider", t.stopPrice === 98 && t.exitPrice === 100 && t.outcome === "stop" && near(t.mfeR, 3) && near(t.riskPct, 2) && t.maePrice === 99 && t.mfePrice === 106, JSON.stringify(t));
d = desk();
d.place({ side: "long", type: "market", lots: 1 }); d.place({ side: "short", type: "market", lots: 3 });
d.go(at(1));
out = d.closeAll();
check("hepsini kapatmak", out.closed === 2 && out.pnl === -6 && !out.left.length && d.view().account.balance === 994, JSON.stringify(out));

console.log(failed ? `${failed} hata` : "hepsi geçti");
// A stop that follows: held to the old stop first, then moved by the bar's best.
{
  const d = desk(), p = d.place({ side: "long", type: "market", lots: 10, stop: 98 });
  check("stop'suz takip olmaz", /önce SL koy/.test(refuses(() => { const x = desk(); x.follow(x.place({ side: "long", type: "market", lots: 1 }).id, { trail: true }); })));
  d.follow(p.id, { trail: true });
  d.go(at(1));
  const now = d.view().positions[0];
  check("stop fiyatı uzaklığıyla izler", now.trail === 2 && now.stop === 102, JSON.stringify(now));
  d.go(at(2));
  const out = d.view().history[0];
  check("izleyen stop sonraki barda kârla kapatır", out?.exit === 102 && out.outcome === "stop" && out.pnl === 20, JSON.stringify(out));
  d.go(at(0));
  check("geri gidince stop eski yerinde", d.view().positions[0].stop === 98 && d.view().positions[0].trail === 2, JSON.stringify(d.view().positions[0]));
}
{
  const d = desk(), p = d.place({ side: "long", type: "market", lots: 10, stop: 98 });
  d.follow(p.id, { even: true });
  check("1R'de başabaş kurulu", d.view().positions[0].evenAt === 102 && d.view().positions[0].stop === 98);
  d.go(at(1));
  check("1R görülünce stop girişe gelir", d.view().positions[0].stop === 100 && !d.view().positions[0].evenAt, JSON.stringify(d.view().positions[0]));
  d.go(at(2)); d.go(at(3));
  check("başabaşta kapanır", d.view().history[0]?.exit === 100 && d.view().history[0].pnl === 0, JSON.stringify(d.view().history[0]));
}
{
  // The bar ran to 104 and came back to 101: past where 104 had put the stop.
  const two = [[100, 101, 99.8, 100], [100, 104, 99.9, 101]].map(([open, high, low, close], i) => ({ time: T0 + i * 60, open, high, low, close }));
  const d = practiceDesk({ balance: 1000, candles: () => two, at: 0, lot }), p = d.place({ side: "long", type: "market", lots: 10, stop: 99.5 });
  d.follow(p.id, { trail: true });
  d.go(two[1].time);
  check("bar kendi taşıdığı stop'un ötesinde kapanınca orada kapanır", d.view().history[0]?.exit === 103.5 && d.view().history[0].mfe === 104, JSON.stringify(d.view().history[0] || d.view().positions));
}

// With leverage, no more opens than there is margin for: at 1:2 a lot bought at 100 ties up 50.
{
  const d = desk({ lot: { ...lot, lever: 2 } });
  check("teminattan fazlası reddedilir", refuses(() => d.place({ side: "long", type: "market", lots: 20.1 })) === "teminat yetmiyor: en çok 20 lot açılabilir");
  const p = d.place({ side: "long", type: "market", lots: 18 });
  check("açık pozisyonun teminatı", d.view().margin === 900 && /en çok 2 lot/.test(refuses(() => d.place({ side: "short", type: "market", lots: 3 }))), JSON.stringify(d.view().margin));
  d.go(at(1)); // 103: 54 ahead, 154 free, and a lot takes 51.50
  check("kâr da teminattır", /en çok 2.99 lot/.test(refuses(() => d.place({ side: "long", type: "market", lots: 3 }))));
  check("bekleyen emir bütün hesaba göre", /en çok 21.08 lot/.test(refuses(() => d.place({ side: "long", type: "limit", lots: 21.1, price: 100 }))));
  d.place({ side: "long", type: "limit", lots: 10, price: 98 });
  const out = d.go(at(3)); // 98 is reached with 64 free: 490 is asked for
  check("dolarken yetmezse emir iptal", out.told.at(-1)?.what === "short" && !d.view().orders.length && d.view().positions.length === 1, JSON.stringify(out.told));
  d.go(at(2));
  check("geri gidince emir yine bekler", d.view().orders.length === 1);
  d.close(p.id);
  d.go(at(3));
  check("yer açılınca dolar", d.view().positions[0]?.entry === 98 && d.view().margin === 490, JSON.stringify(d.view().positions));
}

if (failed) Deno.exit(1);
