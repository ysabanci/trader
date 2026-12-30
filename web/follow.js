// A demo position's stop that moves by itself, worked out as the server does it
// (internal/store/demo.go: Follow) and from the same prices, so that its line goes
// with the chart between two reads of the account. What counts is the server's.

import { lotCost } from "./core.js";

const tidy = (v) => +v.toPrecision(10);

// evenPrice is where a position makes nothing: its entry, or past it by what
// the commission and the nights take.
export function evenPrice(p) {
  const cost = lotCost(p) / ((p.contract || 1) * (p.rate || 1));
  return tidy(p.entry + (p.side === "short" ? -cost : cost));
}

// follow gives a position as it stands with price, one it could close at now: the
// same one where nothing about its stop moved. A stop that trails keeps its distance
// behind the best price; one that waits for evenAt goes to breakeven, once. It is
// only ever tightened, and never put at or past the price.
export function follow(p, price) {
  if (!(price > 0) || !(p.stop > 0) || !(p.trail > 0 || p.evenAt > 0)) return p;
  const dir = p.side === "short" ? -1 : 1, ahead = (a, b) => dir * (a - b);
  let { stop, evenAt } = p;
  const tighten = (to) => { if (ahead(to, stop) > 0 && ahead(price, to) > 0) stop = to; };
  if (p.trail > 0) tighten(tidy(price - dir * p.trail));
  if (evenAt > 0 && ahead(price, evenAt) >= 0 && ahead(price, evenPrice(p)) > 0) {
    tighten(evenPrice(p));
    evenAt = 0;
  }
  return stop === p.stop && evenAt === p.evenAt ? p : { ...p, stop, evenAt };
}

// canEven is whether a stop still stands where the trade would lose: only then
// is there a way to breakeven.
export const canEven = (p) => p.stop > 0 && (p.side === "short" ? p.stop > evenPrice(p) : p.stop < evenPrice(p));
