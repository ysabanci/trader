// Which prop account is yours, asked the way an address asks the province
// before its districts: the firm, then that firm's programmes, then the phase
// and the size. Each list holds only what the one before it leaves. The prop
// panel sets an account up with it and the profile dialog fills a profile with
// it, so there is one way of saying it.

import { el, refill, api, money, num0, extLink, figures } from "./core.js";
import { payText } from "./payout.js";

const MARKETS = [["forex", "Forex ve CFD"], ["crypto", "Kripto"], ["futures", "Vadeli (futures)"]];
export const MODE_LABEL = {
  static: "statik",
  trailing_eod: "gün sonu takipli",
  trailing_balance: "bakiye takipli",
  trailing_live: "anlık takipli",
};

// ZONES names the reset zones the server offers (propZones), in a word.
const ZONES = {
  "Europe/Prague": "Prag", "Europe/Berlin": "Berlin", "Europe/London": "Londra", "Europe/Istanbul": "İstanbul", "America/New_York": "New York",
  "America/Chicago": "Chicago", "Asia/Tokyo": "Tokyo", "Australia/Sydney": "Sidney",
};

const two = (v) => String(v || 0).padStart(2, "0");
export const resetTime = (p) => `${two(p.resetHour)}:${two(p.resetMinute)}`;
export const resetText = (p) => `${resetTime(p)} ${ZONES[p.resetZone] || p.resetZone || "UTC"}`;

// rulesOf says a profile's rules the way the card, the dialog and the panel
// all show them: only the ones that are set.
export function rulesOf(p) {
  const out = [];
  if (p.profitTargetPct > 0) out.push(["Hedef", `${p.profitTargetPct}%`]);
  if (p.dailyLossPct > 0) out.push(["Günlük", `${p.dailyLossPct}%${p.dailyPauses ? " (günü durdurur)" : ""} · ${resetText(p)}`]);
  if (p.maxLossPct > 0) out.push(["Toplam", `${p.maxLossPct}% · ${MODE_LABEL[p.maxLossMode] || p.maxLossMode}`]);
  if (p.minTradingDays > 0) out.push(["Asgari gün", num0(p.minTradingDays)]);
  if (p.minProfitableDays > 0) out.push(["Kârlı gün", `${num0(p.minProfitableDays)} × ${p.profitableDayPct}%`]);
  if (p.bestDaySharePct > 0) out.push(["Tutarlılık", `en iyi gün ≤ ${p.bestDaySharePct}%`]);
  return out;
}

export const rule = (k, v) => el("div", { class: "pc-rule" }, [
  el("span", { class: "k", text: k }),
  el("span", { class: "v", text: v, "data-money": /bakiye|net değer/i.test(k) ? "" : null }),
]);

// profileName is a profile as a list names it, its firm said once.
export const profileName = (p) => (p.firm && !p.name.startsWith(p.firm) ? `${p.firm} · ${p.name}` : p.name);

// loadPresets asks each time a form opens: a programme may have been put right
// since the page did.
export const loadPresets = () => api("/api/prop/presets");

// COSTS is what a firm takes for dealing, in the order it is said, with the
// instrument classes (instrument.Class) each covers.
const COSTS = [
  ["forex", "forex", ["forex", "forex_jpy"]], ["metals", "altın ve gümüş", ["metal"]], ["energy", "petrol", ["energy"]],
  ["indices", "endeks", ["index"]], ["crypto", "kripto", ["crypto"]],
];
const share = (v) => `%${String(+v.toFixed(4))}`;

// costOf is what one lot worth value dollars pays, in and out, by the
// instrument's class. The server charges the same (prop.Cost.On).
export function costOf(costs, cls, value) {
  const c = costs?.[(COSTS.find(([, , of]) => of.includes(cls)) || COSTS[3])[0]];
  return c ? (c.lot || 0) + value * (c.pct || 0) / 100 : 0;
}

// lacks is what a firm's markets have not that an instrument needs (it is asked for in
// /api/instrument's words: its market and the name it is listed under): the class where
// the firm has none of it, else the instrument; "" for one that can be dealt in and for
// one nothing is known of. The server refuses the same (prop.Markets.Lacks).
export const CALLED = { forex: "forex", metals: "metal", energy: "enerji", indices: "endeks", crypto: "kripto" };
export function lacks(markets, { market, listed } = {}) {
  const has = markets?.has[market];
  if (!has || has[0] === "*") return "";
  if (!has.length) return CALLED[market];
  return !listed || has.includes(listed) ? "" : listed;
}

// marketNodes names a firm's markets: the few of a class one by one, many of them by
// their number, with the list as its tip.
export function marketNodes(markets) {
  return Object.entries(CALLED).flatMap(([k, name]) => {
    const has = markets.has[k];
    if (!has) return [];
    if (!has.length) return [el("span", { class: "pp-none", text: `${name} yok` })];
    if (has[0] === "*") return [el("span", { text: name })];
    if (has.length > 6) return [el("span", { class: "pp-many", title: has.join(", ") }, [`${name} `, el("b", { text: String(has.length) })])];
    return [el("span", {}, [`${name} `, el("b", { text: has.join(", ") })])];
  });
}

// marketList says the same in lines: the classes it has all or none of, then each with
// the instruments the firm names.
export function marketList(markets) {
  const classes = Object.entries(CALLED).filter(([k]) => markets.has[k]).map(([k, name]) => [name, markets.has[k]]);
  const named = ([, has]) => has.length && has[0] !== "*";
  return [classes.filter((x) => !named(x)).map(([name, has]) => (has.length ? name : `${name} yok`)).join(" · "), ...classes.filter(named).map(([name, has]) => `${name}: ${has.join(", ")}`)].filter(Boolean);
}

// costList is a firm's commission by what is dealt in, none when it takes none.
export const costList = (costs) => COSTS.map(([k, name]) => {
  const c = costs?.[k];
  return c?.lot ? [name, `lot başına ${String(c.lot)} $`] : c?.pct ? [name, share(c.pct)] : null;
}).filter(Boolean);

// costText says it in a line, "" when there is none.
export const costText = (costs) => costList(costs).map((x) => x.join(" ")).join(", ");

// swapText is what a firm does with a position held overnight, in a phrase or two:
// what is charged here, and whether it sells an account without it.
export const swapText = (p) => (!p ? [] : [
  p.unsaid ? "ücretini yazmıyor, burada kesilmez" : !p.takes ? "almıyor" : p.approx ? "alıyor; yaklaşık (FTMO'nun oranları)" : "alıyor; kendi oranlarıyla",
  p.sellsFree ? "swapsız hesabı da var" : null,
].filter(Boolean));

// leverageAt is a programme's leverage on one of its accounts (prop.Leverage.At).
export const leverageAt = (l, funded, size) => (l.where || []).reduce((of, w) => ((funded || !w.funded) && size >= (w.from || 0) ? { ...of, ...w.of } : of), l.of);

// leverList says it class by class, from the least to the most where single instruments
// have their own.
const KIND = [["metals", /^X[A-Z]{2}USD$|^COPPER$/], ["energy", /OIL$|^NATGAS$/], ["indices", /^[A-Z]+\d+$|^DXY$/], ["forex", /^[A-Z]{6}$/], ["crypto", /./]];
const kindOf = (name) => (name in CALLED ? name : KIND.find(([, re]) => re.test(name))[0]);
export function leverList(of) {
  return Object.entries(CALLED).flatMap(([k, name]) => {
    const has = Object.keys(of).filter((n) => kindOf(n) === k).map((n) => of[n]);
    if (!has.length) return [];
    const least = Math.min(...has), most = Math.max(...has);
    return [[name, least === most ? `1:${most}` : `1:${least}–1:${most}`]];
  });
}

export const SECONDHAND = "Kaldıraç firmayı inceleyen sitelerden; kendi panelinle karşılaştır.";

const sizeName = (s) => `${s.initialBalance / 1000}K`;
const feeText = (p, fee) => `${money(fee).replace(/\.00$/, "")} ${{ USD: "$", EUR: "€" }[p.feeCurrency] || p.feeCurrency}`;
const dayText = (iso) => new Date(iso).toLocaleDateString("tr-TR", { day: "numeric", month: "long", year: "numeric" });
const readOn = (iso) => `okundu: ${dayText(iso)}`;

// testsOf is how many tests a programme has before its funded account.
const testsOf = (p) => p.phases.filter((x) => x.profitTargetPct > 0).length;

// nextPhase is the stage that follows a profile's own in its programme, null
// at the last one or for rules typed by hand.
export function nextPhase(list, profile) {
  const p = (list || []).find((x) => x.firm === profile?.firm && x.program === profile?.program);
  const i = p ? p.phases.findIndex((x) => x.phase === profile.phase) : -1;
  return i >= 0 && p.phases[i + 1] ? p.phases[i + 1].phase : null;
}

// aims says what a programme asks, beside its name in the list: two of a
// firm's programmes are often told apart by nothing else.
export function aims(p) {
  const targets = p.phases.map((x) => x.profitTargetPct).filter(Boolean);
  return targets.length ? `hedef ${targets.map((t) => `${t}%`).join(" + ")}` : "doğrudan fonlanmış";
}

// sourceNote is what to know before a programme is chosen, a line to each: the
// price, what can be dealt in, what dealing costs, and where the numbers are from.
function sourceNote(p, size, funded) {
  const line = (name, ...said) => el("div", { class: "pp-fact" }, [el("span", { text: name }), el("div", {}, said)]);
  const said = (text, cls = "") => el("p", { class: cls, text });
  return [
    line("Ücret", ...figures(size.fee ? `${feeText(p, size.fee)}${p.monthly ? ", her ay" : ", tek sefer"}; indirimler hariç` : "yalnız ödeme sayfasında gösteriyor")),
    p.markets ? line("Piyasalar", ...marketNodes(p.markets)) : null,
    costText(p.costs) ? line(p.costs.fundedOnly ? "Komisyon (fonlanınca)" : "Komisyon", ...costList(p.costs).map((x) => el("span", {}, figures(x.join(" "))))) : null,
    p.leverage ? el("div", { class: "pp-fact", title: p.leverage.note || null }, [el("span", { text: "Kaldıraç" }), el("div", {},
      leverList(leverageAt(p.leverage, funded, size.initialBalance)).map((x) => el("span", {}, figures(x.join(" ")))))]) : null,
    p.payout ? line("Kâr payı", ...payText(p.payout).map((x) => el("span", {}, figures(x)))) : null,
    p.swap ? el("div", { class: "pp-fact", title: p.swap.note || null }, [el("span", { text: "Gecelik swap" }), el("div", {}, [
      ...swapText(p.swap).map((text) => el("span", { text })), el("small", { text: readOn(p.swap.read) })])]) : null,
    line("Kaynak", extLink(p.source, new URL(p.source).hostname.replace(/^www\./, "")), " · ", readOn(p.checked || p.read),
      ...[p.markets && extLink(p.markets.page, "piyasa listesi"), p.leverage && extLink(p.leverage.source, "kaldıraç")].filter(Boolean).flatMap((a) => [" · ", a])),
    p.changed ? said("Firma sayfasını o günden sonra değiştirdi, bu sayılar eskimiş olabilir.", "warn") : null,
    p.assumedReset ? said("Sıfırlama saatini yazmıyor; sunucunun gece yarısı varsayıldı, panelinden kontrol et.") : null,
    p.leverage?.secondhand ? said(SECONDHAND) : null,
    p.copied ? said("Bu site otomatik okumaya kapalı, sayılar arama motorundaki kopyasından; satın almadan önce karşılaştır.") : null,
    said(`Demo ${p.markets ? "bu listede olmayanı ve " : ""}kaldıracın yetmediği lotu açtırmaz${costText(p.costs) ? ", komisyonu da keser" : ""}. Geçerli olan her zaman firmanın kendi panelidir.`),
  ];
}

// propPicker builds the steps. onPick is told after each choice: the profile
// the four of them make, or null while one is missing. onOwn, where the rules
// can be typed in instead, is told when the firm is not on the list.
export function propPicker({ onPick = () => {}, onOwn = null } = {}) {
  let list = [], program = null, phase = 0, size = -1;
  const firms = el("select", { class: "pp-firm" }, [el("option", { value: "", text: "Yükleniyor…" })]);
  const programs = el("select", { class: "pp-program", disabled: "" }, [el("option", { value: "", text: "Önce firmanı seç" })]);
  const rest = el("div", { class: "pp-rest" });
  const note = el("div", { class: "dlg-note pp-note", hidden: "" });
  const node = el("div", { class: "pp" }, [el("label", {}, ["Firma", firms]), el("label", {}, ["Program", programs]), rest]);

  const ready = loadPresets().then((got) => {
    list = got;
    refill(firms, el("option", { value: "", text: "Firmanı seç" }),
      ...MARKETS.map(([id, label]) => el("optgroup", { label }, [...new Set(list.filter((p) => p.market === id).map((p) => p.firm))]
        .map((firm) => el("option", { value: firm, text: firm })))),
      onOwn ? el("option", { value: "own", text: "Listede yok, kuralları ben gireceğim" }) : null);
  });

  function profile() {
    if (!program || size < 0) return null;
    const ph = program.phases[phase], s = program.sizes[size];
    // The server lays the three over one another the same way and names them so
    // (prop.Preset.At): a phase's own limits, where it has them, go over the size's,
    // and the one test there is goes by the programme's name.
    const own = Object.fromEntries(["dailyLossPct", "maxLossPct"].filter((k) => ph[k]).map((k) => [k, ph[k]]));
    const tests = testsOf(program), named = tests > 1 || (tests === 1 && phase === tests);
    return { ...program.rules, ...ph, ...s, ...own, id: 0, name: `${program.firm} ${program.program} ${sizeName(s)}${named ? ` · ${ph.phase}` : ""}` };
  }

  function choose(p) {
    program = p;
    phase = 0;
    size = p?.sizes.length === 1 ? 0 : -1; // a size is said, never assumed: the limits hang on it
    paint();
  }

  // A firm's programmes take the place of the last firm's; one alone is taken.
  function pickFirm(firm) {
    firms.value = firm;
    const own = list.filter((p) => p.firm === firm);
    programs.disabled = !own.length;
    refill(programs, own.length === 1 ? null : el("option", { value: "", text: own.length ? "Programını seç" : "Önce firmanı seç" }),
      ...own.map((p) => el("option", { value: p.program, text: `${p.program} · ${aims(p)}` })));
    choose(own.length === 1 ? own[0] : null);
  }

  function pickProgram(name) {
    programs.value = name;
    choose(list.find((p) => p.firm === firms.value && p.program === name) || null);
  }

  const row = (label, items, at, text, pick) => (items.length < 2 ? null : el("div", { class: "pp-row" }, [
    el("span", { text: label }),
    el("div", { class: "tf-chips", role: "group", "aria-label": label }, items.map((x, i) => el("button", {
      type: "button", class: "tf-chip" + (at === i ? " on" : ""), "aria-pressed": String(at === i),
      onclick: () => { pick(i); paint(); rest.querySelector(`[aria-label="${label}"]`)?.children[i]?.focus(); },
    }, text(x)))),
  ]));

  function paint() {
    refill(rest, ...(program ? [
      row("Aşama", program.phases, phase, (x) => x.phase, (i) => { phase = i; }),
      row("Boyut", program.sizes, size, (x) => [el("b", { text: sizeName(x) }), x.fee ? el("small", { text: feeText(program, x.fee) }) : null], (i) => { size = i; }),
    ] : []));
    const p = profile();
    note.hidden = !p;
    refill(note, ...(p ? sourceNote(program, program.sizes[size], phase === program.phases.length - 1) : []));
    onPick(p);
  }

  firms.addEventListener("change", () => {
    const own = firms.value === "own";
    pickFirm(own ? "" : firms.value);
    if (own) { firms.value = "own"; onOwn(); }
  });
  programs.addEventListener("change", () => pickProgram(programs.value));

  // set makes the choices a profile was made of, as far as they still exist.
  function set(p) {
    if (!list.some((x) => x.firm === p.firm)) return;
    pickFirm(p.firm);
    if (!list.some((x) => x.firm === p.firm && x.program === p.program)) return;
    pickProgram(p.program);
    phase = Math.max(0, program.phases.findIndex((x) => x.phase === p.phase));
    size = program.sizes.findIndex((x) => x.initialBalance === p.initialBalance);
    paint();
  }

  return { node, note, ready, set, clear: () => pickFirm(""), untouched: () => !firms.value };
}
