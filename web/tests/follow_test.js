// deno run --allow-read web/tests/follow_test.js
//
// A stop that follows the price, with the figures the engine's own tests use
// (internal/demo/follow_test.go): the page and the server must agree on it.
import { follow, evenPrice, canEven } from "../follow.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const long = { side: "long", entry: 1005, stop: 900, contract: 1, rate: 1, fee: 0 };
const short = { side: "short", entry: 995, stop: 1100, contract: 1, rate: 1, fee: 0 };
const run = (p, ...prices) => prices.reduce(follow, p);

let p = run({ ...long, trail: 95 }, 1095, 1045);
check("long: en iyi fiyatın gerisinde, dönüşte kıpırdamaz", p.stop === 1000 && p.trail === 95, JSON.stringify(p));
p = run({ ...short, trail: 95 }, 905, 955);
check("short: aynısı tersine", p.stop === 1000, JSON.stringify(p));

const paid = { ...long, stop: 905, fee: 2, evenAt: 1105 };
check("1R'den önce durur", run(paid, 1104.9) === paid);
p = run(paid, 1105);
check("1R'de komisyonu da çıkaran fiyata gelir, bir kez", p.stop === 1007 && p.evenAt === 0 && follow(p, 1200) === p, JSON.stringify(p));
p = run({ ...paid, stop: 1050 }, 1105);
check("ilerideki stop geri gelmez", p.stop === 1050 && p.evenAt === 0, JSON.stringify(p));
p = run({ side: "short", entry: 1007, stop: 1107, contract: 1, rate: 1, fee: 2, trail: 90, evenAt: 907 }, 805);
check("ikisi birden: hangisi ilerideyse", p.stop === 895 && p.evenAt === 0, JSON.stringify(p));
p = run({ ...long, stop: 1004, fee: 50, evenAt: 1006 }, 1010);
check("komisyon çıkmadan başabaşa gelmez", p.stop === 1004 && p.evenAt === 1006, JSON.stringify(p));

check("takip kapalıyken aynı pozisyon", follow(long, 1200) === long && follow({ ...long, stop: 0, trail: 95 }, 1200).stop === 0);
check("fiyat yokken aynı pozisyon", follow({ ...long, trail: 95 }, null).stop === 900);
check("kayan basamak yok", run({ ...long, entry: 1.1, stop: 1.0988, trail: 0.0012 }, 1.1034).stop === 1.1022, String(run({ ...long, entry: 1.1, stop: 1.0988, trail: 0.0012 }, 1.1034).stop));
check("başabaş fiyatı", evenPrice(paid) === 1007 && evenPrice({ ...short, fee: 2, contract: 100, rate: 1 }) === 994.98);
check("başabaşa yol yalnız stop zarar tarafındayken", canEven(long) && canEven(short) && !canEven({ ...long, stop: 1005 }) && !canEven({ ...long, stop: 0 }) && !canEven({ ...paid, stop: 1007 }));

if (failed) Deno.exit(1);
console.log("hepsi geçti");
