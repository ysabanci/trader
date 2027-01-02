// deno run --allow-read web/tests/margin_test.js
//
// What a demo's leverage lets it open, worked out by hand; the server's own are in
// internal/demo/margin_test.go.
import { leverOf, marginOf, enough, mostLots } from "../margin.js";
import { leverageAt, leverList } from "../proppick.js";

let failed = 0;
const check = (name, got, want) => {
  const [g, w] = [JSON.stringify(got), JSON.stringify(want)];
  if (g !== w) { failed++; console.log(`✗ ${name}: ${g}, ${w} bekleniyordu`); }
};

const gold = { spec: { leverage: 100 }, market: "metals", listed: "XAUUSD", contract: 100, rate: 1 };
check("altının kendi oranı sınıfınınkinden önce", leverOf({ metals: 5, XAUUSD: 10 }, gold), 10);
check("yazmıyorsa sınıfınınki", leverOf({ metals: 5 }, gold), 5);
check("firma o sınıfı yazmıyorsa enstrümanınki", leverOf({ forex: 30 }, gold), 100);
check("firması olmayan demo", leverOf(undefined, gold), 100);
check("bilinmeyen tek hisse", leverOf({ forex: 30 }, { contract: 1, rate: 1 }), 0);

// A lot of gold at 4,400 is worth 440,000 $.
const lot = marginOf(gold, 100, 4400, 1);
check("teminat", [lot, marginOf(gold, 100, 4400, 0.5), marginOf(gold, 0, 4400, 1)], [4400, 2200, 0]);
check("en çok", [mostLots(98400, lot), mostLots(4400, lot), mostLots(43.9, lot), mostLots(-500, lot), mostLots(1, 0)], [22.36, 1, 0, 0, null]); // Infinity has no JSON
check("yeter mi", [enough(98400, lot, 22.36), enough(98400, lot, 22.37), enough(4400, lot, 1), enough(-1, lot, 0.01), enough(0, 0, 50)], [true, false, true, false, true]);
check("yüzde birden az lot da teminatına göre", [enough(30, lot, 0.005), enough(20, lot, 0.005)], [true, false]);

// A programme's leverage by the account, as prop.Leverage.At has it.
const l = { of: { forex: 100, metals: 30, BTC: 5, crypto: 2 }, where: [{ funded: true, of: { metals: 20 } }, { funded: true, from: 200000, of: { forex: 50, metals: 10 } }] };
check("değerlendirmede", leverageAt(l, false, 200000), l.of);
check("fonlanınca", leverageAt(l, true, 100000), { forex: 100, metals: 20, BTC: 5, crypto: 2 });
check("fonlanmış büyük hesapta", leverageAt(l, true, 200000), { forex: 50, metals: 10, BTC: 5, crypto: 2 });
check("firmanın tablosu değişmez", l.of.metals, 30);
check("sınıf sınıf", leverList({ forex: 30, EURUSD: 50, metals: 5, XAUUSD: 10, COPPER: 5, USOIL: 10, energy: 10, NATGAS: 3, US500: 25, indices: 15, JP225: 40, crypto: 2, BTC: 10, SOL: 2 }),
  [["forex", "1:30–1:50"], ["metal", "1:5–1:10"], ["enerji", "1:3–1:10"], ["endeks", "1:15–1:40"], ["kripto", "1:2–1:10"]]);
check("yazmadığı sınıf yok", leverList({ crypto: 3.33 }), [["kripto", "1:3.33"]]);

console.log(failed ? `${failed} kontrol başarısız` : "hepsi geçti");
if (failed) Deno.exit(1);
