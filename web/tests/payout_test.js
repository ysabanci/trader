// deno run --allow-read web/tests/payout_test.js
//
// How a funded account pays and what its next payout waits for, in words.
import { payText, conditions } from "../payout.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};
const plain = (x) => JSON.stringify(x).replace(/\u00a0/g, " ");
const same = (name, got, want) => check(name, plain(got) === plain(want), plain(got));

same("düz pay, beklemesiz", payText({ sharePct: 80 }), ["%80", "istediğin zaman"]);
same("iki haftada bir, ücret iadeli", payText({ sharePct: 80, days: 14, refundOn: 1 }), ["%80", "14 günde bir", "ücretin ilk ödemede geri"]);
same("basamaklı pay, ilk ödeme geç, kesintili", payText({ sharePct: 90, steps: [70, 80], days: 5, weekdays: true, first: { days: 30 }, costPct: 2, refundOn: 3 }),
  ["%70, sonra %80, sonra %90", "5 iş gününde bir", "ilk ödeme 30 gün sonra", "%2 kesinti", "ücretin 3. ödemede geri"]);
same("ilk ödeme her zaman", payText({ sharePct: 75, days: 30, first: {} }), ["%75", "30 günde bir", "ilk ödeme istediğin zaman"]);
same("ilk ödeme başka koşulla", payText({ sharePct: 80, first: { won: 7 }, days: 1, cost: 30 }), ["%80", "her gün", "ilk ödeme 7 kârlı günden sonra", "30.00 $ kesinti"]);
same("yalnız ilkinin koşulu var", payText({ sharePct: 80, first: { won: 7, profit: 2000 } }), ["%80", "istediğin zaman", "ilk ödeme 7 kârlı günden sonra"]);
same("ilki de ötekiler gibi bekler", payText({ sharePct: 80, days: 1, first: { days: 1, buffer: 100 } }), ["%80", "her gün"]);
same("ilk kâr başka payla, güne bağlı", payText({ sharePct: 80, until: 4000, untilPct: 50, won: 5 }), ["ilk 4,000.00 $ için %50, sonra %80", "5 kârlı günde bir"]);
same("işlem gününe bağlı", payText({ sharePct: 90, traded: 5 }), ["%90", "5 işlem gününde bir"]);

const due = { days: 14, traded: 5, daysTraded: 3, won: 3, wonMin: 50, daysWon: 3, bestPct: 40, bestDayPct: 62.44, made: 21.1, need: 50, from: "2027-01-16T10:00:00Z", missing: ["wait", "traded", "profit", "best"] };
same("koşullar, nerede olduğu ve yetip yetmediği", conditions(due), [
  ["En erken", "16 Oca", false], ["İşlem yapılan gün", "3 / 5", false], ["En az 50.00 $ kârlı gün", "3 / 3", true],
  ["Hesaptaki kâr", "21.10 $, en az 50.00 $", false], ["En iyi günün payı", "%62.4, en çok %40", false]]);
same("süre işlemle başlar", conditions({ days: 5, weekdays: true, made: 0, missing: ["trade", "profit"] }), [["En erken", "ilk işlemden 5 iş günü sonra", false], ["Hesaptaki kâr", "0.00 $", false]]);
same("limite fazla yakın", conditions({ made: 80, missing: ["room"] }), [["Limite uzaklık", "bakiye toplam limite fazla yakın", false]]);
check("koşulsuz ödeme hemen", conditions({ made: 120 }).length === 0);

console.log(failed ? `${failed} hata` : "hepsi geçti");
if (failed) Deno.exit(1);
