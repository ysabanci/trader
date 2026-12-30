// The ready-made names of the Journal's lists, by way of trading: a set puts its
// own on the lists the cards choose from and takes them off again. What a person
// has added themself, and what a trade is filed under, a set leaves alone. Pure,
// so it is tested without a page (web/tests/booksets_test.js).
//
// Whether a set is on is read off the lists: nothing else is stored.

export const SETS = [
  { name: "Genel", setup: ["Kırılım", "Geri çekilme", "Trend devamı", "Dönüş", "Yatay piyasa", "Haber"], session: ["Asya", "Londra", "New York", "Seans dışı"] },
  { name: "Destek-direnç", setup: ["Destekten dönüş", "Dirençten dönüş", "Kırılım ve tekrar test", "Çift tepe/dip", "Omuz baş omuz", "Üçgen", "Bayrak"] },
  { name: "İndikatör", setup: ["Ortalama kesişimi", "Ortalamadan dönüş", "RSI uyumsuzluğu", "MACD kesişimi", "Bollinger sıkışması", "VWAP dönüşü"] },
  { name: "SMC", setup: ["Order block", "FVG doldurma", "Likidite süpürme", "BOS sonrası geri çekilme", "CHoCH dönüşü"] },
  { name: "ICT", setup: ["MMXM Buy Model", "MMXM Sell Model", "Sweep + CHoCH + FVG", "Order Block retest", "Silver Bullet FVG"],
    session: ["Asya", "London KZ", "NY AM KZ", "Silver Bullet", "London Close", "NY PM", "Killzone dışı"] },
  { name: "Fibonacci", setup: ["61.8 geri çekilme", "78.6 geri çekilme", "Uzatma hedefi"] },
];
const KINDS = ["setup", "session"], REST = "Diğer"; // the name for what fits none stays last

const same = (a, b) => a.toLowerCase() === b.toLowerCase();
const has = (list, v) => (list || []).some((x) => same(x, v));

export const isOn = (set, lists) => KINDS.every((k) => (set[k] || []).every((v) => has(lists[k], v)));

// turned is the lists with a set put on, or taken off when it is on. used says
// whether a trade is filed under a name of a list: such a name stays, as one that
// another set brings does. A trade always has a session to be filed under.
export function turned(lists, set, used) {
  const out = { ...lists }, off = isOn(set, lists);
  const others = off ? SETS.filter((o) => o !== set && isOn(o, lists)) : [];
  for (const k of KINDS) {
    if (!set[k]) continue;
    const now = lists[k] || [];
    if (off) {
      out[k] = now.filter((v) => !has(set[k], v) || used(k, v) || others.some((o) => has(o[k], v)));
      continue;
    }
    const add = set[k].filter((v) => !has(now, v)), end = now.at(-1) === REST ? now.length - 1 : now.length;
    out[k] = [...now.slice(0, end), ...add, ...now.slice(end)];
  }
  if (set.session && !out.session.length) out.session = [...SETS[0].session];
  return out;
}
