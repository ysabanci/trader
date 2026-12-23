// deno run --allow-read web/tests/calendar_test.js
//
// The countdown's states and the rule that decides which releases count. The
// rule mirrors calendar.Prefs.Matches on the server: the pill and the phone
// must agree on what is worth waiting out.
import { calendarStatus, _calendar } from "../calendar.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.log(`✗ ${name} ${detail}`); }
};

const { state, matches, regroup, countdown, clock } = _calendar;
const T = Date.parse("2026-10-19T12:30:00Z");
const ev = (min, cur, impact, title, extra = {}) =>
  ({ ms: T + min * 60000, time: new Date(T + min * 60000).toISOString(), currency: cur, impact, title, ...extra });

state.prefs = { currencies: ["USD", "EUR", "GBP"], impact: "high", leadMin: 15, windowMin: 2, telegram: true, chartLines: true };
state.events = [
  ev(0, "USD", "high", "CPI m/m"),
  ev(0, "USD", "high", "Core CPI m/m"),
  ev(30, "USD", "medium", "Crude Oil Inventories"),
  ev(60, "JPY", "high", "BOJ Policy Rate"),
  ev(90, "ALL", "high", "G20 Meetings"),
  ev(120, "EUR", "high", "ECB Press Conference", { tentative: true }),
  ev(180, "GBP", "holiday", "Bank Holiday", { allDay: true }),
];
regroup();

check("aynı dakikadaki haberler tek grup", state.groups[0].events.length === 2, JSON.stringify(state.groups.map((g) => g.events.length)));
check("turuncu, kırmızı seçiliyken sayılmaz", !matches(state.events[2]));
check("seçilmeyen para birimi sayılmaz", !matches(state.events[3]));
check("ALL her seçimde sayılır", matches(state.events[4]));
check("saatsiz olay geri sayıma girmez", state.groups.every((g) => g.events.every((e) => !e.tentative && !e.allDay)));
check("grup sayısı", state.groups.length === 2, String(state.groups.length));

const mode = (minutesFromT) => calendarStatus(T + minutesFromT * 60000).mode;
check("uyarı süresinden önce: next", mode(-30) === "next", mode(-30));
check("uyarı süresinde: soon", mode(-10) === "soon", mode(-10));
check("pencereye girince: block", mode(-2) === "block", mode(-2));
check("yayından sonra pencere sürer", mode(1.5) === "block", mode(1.5));
check("pencere bitince sıradaki", mode(3) === "next" && calendarStatus(T + 3 * 60000).group.events[0].title === "G20 Meetings");
check("haftanın sonu: idle", mode(200) === "idle", mode(200));

state.prefs = { ...state.prefs, impact: "medium" };
regroup();
check("kırmızı + turuncu: turuncu sayılır", matches(state.events[2]) && state.groups.length === 3);
state.prefs = { ...state.prefs, currencies: [] };
regroup();
check("hepsi: JPY de sayılır", matches(state.events[3]) && state.groups.length === 4);
state.prefs = { ...state.prefs, windowMin: 0, leadMin: 0 };
regroup();
check("pencere yokken hiç block olmaz", mode(0.5) === "next" || mode(0.5) === "idle", mode(0.5));
check("uyarı kapalıyken soon olmaz", mode(-5) === "next", mode(-5));

check("süre biçimi: dakika:saniye", clock(42000) === "0:42" && clock(605000) === "10:05", clock(42000));
check("süre biçimi: saat", countdown(2 * 3600e3 + 14 * 60e3) === "2 sa 14 dk", countdown(2 * 3600e3 + 14 * 60e3));
check("süre biçimi: gün", countdown(26 * 3600e3) === "1 g 2 sa", countdown(26 * 3600e3));

if (failed) {
  console.log(`${failed} kontrol başarısız`);
  Deno.exit(1);
}
console.log("hepsi geçti");
