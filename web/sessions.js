// ICT killzones on the New York clock.
//
// The windows are New York hours because that is how ICT defines them, and
// they match internal/journal Sessions() so a band on the chart and a trade's
// session tag cannot disagree. They used to be fixed UTC hours, which is right
// only while New York is on standard time: from March to November every band
// sat an hour late.
//
// to < from means the window crosses New York midnight.
//
//   deno run --allow-read web/tests/sessions_test.js

export const KILLZONES = [
  { name: "Asya", from: 19, to: 1, color: "#4dd0e1" },
  { name: "Londra", from: 2, to: 5, color: "#26a69a" },
  { name: "NY AM", from: 7, to: 10, color: "#e0a93b" },
  { name: "Londra kapanış", from: 10, to: 12, color: "#c77dff" },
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
  return (((Math.floor(t / 3600) + nyOffsetHours(t)) % 24) + 24) % 24;
}

function inWindow(z, h) {
  return z.from <= z.to ? h >= z.from && h < z.to : h >= z.from || h < z.to;
}

// killzoneAt returns the killzone epoch second t falls in, or undefined.
export function killzoneAt(t) {
  const h = nyHour(t);
  return KILLZONES.find((z) => inWindow(z, h));
}
