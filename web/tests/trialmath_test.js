// deno run --allow-read web/tests/trialmath_test.js
//
// The sums over the demos run under a firm's rules, worked out by hand.
import { standing, priceOf, costOfAll, byFirm, habits, apart, whyFailed, linePoints } from "../trialmath.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const near = (a, b, eps = 1e-9) => a !== null && Math.abs(a - b) < eps;

// 100,000 $, the day opened at 101,000: 5,000 a day, 10,000 in all, 10,000 to make.
const view = {
  account: { start: 100000, balance: 102000, rules: { initialBalance: 100000, maxLossPct: 10 } },
  trial: { dayStart: 101000, dayFloor: 96000, maxFloor: 90000, progress: { target: 10000 } },
};
let s = standing(view, 98500);
check("günün limitinden kalan", near(s.day.left, 2500) && near(s.day.used, 0.5) && near(s.day.limit, 5000), JSON.stringify(s.day));
check("toplam limitten kalan", near(s.most.left, 8500) && near(s.most.used, 0.15), JSON.stringify(s.most));
check("hedefin üstünden zararda dönen işlem kalanı büyütür", near(s.goal.made, -1500) && near(s.goal.left, 11500) && s.goal.done === 0, JSON.stringify(s.goal));
s = standing(view, 104000);
check("hedefe kalan açık kârla birlikte iner", near(s.goal.made, 4000) && near(s.goal.left, 6000) && near(s.goal.done, 0.4), JSON.stringify(s.goal));
check("hedef geçilince kalan sıfır", standing(view, 110250).goal.left === 0 && standing(view, 110250).goal.done === 1);
check("kârdayken limit kullanılmamış", s.day.used === 0 && s.most.used === 0);
s = standing({ ...view, trial: { ...view.trial, dayFloor: null, progress: { target: 0 } } }, 100000);
check("olmayan limit ve hedef", s.day === null && s.goal === null && s.most !== null);

const live = (more) => ({ ...view, account: { ...view.account, rules: { ...view.account.rules, maxLossMode: "trailing_live", ...more } } });
check("anlık izleyen taban sayfada da yükselir", near(standing(live(), 104000, 106000).most.floor, 96000) && near(standing(live(), 104000, 106000).most.left, 8000));
check("başlangıçta duran taban orada kalır", near(standing(live({ trailStopsAtInitial: true }), 114000, 115000).most.floor, 100000));
check("taban inmez", near(standing(live(), 95000).most.floor, 90000));

const at = (d) => `2026-12-${String(d).padStart(2, "0")}T10:00:00Z`;
const row = (o) => ({ firm: "FTMO", state: "failed", reason: "daily", pnl: 0, trades: 0, wins: 0, tradingDays: 0, noStop: 0, created: at(1), ended: at(3), dayLimit: 5000, maxLimit: 10000, target: 10000, curve: [0], ...o });
const rows = [
  row({ state: "passed", reason: "", pnl: 10100, trades: 10, wins: 6, tradingDays: 5, riskPct: 0.5, price: 540, priceCurrency: "EUR", curve: [0, 4000, 10100] }),
  row({ pnl: -5200, trades: 6, wins: 1, tradingDays: 2, riskPct: 2, noStop: 1, price: 540, priceCurrency: "EUR", loss: { symbol: "X", side: "long", pnl: -2600 } }),
  row({ reason: "max", pnl: -10050, trades: 14, wins: 4, tradingDays: 6, riskPct: 1, noStop: 4, loss: { symbol: "X", side: "short", pnl: -1500 } }),
  row({ firm: "Topstep", state: "open", reason: "", ended: null, created: at(1), price: 49, priceCurrency: "USD", priceMonthly: true, pnl: 300, trades: 1, wins: 1, tradingDays: 1 }),
  row({ firm: "Topstep", state: "left", reason: "", pnl: -20, unpriced: true }),
];
const now = Date.parse("2027-01-05T10:00:00Z"); // 35 days after the first

check("tek seferlik fiyat", priceOf(rows[0], now) === 540);
check("aylık fiyat başlayan her ay için", priceOf(rows[3], now) === 98 && priceOf({ ...rows[3], ended: at(3) }, now) === 49);
const cost = costOfAll(rows, now);
check("ücretler para birimine göre", JSON.stringify(cost.sums) === '[["EUR",1080],["USD",98]]' && cost.unknown === 1, JSON.stringify(cost));

const firms = byFirm(rows);
check("firma bazında", firms.length === 2 && firms[0].firm === "FTMO" && firms[0].passed === 1 && firms[0].failed === 2 && near(firms[0].pnl, -5150)
  && firms[1].open === 1 && firms[1].left === 1, JSON.stringify(firms.map(({ rows: _, ...f }) => f)));

const lost = habits(rows.filter((t) => t.state === "failed"));
// 5 trades at 2% and 10 at 1% had a stop; 5 of 20 had none.
check("kalanların alışkanlığı", lost.n === 2 && near(lost.risk, 20 / 15) && near(lost.perDay, 20 / 8) && near(lost.winRate, 5 / 20) && near(lost.noStop, 5 / 20) && near(lost.days, 4), JSON.stringify(lost));
const none = habits([]);
check("hiç yokken boş", none.n === 0 && none.risk === null && none.perDay === null && none.winRate === null && none.days === null);
check("stopsuzların riski bilinmez", habits([row({ trades: 2, noStop: 2, tradingDays: 1 })]).risk === null);

const side = (n, risk, perDay, noStop) => ({ n, risk, perDay, noStop });
check("az denemeyle kıyas yok", apart(side(2, 0.5, 2, 0), side(9, 3, 9, 1)) === null);
check("belirgin farklar", JSON.stringify(apart(side(3, 0.6, 3, 0.1), side(5, 1.8, 4, 0.3))) === '["risk","noStop"]');
check("fark yoksa boş", apart(side(3, 1, 3, 0), side(3, 1.2, 4, 0.05)).length === 0);
check("ölçülemeyen fark sayılmaz", apart(side(3, null, 3, null), side(3, 2, 3, 0.5)).length === 0);

const why = whyFailed(rows);
check("neden kaldı", why.n === 2 && why.daily === 1 && why.max === 1 && why.single === 1 && JSON.stringify(why.symbols) === '[["X",2]]', JSON.stringify(why));
check("tek işlemin payı", near(why.share(rows[1]), 0.52) && near(why.share(rows[2]), 0.15));

const l = linePoints(rows[0], 100, 40);
check("çizginin üstü hedef, altı limit", l.points.length === 3 && near(l.points[2][1], 0) && near(l.zero, 10100 / 20100 * 40) && l.points[1][0] === 50, JSON.stringify(l));
check("işlemsiz deneme düz çizgi", linePoints(row({ curve: [0] }), 100, 40).points.length === 2);

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
