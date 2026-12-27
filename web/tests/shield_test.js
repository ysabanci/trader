// deno run --allow-read web/tests/shield_test.js
//
// What the shield measures of a demo under no limit: no floor to stand over, so
// nothing to be near to, and it still has to be painted.
import { measure } from "../propguard.js";

let failed = 0;
const check = (name, ok, detail = "") => { if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); } };
const view = (dayFloor, maxFloor) => ({
  standing: { balance: 5000 }, profile: { name: "X", initialBalance: 5000 }, positions: [],
  trial: {
    account: { start: 5000, balance: 5000, rules: { initialBalance: 5000, maxLossPct: 0 } },
    trial: { dayStart: 5000, dayFloor, maxFloor, progress: { target: 0 } },
  },
});

const free = measure(view(null, null));
check("sınırsız demoda bağlayan sınır yok", free && free.binding === null && free.equity === 5000, JSON.stringify(free));
check("günlük sınırlı demoda bağlayan o", measure(view(4900, null)).kind === "günlük");

console.log(failed ? `${failed} kontrol başarısız` : "hepsi geçti");
if (failed) Deno.exit(1);
