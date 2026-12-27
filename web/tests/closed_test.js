// deno run --allow-read web/tests/closed_test.js
//
// What the page says of a market that is shut: Sunday over a weekend, the date
// over a holiday, and nothing while it is open.
import { opensOn, quotes, shutWhy } from "../core.js";

let failed = 0;
const check = (name, got, want) => {
  if (got !== want) { failed++; console.log(`✗ ${name}: "${got}", want "${want}"`); }
};
const gold = "binancef:XAUUSDT";
const say = (q) => { quotes.set(gold, { symbol: gold, price: 4100, ...q }); return shutWhy(gold); };

check("open", say({}), "");
check("a weekend", say({ closed: true, market: 4090 }), "Piyasa kapalı; pazar 17:00'de (New York) açılır");
check("a weekend has no date", opensOn(gold), "");
// Christmas 2026 runs into the weekend; that of 2030 is a Wednesday. The day is
// New York's, wherever the page is read.
check("Christmas, a Friday", say({ closed: true, opens: "2026-12-27T17:00:00-05:00" }), "Piyasa kapalı; 27 Aralık Pazar 17:00'de (New York) açılır");
check("Christmas, a Wednesday", say({ closed: true, opens: "2030-12-25T17:00:00-05:00" }), "Piyasa kapalı; 25 Aralık Çarşamba 17:00'de (New York) açılır");
check("New Year", say({ closed: true, opens: "2027-01-03T17:00:00-05:00" }), "Piyasa kapalı; 3 Ocak Pazar 17:00'de (New York) açılır");
check("not heard of yet", shutWhy("yahoo:EURUSD=X"), "");

console.log(failed ? `${failed} failed` : "closed: ok");
if (failed) Deno.exit(1);
