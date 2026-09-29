// Tests for the killzone clock behind the chart's session shading.
//
// nyHour hand-codes the US daylight-saving rule to stay cheap per frame, so it
// is checked against the platform's own zone database (Intl) hour by hour
// across several years, including both switch days.
//
//   deno run --allow-read web/tests/sessions_test.js

import { nyHour, killzoneAt } from "../sessions.js";

let failures = 0;
function check(name, got, want) {
  if (got === want) {
    console.log(`  ok    ${name}`);
    return;
  }
  failures++;
  console.log(`  BAŞARISIZ  ${name}: ${JSON.stringify(got)} geldi, ${JSON.stringify(want)} bekleniyordu`);
}

const fmt = new Intl.DateTimeFormat("en-US", { timeZone: "America/New_York", hour: "numeric", hourCycle: "h23" });
const intlHour = (t) => Number(fmt.format(new Date(t * 1000)));

let mismatch = null;
let checked = 0;
for (let t = Date.UTC(2020, 0, 1) / 1000; t < Date.UTC(2031, 0, 1) / 1000; t += 1800) {
  checked++;
  if (nyHour(t) !== intlHour(t)) { mismatch = t; break; }
}
check(`${checked} yarım saatte Intl ile aynı saat`, mismatch === null ? null : new Date(mismatch * 1000).toISOString(), null);

// Going backwards defeats the one-year cache; it must still answer right.
let backMismatch = null;
for (let t = Date.UTC(2027, 0, 1) / 1000; t > Date.UTC(2025, 0, 1) / 1000; t -= 3600 * 7) {
  if (nyHour(t) !== intlHour(t)) { backMismatch = t; break; }
}
check("geriye doğru tarama da doğru", backMismatch, null);

const at = (y, m, d, h, min = 0) => Date.UTC(y, m - 1, d, h, min) / 1000;
const name = (t) => killzoneAt(t)?.name ?? "yok";

// Winter: identical to the old UTC table.
check("kış 07:00 UTC Londra", name(at(2026, 1, 14, 7)), "Londra");
check("kış 12:00 UTC NY AM", name(at(2026, 1, 14, 12)), "NY AM");
check("kış 15:00 UTC Londra kapanış", name(at(2026, 1, 14, 15)), "Londra kapanış");
check("kış 00:00 UTC Asya", name(at(2026, 1, 14, 0)), "Asya");
check("kış 06:00 UTC boş", name(at(2026, 1, 14, 6)), "yok");
// Summer: one UTC hour earlier — the case the fixed table got wrong.
check("yaz 06:00 UTC Londra", name(at(2026, 7, 15, 6)), "Londra");
check("yaz 11:00 UTC NY AM", name(at(2026, 7, 15, 11)), "NY AM");
check("yaz 14:00 UTC Londra kapanış", name(at(2026, 7, 15, 14)), "Londra kapanış");
check("yaz 23:00 UTC Asya (gece yarısını aşan)", name(at(2026, 7, 15, 23)), "Asya");
check("yaz 16:00 UTC boş", name(at(2026, 7, 15, 16)), "yok");

console.log(failures ? `\n${failures} test başarısız` : "\nhepsi geçti");
if (failures) {
  if (typeof Deno !== "undefined") Deno.exit(1);
  else process.exit(1);
}
