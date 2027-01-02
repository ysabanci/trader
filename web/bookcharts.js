// The Journal's balance chart: one card, three panels on one time axis — the
// balance each trading day closed on, what each day made, and the drawdown from
// the peak — with the account's own limits drawn across them, so how close the
// account came to a rule is read off the picture rather than worked out.
//
// One series per panel, so no legend: each panel's title names it. The limits
// are labelled where they are drawn. Colours come from the page's tokens (up,
// down, accent), so both themes follow. The sheet is the table view.

import { el } from "./core.js";

const NS = "http://www.w3.org/2000/svg";
function svg(tag, attrs = {}, kids = []) {
  const n = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) if (v !== null && v !== undefined) n.setAttribute(k, String(v));
  for (const c of kids) n.append(c);
  return n;
}

// Panel heights and the gaps between them, in px. The balance gets the room:
// it is the one the others explain.
const H = { eq: 150, pnl: 72, dd: 56, gap: 22, axis: 18, top: 16 };
const GUTTER = 64; // right-hand price labels, as on the chart
const LEFT = 4;

// ticks picks up to three round values across lo..hi.
function ticks(lo, hi) {
  if (!(hi > lo)) return [lo];
  const raw = (hi - lo) / 2;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) || raw;
  const out = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) out.push(v);
  return out.length ? out : [lo, hi];
}

// scale maps lo..hi onto a panel from its bottom (y0 + h) to its top (y0),
// padded so the extremes do not sit on the edge.
function scale(lo, hi, y0, h, pad = 0.08) {
  if (!(hi > lo)) { lo -= 1; hi += 1; }
  const p = (hi - lo) * pad;
  const a = lo - p, b = hi + p;
  return (v) => y0 + h - ((v - a) / (b - a)) * h;
}

// bar is a column from the baseline to v, its data end rounded and the end
// on the baseline square.
function bar(x, w, yBase, yVal, cls) {
  const up = yVal < yBase;
  const h = Math.abs(yBase - yVal);
  const r = Math.min(2, w / 2, h);
  const top = up ? yVal : yBase, bot = up ? yBase : yVal;
  const d = up
    ? `M${x},${bot}V${top + r}Q${x},${top} ${x + r},${top}H${x + w - r}Q${x + w},${top} ${x + w},${top + r}V${bot}Z`
    : `M${x},${top}V${bot - r}Q${x},${bot} ${x + r},${bot}H${x + w - r}Q${x + w},${bot} ${x + w},${bot - r}V${top}Z`;
  return svg("path", { d, class: cls });
}

// refLine draws a limit across a panel, named at its right end.
// A second name within a line's height of one already written goes under its
// line instead of over it, so two limits close together stay readable.
function refLine(g, x0, x1, y, cls, text, taken = []) {
  g.append(svg("line", { x1: x0, x2: x1, y1: y, y2: y, class: `bc-ref ${cls}` }));
  if (!text) return;
  let ty = y - 4;
  if (taken.some((t) => Math.abs(t - ty) < 12)) ty = y + 12;
  taken.push(ty);
  g.append(svg("text", { x: x1 - 4, y: ty, class: `bc-ref-t ${cls}`, "text-anchor": "end" }, [document.createTextNode(text)]));
}

// clean drops float dust and negative zero, so an axis never reads "−0".
const clean = (v) => (Math.abs(v) < 1e-9 ? 0 : v);

// paidOut is what a funded account paid out on a day, for its tip: the balance fell by
// it and nothing was lost.
const paidOut = (d, o) => (d.taken > 0 ? [el("span", { text: `Çekilen ${o.money(d.taken)}` })] : []);

// balanceChart returns the card. days come from equityDays(); o carries the
// account's start balance, its limits in dollars and fractions, and the
// page's formatters. With o.sum they come from totalDays(): several accounts,
// whose line is what they made together, from nothing.
export function balanceChart(days, o) {
  const card = el("section", { class: "bk-card bc-card" });
  const NAME = o.sum ? "Toplam K/Z" : "Bakiye", DROP = o.sum ? "Zirveden düşüş" : "Drawdown";
  const head = el("div", { class: "bc-head" }, [
    el("h3", { text: o.title || "Bakiye ve drawdown", title: "işlem günleri · K/Z'si girilmiş işlemler" }),
  ]);
  card.append(head);
  const priced = days.filter((d) => d.pnl !== null);
  if (priced.length < 2) {
    card.append(el("p", { class: "bc-empty", text: "Grafik için K/Z'si girilmiş en az iki işlem günü gerekiyor." }));
    return card;
  }
  const host = el("div", { class: "bc-host" });
  const tip = el("div", { class: "bc-tip", hidden: "" });
  host.append(tip);
  card.append(host);

  let lastW = 0, frame = 0;
  // Drawn on the next frame, not inside the observer: drawing changes the
  // card's height, and doing it in the callback makes the browser report a
  // ResizeObserver loop as an error.
  const ro = new ResizeObserver(() => {
    if (!host.isConnected) { ro.disconnect(); return; }
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const w = Math.floor(host.clientWidth);
      if (w && w !== lastW) { lastW = w; draw(w); }
    });
  });
  ro.observe(host);

  function draw(W) {
    host.querySelector("svg")?.remove();
    const n = days.length;
    const plotR = W - GUTTER;
    const step = (plotR - LEFT) / n;
    const X = (i) => LEFT + (i + 0.5) * step;
    const y0eq = H.top, y0pnl = y0eq + H.eq + H.gap, y0dd = y0pnl + H.pnl + H.gap;
    const total = y0dd + H.dd + H.axis;
    const root = svg("svg", { width: W, height: total, class: "bc-svg", role: "img",
      "aria-label": `${NAME} ${n} işlem günü boyunca ${o.money(days[0].balance)} → ${o.money(days.at(-1).balance)}; en kötü ${DROP.toLowerCase()} ${o.pct(Math.min(...days.map((d) => d.dd)))}` });
    const grid = svg("g", { class: "bc-grid" });
    const marks = svg("g");
    root.append(grid, marks);

    const label = (y, text, cls = "") => grid.append(svg("text", { x: plotR + 6, y: y + 3.5, class: `bc-tick bc-ytick ${cls}` }, [document.createTextNode(text)]));
    const title = (y, text) => grid.append(svg("text", { x: LEFT + 2, y: y - 6, class: "bc-ptitle" }, [document.createTextNode(text)]));
    const hline = (y) => grid.append(svg("line", { x1: LEFT, x2: plotR, y1: y, y2: y, class: "bc-gl" }));

    // 1. The balance, between the start and the profit target.
    const targetBal = o.target > 0 ? o.start + o.target : null;
    const bals = days.map((d) => d.balance);
    const lo = Math.min(o.start, ...bals), hi = Math.max(o.start, targetBal ?? -Infinity, ...bals);
    const ye = scale(lo, hi, y0eq, H.eq);
    title(y0eq, NAME);
    // The start is always on the axis; a round tick too close to it gives way.
    for (const v of ticks(lo, hi)) {
      hline(ye(v));
      if (Math.abs(ye(v) - ye(o.start)) >= 12) label(ye(v), o.compact(clean(v)));
    }
    label(ye(o.start), o.compact(o.start));
    const names = [];
    refLine(marks, LEFT, plotR, ye(o.start), "bc-start", o.sum ? "" : "Başlangıç", names);
    if (targetBal !== null) refLine(marks, LEFT, plotR, ye(targetBal), "bc-target", "Kâr hedefi", names);
    const pts = days.map((d, i) => `${X(i).toFixed(1)},${ye(d.balance).toFixed(1)}`);
    const floor = y0eq + H.eq;
    marks.append(svg("path", { d: `M${X(0)},${floor}L${pts.join("L")}L${X(n - 1)},${floor}Z`, class: "bc-eq-area" }));
    marks.append(svg("polyline", { points: pts.join(" "), class: "bc-eq-line" }));
    // A payout is marked where it lowered the line: a fall with no loss under it.
    days.forEach((d, i) => { if (d.taken > 0) marks.append(svg("circle", { cx: X(i), cy: ye(d.balance), r: 3.5, class: "bc-paid" })); });

    // 2. What each day made, against the daily loss limit.
    const pnls = priced.map((d) => d.pnl);
    const plo = Math.min(0, -(o.dailyLimit || 0), ...pnls), phi = Math.max(0, ...pnls);
    const yp = scale(plo, phi, y0pnl, H.pnl, 0.06);
    title(y0pnl, "Günlük K/Z");
    // The extremes are named only where they clear the zero label.
    hline(yp(0)); label(yp(0), "0");
    if (yp(0) - yp(phi) > 12) label(yp(phi), o.compact(phi));
    if (plo < 0 && yp(plo) - yp(0) > 12) label(yp(plo), o.compact(plo));
    if (o.dailyLimit > 0) refLine(marks, LEFT, plotR, yp(-o.dailyLimit), "bc-limit", "Günlük limit");
    const bw = Math.max(1, Math.min(14, step - 2)); // a 2px gap between columns
    days.forEach((d, i) => {
      if (d.pnl === null || d.pnl === 0) return;
      marks.append(bar(X(i) - bw / 2, bw, yp(0), yp(d.pnl), d.pnl > 0 ? "bc-up" : "bc-down"));
    });

    // 3. The drawdown from the peak, against its limit.
    const dds = days.map((d) => d.dd);
    const dlo = Math.min(...dds, -(o.maxDD || 0)), dhi = 0;
    const yd = scale(dlo, dhi, y0dd, H.dd, 0.04);
    title(y0dd, DROP);
    hline(yd(0)); label(yd(0), o.sum ? "0" : "0%");
    label(yd(dlo), o.pct(dlo));
    if (o.maxDD > 0) refLine(marks, LEFT, plotR, yd(-o.maxDD), "bc-limit", "Drawdown limiti");
    const dpts = days.map((d, i) => `${X(i).toFixed(1)},${yd(d.dd).toFixed(1)}`);
    marks.append(svg("path", { d: `M${X(0)},${yd(0)}L${dpts.join("L")}L${X(n - 1)},${yd(0)}Z`, class: "bc-dd-area" }));
    marks.append(svg("polyline", { points: dpts.join(" "), class: "bc-dd-line" }));

    // The time axis: first, middle and last day.
    const ya = y0dd + H.dd + 13;
    for (const i of [...new Set([0, Math.floor((n - 1) / 2), n - 1])]) {
      const anchor = i === 0 ? "start" : i === n - 1 ? "end" : "middle";
      grid.append(svg("text", { x: i === 0 ? LEFT : i === n - 1 ? plotR : X(i), y: ya, class: "bc-tick", "text-anchor": anchor }, [document.createTextNode(o.day(days[i].date))]));
    }

    // Hover: one crosshair through the three panels, a ringed dot on the
    // balance, and the day's figures in a tip.
    const cross = svg("line", { y1: y0eq, y2: y0dd + H.dd, class: "bc-cross", visibility: "hidden" });
    const dot = svg("circle", { r: 4, class: "bc-dot", visibility: "hidden" });
    const hit = svg("rect", { x: LEFT, y: 0, width: plotR - LEFT, height: total, class: "bc-hit" });
    root.append(cross, dot, hit);
    const show = (ev) => {
      const r = root.getBoundingClientRect();
      const i = Math.max(0, Math.min(n - 1, Math.floor((ev.clientX - r.left - LEFT) / step)));
      const d = days[i];
      const x = X(i);
      cross.setAttribute("x1", x); cross.setAttribute("x2", x); cross.setAttribute("visibility", "visible");
      dot.setAttribute("cx", x); dot.setAttribute("cy", ye(d.balance)); dot.setAttribute("visibility", "visible");
      tip.replaceChildren(
        el("b", { text: o.day(d.date, true) }),
        el("span", { text: `${NAME} ${o.money(d.balance)}` }),
        el("span", { class: d.pnl === null ? "" : `dir ${d.pnl > 0 ? "pos" : d.pnl < 0 ? "neg" : ""}`, text: `Gün ${d.pnl === null ? "—" : o.signed(d.pnl)}` }),
        el("span", { text: `${DROP} ${o.pct(d.dd)}${d.n ? ` · ${d.n} işlem` : ""}` }),
        ...paidOut(d, o),
      );
      tip.hidden = false;
      const tw = tip.offsetWidth;
      tip.style.left = `${Math.min(Math.max(0, x + 12 + tw > plotR ? x - 12 - tw : x + 12), W - tw)}px`;
      tip.style.top = `${y0eq}px`;
    };
    const hide = () => { cross.setAttribute("visibility", "hidden"); dot.setAttribute("visibility", "hidden"); tip.hidden = true; };
    hit.addEventListener("pointermove", show);
    hit.addEventListener("pointerdown", show);
    hit.addEventListener("pointerleave", hide);
    host.prepend(root);
  }
  return card;
}

// balanceLine is the balance alone, for a page that opens on the figure
// itself: one line in the page's ink, no axis. The start is drawn, since
// above or below it is what the eye asks, and the goal while it is near
// enough not to flatten the line; the day under the pointer names its
// figures, and door(day) says where a press on it goes, if anywhere. least is the
// span under which a line is drawn level: two dollars off a start of five thousand
// are no cliff. lead(v) moves its last point to v, for a line that ends on now.
export function balanceLine(days, o) {
  const host = el("div", { class: "bl-host" });
  const tip = el("div", { class: "bc-tip", hidden: "" });
  host.append(tip);
  let last = "", frame = 0;
  const ro = new ResizeObserver(() => {
    if (!host.isConnected) { ro.disconnect(); return; }
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const w = Math.floor(host.clientWidth), h = Math.floor(host.clientHeight);
      if (w && h && last !== `${w}x${h}`) { last = `${w}x${h}`; draw(w, h); }
    });
  });
  ro.observe(host);
  host.lead = (v) => {
    const end = days.at(-1), [w, h] = last.split("x").map(Number);
    if (!end.now || Math.abs(end.balance - v) < 0.005) return;
    end.balance = v;
    if (w && tip.hidden) draw(w, h); // one being read stays as it is
  };

  function draw(W, H0) {
    host.querySelector("svg")?.remove();
    const n = days.length, bals = days.map((d) => d.balance), top = 18, bottom = 22, edge = 5;
    // A day's points stand where their time is (date is then a moment); days, trading
    // or not, a step apart.
    const from = days[0].date, long = o.timed && days.at(-1).date - from;
    const X = (i) => edge + (long > 0 ? (days[i].date - from) / long : i / (n - 1)) * (W - 2 * edge);
    const low = Math.min(o.start, ...bals), high = Math.max(o.start, ...bals);
    const goal = o.goal > high && o.goal - high <= 1.5 * (high - low) ? o.goal : 0;
    const slack = goal ? 0 : Math.max(0, (o.least || 0) - (high - low)) / 2;
    const y = scale(low - slack, (goal || high) + slack, top, H0 - top - bottom, 0.06);
    const root = svg("svg", { width: W, height: H0, class: "bc-svg", role: "img",
      "aria-label": o.timed ? `Bugün ${o.money(days[0].balance)} → ${o.money(days.at(-1).balance)}` : `Bakiye ${n} işlem gününde ${o.money(days[0].balance)} → ${o.money(days.at(-1).balance)}` });
    const pts = days.map((d, i) => `${X(i).toFixed(1)},${y(d.balance).toFixed(1)}`);
    const text = (x, ty, t, anchor) => svg("text", { x, y: ty, class: "bc-tick", "text-anchor": anchor }, [document.createTextNode(t)]);
    // A level's name goes where the balance leaves it the most room: at the
    // left or the right end, over its line or under it.
    const near = (from, to, ty) => Math.min(...days.map((d, i) => [X(i), y(d.balance)]).flatMap(([x, py], i, all) => {
      const [nx, ny] = all[i + 1] || [x, py];
      return Array.from({ length: 16 }, (_, k) => [x + ((nx - x) * k) / 16, py + ((ny - py) * k) / 16]);
    }).filter(([x]) => x >= from && x <= to).map(([, py]) => Math.abs(py - ty)));
    const level = (v, name, t) => {
      const wide = t.length * 6.5, spots = [[0, -5, "start"], [W, -5, "end"], [0, 14, "start"], [W, 14, "end"]]
        .map(([x, dy, anchor]) => ({ x, dy, anchor, room: near(x ? W - wide : 0, x || wide, y(v) + dy - 4) }));
      const best = spots.find((s) => s.room > 10) || spots.reduce((a, b) => (b.room > a.room ? b : a));
      // Where there is no room at all it is edged in the ground's colour, and
      // reads over the line.
      const label = text(best.x, y(v) + best.dy, t, best.anchor);
      label.classList.add("bl-name");
      return { rule: svg("line", { x1: 0, x2: W, y1: y(v), y2: y(v), class: `bl-level ${name}` }), label };
    };
    const levels = [level(o.start, "start", o.startText), ...(goal ? [level(goal, "goal", o.goalText)] : [])];
    root.append(
      ...levels.map((l) => l.rule),
      svg("polyline", { points: pts.join(" "), class: "bl-line" }),
      ...days.flatMap((d, i) => (d.taken > 0 ? [svg("circle", { cx: X(i), cy: y(d.balance), r: 3.5, class: "bc-paid" })] : [])),
      ...levels.map((l) => l.label),
      svg("circle", { cx: X(n - 1), cy: y(bals.at(-1)), r: 3.5, class: "bl-end" }),
      ...(days[0].date === days.at(-1).date ? [] : [text(0, H0 - 5, o.day(days[0].date), "start")]), text(W, H0 - 5, o.day(days.at(-1).date), "end"),
    );
    const cross = svg("line", { y1: top, y2: H0 - bottom, class: "bc-cross", visibility: "hidden" });
    const dot = svg("circle", { r: 4, class: "bl-end", visibility: "hidden" });
    const hit = svg("rect", { x: 0, y: 0, width: W, height: H0, class: "bc-hit" });
    root.append(cross, dot, hit);
    let at = null; // the day under the pointer
    const show = (ev) => {
      const r = root.getBoundingClientRect();
      const px = ev.clientX - r.left;
      let i = Math.max(0, Math.min(n - 1, Math.round(((px - edge) / (W - 2 * edge)) * (n - 1))));
      if (o.timed) i = days.reduce((best, _, k) => (Math.abs(X(k) - px) <= Math.abs(X(best) - px) ? k : best), 0);
      const d = days[i], x = X(i);
      cross.setAttribute("x1", x); cross.setAttribute("x2", x); cross.setAttribute("visibility", "visible");
      dot.setAttribute("cx", x); dot.setAttribute("cy", y(d.balance)); dot.setAttribute("visibility", "visible");
      tip.replaceChildren(
        el("b", { text: o.day(d.date, true) }),
        el("span", { text: d.now || d.worth ? `Net değer ${o.money(d.balance)}` : `Bakiye ${o.money(d.balance)}` }),
        // A point no trade made: where the account began, or where it is now.
        ...(d.n || Number.isFinite(d.pnl) ? [el("span", { class: d.pnl === null ? "" : `dir ${d.pnl > 0 ? "pos" : d.pnl < 0 ? "neg" : ""}`, text: `Gün ${d.pnl === null ? "—" : o.signed(d.pnl)}` })] : []),
        ...(d.n ? [el("span", { text: `${d.n} işlem` })] : []),
        ...paidOut(d, o),
        ...(o.door?.(d) ? [el("span", { class: "bl-door", text: "işlemleri aç ›" })] : []),
      );
      at = d;
      hit.style.cursor = o.door?.(d) ? "pointer" : "";
      tip.hidden = false;
      const tw = tip.offsetWidth;
      tip.style.left = `${Math.min(Math.max(0, x + 12 + tw > W ? x - 12 - tw : x + 12), W - tw)}px`;
      tip.style.top = "0px";
    };
    const hide = () => { cross.setAttribute("visibility", "hidden"); dot.setAttribute("visibility", "hidden"); tip.hidden = true; };
    hit.addEventListener("pointermove", show); hit.addEventListener("pointerdown", show); hit.addEventListener("pointerleave", hide);
    // A finger that slides along the line reads it; one that lifts where it fell opens.
    hit.addEventListener("click", () => at && o.door?.(at)?.());
    host.prepend(root);
  }
  return host;
}
