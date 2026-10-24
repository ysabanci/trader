// Tests for the killzone clock behind the chart's session boxes.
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

// Winter, New York on UTC-5.
check("kış 01:00 UTC Asya (20:00 NY)", name(at(2026, 1, 14, 1)), "Asya");
check("kış 04:59 UTC Asya", name(at(2026, 1, 14, 4, 59)), "Asya");
check("kış 05:00 UTC boş (NY gece yarısı)", name(at(2026, 1, 14, 5)), "yok");
check("kış 07:00 UTC Londra", name(at(2026, 1, 14, 7)), "Londra");
check("kış 10:00 UTC boş", name(at(2026, 1, 14, 10)), "yok");
check("kış 14:29 UTC boş (09:29 NY)", name(at(2026, 1, 14, 14, 29)), "yok");
check("kış 14:30 UTC NY AM (09:30 NY)", name(at(2026, 1, 14, 14, 30)), "NY AM");
check("kış 16:00 UTC boş (11:00 NY)", name(at(2026, 1, 14, 16)), "yok");
check("kış 17:00 UTC NY öğle", name(at(2026, 1, 14, 17)), "NY öğle");
check("kış 18:15 UTC boş (13:15 NY)", name(at(2026, 1, 14, 18, 15)), "yok");
check("kış 18:30 UTC NY PM (13:30 NY)", name(at(2026, 1, 14, 18, 30)), "NY PM");
check("kış 21:00 UTC boş (16:00 NY)", name(at(2026, 1, 14, 21)), "yok");
// Summer, UTC-4: every window one UTC hour earlier.
check("yaz 00:00 UTC Asya (20:00 NY)", name(at(2026, 7, 15, 0)), "Asya");
check("yaz 06:00 UTC Londra", name(at(2026, 7, 15, 6)), "Londra");
check("yaz 13:30 UTC NY AM", name(at(2026, 7, 15, 13, 30)), "NY AM");
check("yaz 17:30 UTC NY PM", name(at(2026, 7, 15, 17, 30)), "NY PM");
check("yaz 20:00 UTC boş", name(at(2026, 7, 15, 20)), "yok");

console.log(failures ? `\n${failures} test başarısız` : "\nhepsi geçti");
if (failures) {
  if (typeof Deno !== "undefined") Deno.exit(1);
  else process.exit(1);
}
