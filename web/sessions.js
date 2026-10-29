// ICT sessions on the New York clock.
//
// The windows are New York times because that is how ICT defines them, and
// they are the ones the TFO "ICT Killzones" indicator draws on TradingView —
// the boxes a trader here already reads every day. They match internal/journal
// Sessions() so a box on the chart and a trade's session tag cannot disagree.
// Minutes, not hours: New York's morning killzone opens at 09:30.
//
// to < from means the window crosses New York midnight. The colours and the
// short names are the ones that indicator shows on the trader's TradingView,
// measured off a screenshot of it.
//
//   deno run --allow-read web/tests/sessions_test.js

export const KILLZONES = [
  { name: "Asya", short: "ASIA", from: 20 * 60, to: 0, color: "#6b7a96" },
  { name: "Londra", short: "LNDN", from: 2 * 60, to: 5 * 60, color: "#f23645" },
  { name: "NY AM", short: "NYAM", from: 9 * 60 + 30, to: 11 * 60, color: "#089981" },
  { name: "NY öğle", short: "NYL", from: 12 * 60, to: 13 * 60, color: "#f9a825" },
  { name: "NY PM", short: "NYPM", from: 13 * 60 + 30, to: 16 * 60, color: "#e040fb" },
];

// US daylight saving, as in force since 2007: from the second Sunday of March
// at 02:00 local (07:00 UTC) to the first Sunday of November at 02:00 local
// (06:00 UTC). Computed once per year; the painter calls nyHour for every bar
// in view on every frame, and an Intl formatter there costs more than the
// whole rest of the frame.
const years = new Map(); // year -> {start, end} in epoch seconds

function dstRange(year) {
  let r = years.get(year);
  if (r) return r;
  const nthSunday = (month, n) => {
    const first = new Date(Date.UTC(year, month, 1)).getUTCDay();
    return 1 + ((7 - first) % 7) + 7 * (n - 1);
  };
  r = {
    start: Date.UTC(year, 2, nthSunday(2, 2), 7) / 1000,
    end: Date.UTC(year, 10, nthSunday(10, 1), 6) / 1000,
  };
  years.set(year, r);
  return r;
}

// Bars arrive in time order, so the year is almost always the previous
// call's; remembering its bounds avoids a Date per bar.
let cached = { from: Infinity, to: -Infinity, range: null };

function rangeFor(t) {
  if (t < cached.from || t >= cached.to) {
    const year = new Date(t * 1000).getUTCFullYear();
    cached = {
      from: Date.UTC(year, 0, 1) / 1000,
      to: Date.UTC(year + 1, 0, 1) / 1000,
      range: dstRange(year),
    };
  }
  return cached.range;
}

// nyOffsetHours is New York's offset from UTC at epoch second t: -4 while
// daylight saving is in force, -5 otherwise.
export function nyOffsetHours(t) {
  const r = rangeFor(t);
  return t >= r.start && t < r.end ? -4 : -5;
}

// nyHour is the hour on the New York clock at epoch second t.
export function nyHour(t) {
  return Math.floor(nyMinute(t) / 60);
}

// nyMinute is the minute of the day on the New York clock at epoch second t.
export function nyMinute(t) {
  return (((Math.floor(t / 60) + nyOffsetHours(t) * 60) % 1440) + 1440) % 1440;
}

function inWindow(z, m) {
  return z.from <= z.to ? m >= z.from && m < z.to : m >= z.from || m < z.to;
}

// killzoneAt returns the session epoch second t falls in, or undefined.
export function killzoneAt(t) {
  const m = nyMinute(t);
  return KILLZONES.find((z) => inWindow(z, m));
}
