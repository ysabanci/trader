// Tests for logicalToX against a time scale that behaves like
// lightweight-charts 4.2.3: linear on integers, 0 on any fraction.
//
//   deno run --allow-read web/tests/coords_test.js

import { logicalToX } from "../coords.js";

let failures = 0;
function check(name, got, want) {
  const ok = got === want || (typeof got === "number" && typeof want === "number" && Math.abs(got - want) < 1e-9);
  if (ok) {
    console.log(`  ok    ${name}`);
    return;
  }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${JSON.stringify(got)} geldi, ${JSON.stringify(want)} bekleniyordu`);
}

const spacing = 8.79;
const origin = 882.4 - 5700 * spacing;
const libLike = {
  logicalToCoordinate: (l) => (Number.isInteger(l) ? origin + l * spacing : 0),
};
const truth = (l) => origin + l * spacing;

check("tam sayı olduğu gibi geçer", logicalToX(libLike, 5700), truth(5700));
check("bar kenarı (i - 0.5)", logicalToX(libLike, 5699.5), truth(5699.5));
check("çeyrek bar", logicalToX(libLike, 5700.25), truth(5700.25));
check("son barın ötesi, kesirli", logicalToX(libLike, 5800.3), truth(5800.3));
check("negatif kesirli", logicalToX(libLike, -2.5), truth(-2.5));
check("kütüphane 0 döndürse de sol kenara çökmez", logicalToX(libLike, 5765.5) > 1000, true);

const empty = { logicalToCoordinate: () => null };
check("boş zaman ölçeği null", logicalToX(empty, 3.5), null);
check("null girdi", logicalToX(libLike, null), null);
check("NaN girdi", logicalToX(libLike, NaN), null);

console.log(failures ? `\n${failures} test başarısız` : "\nhepsi geçti");
if (failures) {
  if (typeof Deno !== "undefined") Deno.exit(1);
  else process.exit(1);
}
