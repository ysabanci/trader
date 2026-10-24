// The indicators on one chart: overlays drawn over the candles, oscillators in
// panes of their own below, a legend row for each, and the two panels that
// manage them — search to add, settings to tune.
//
// A class rather than module state so that each chart of a multi-chart layout
// can carry its own set. The maths and the catalogue live in indmath.js.

import { el, css, svg, uid, placeMenu } from "./core.js";
import { PALETTE } from "./tools.js";
import { INDICATORS, GROUPS, defaultParams, cleanParams, searchIndicators, migrateLegacy, matchScore, fold } from "./indmath.js";

const LWC = window.LightweightCharts;

// The price pane keeps most of the height however many oscillators are open:
// one takes a fifth, two a third between them.
const MAIN_STRETCH = 3.5;

// The order further copies of an overlay take their colours in.
const ROTATION = ["--series-1", "--series-2", "--series-4", "--series-6", "--series-3", "--series-7", "--series-5", "--series-8"];

export const ICON = {
  eye: ["M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z", "M12 14.6a2.6 2.6 0 100-5.2 2.6 2.6 0 000 5.2z"],
  eyeOff: ["M3 3l18 18", "M10.6 6.1A10 10 0 0112 6c6.4 0 10 6 10 6a17 17 0 01-3.2 3.9M6.6 6.6C3.8 8.4 2 12 2 12s3.6 6.5 10 6.5c1.6 0 3-.4 4.2-.9"],
  gear: ["M12 15a3 3 0 100-6 3 3 0 000 6z", "M19.4 15a1.7 1.7 0 00.3 1.8l.1.1a2 2 0 11-2.8 2.8l-.1-.1a1.7 1.7 0 00-1.8-.3 1.7 1.7 0 00-1 1.5V21a2 2 0 11-4 0v-.1a1.7 1.7 0 00-1.1-1.5 1.7 1.7 0 00-1.8.3l-.1.1a2 2 0 11-2.8-2.8l.1-.1a1.7 1.7 0 00.3-1.8 1.7 1.7 0 00-1.5-1H3a2 2 0 110-4h.1a1.7 1.7 0 001.5-1.1 1.7 1.7 0 00-.3-1.8l-.1-.1a2 2 0 112.8-2.8l.1.1a1.7 1.7 0 001.8.3H9a1.7 1.7 0 001-1.5V3a2 2 0 114 0v.1a1.7 1.7 0 001 1.5 1.7 1.7 0 001.8-.3l.1-.1a2 2 0 112.8 2.8l-.1.1a1.7 1.7 0 00-.3 1.8V9a1.7 1.7 0 001.5 1H21a2 2 0 110 4h-.1a1.7 1.7 0 00-1.5 1z"],
  close: ["M6 6l12 12", "M18 6L6 18"],
};

export class IndicatorSet {
  // chart    the lightweight-charts instance
  // stage    the element the chart sits in; pane legends are placed in it
  // legend   where the price pane's rows go
  // bars     () => the bars to compute over (replay-aware)
  // digits   () => the instrument's price precision
  // store    localStorage key prefix — one per chart
  // onLayout (priceHeight|null) => called when the price pane's height may
  //          have changed; null when it fills the chart
  // onChange () => called after the set changed (added, removed, hidden…)
  // extras   switches that sit in the same list but are not computed here
  //          (volume, key levels): {key, name, title, group, on(), set(on),
  //          settings?(anchor)}
  constructor({ chart, stage, legend, bars, digits, store = "indicators", onLayout, onChange, extras = [] }) {
    this.chart = chart;
    this.stage = stage;
    this.legend = legend;
    this.bars = bars;
    this.digits = digits;
    this.storeKey = store;
    this.onLayout = onLayout || (() => {});
    this.onChange = onChange || (() => {});
    this.extras = extras;
    this.list = [];             // {id, type, params, colors, hidden}
    this.mounted = new Map();   // id -> {series: {key: api}, out: {key: values[]}, sub, legend}
    this.allHidden = false;
    this.hover = null;          // time under the crosshair, or null for the latest bar
    this.paneCount = 1;
    // The chart resizes its panes on the frame after its own size changes, so
    // the legends are placed now and once more after that frame.
    this.observer = new ResizeObserver(() => { this.place(); requestAnimationFrame(() => this.place()); });
    this.observer.observe(stage);
  }

  /* ── persistence ───────────────────────────────────────────────── */

  // restore replaces whatever is on the chart with what was saved; calling it
  // again reloads rather than adding a second copy of everything.
  restore() {
    for (const inst of this.list) this.unmount(inst);
    this.list = [];
    let saved = null;
    try { saved = JSON.parse(localStorage.getItem(`${this.storeKey}.v2`) || "null"); } catch { /* unreadable */ }
    if (!Array.isArray(saved)) {
      // The fixed menu this replaced kept a list of keys.
      try { saved = migrateLegacy(JSON.parse(localStorage.getItem(this.storeKey) || "[]")); } catch { saved = []; }
    }
    try { this.allHidden = localStorage.getItem(`${this.storeKey}.hidden`) === "1"; } catch { /* private mode */ }
    for (const s of saved) {
      if (!INDICATORS[s?.type]) continue;
      this.list.push({ id: uid(), type: s.type, params: cleanParams(s.type, s.params), colors: s.colors || {}, hidden: !!s.hidden });
    }
    for (const inst of this.list) if (this.visible(inst)) this.mount(inst);
    this.recompute();
    this.layout();
    this.render();
  }

  save() {
    try {
      localStorage.setItem(`${this.storeKey}.v2`, JSON.stringify(this.list.map(({ type, params, colors, hidden }) => ({ type, params, colors, hidden }))));
      localStorage.setItem(`${this.storeKey}.hidden`, this.allHidden ? "1" : "0");
    } catch { /* a preference, not data: losing it costs a click */ }
  }

  /* ── the set ───────────────────────────────────────────────────── */

  visible(inst) { return !inst.hidden && !this.allHidden; }

  add(type, params) {
    const def = INDICATORS[type];
    if (!def) return null;
    // A second EMA in the first one's blue would be two lines nobody can tell
    // apart, so another copy of a one-line overlay takes a colour not yet on
    // the chart. Kept as the theme token, so it follows a theme change.
    const colors = {};
    if (def.pane === "main" && def.outputs.length === 1 && this.list.some((x) => x.type === type)) {
      const used = new Set(this.list.flatMap((x) => INDICATORS[x.type].outputs.map((o) => this.colorOf(x, o).toLowerCase())));
      const pick = ROTATION.find((t) => css(t) && !used.has(css(t).toLowerCase()));
      if (pick) colors[def.outputs[0].key] = pick;
    }
    const inst = { id: uid(), type, params: cleanParams(type, { ...defaultParams(type, this.list), ...params }), colors, hidden: false };
    this.list.push(inst);
    // Adding one is asking to see indicators, so a hidden set comes back.
    if (this.allHidden) this.setAllHidden(false);
    else { this.mount(inst); this.compute(inst); }
    this.changed();
    return inst;
  }

  remove(id) {
    const i = this.list.findIndex((x) => x.id === id);
    if (i < 0) return;
    this.unmount(this.list[i]);
    this.list.splice(i, 1);
    this.changed();
  }

  toggle(id) {
    const inst = this.find(id);
    if (!inst) return;
    inst.hidden = !inst.hidden;
    if (this.visible(inst)) { this.mount(inst); this.compute(inst); } else this.unmount(inst);
    this.changed();
  }

  setAllHidden(hidden) {
    this.allHidden = hidden;
    for (const inst of this.list) {
      if (this.visible(inst)) { this.mount(inst); this.compute(inst); } else this.unmount(inst);
    }
    this.changed();
  }

  setParams(id, params) {
    const inst = this.find(id);
    if (!inst) return;
    inst.params = cleanParams(inst.type, { ...inst.params, ...params });
    const m = this.mounted.get(id);
    if (m) {
      this.styleSeries(inst, m);
      this.compute(inst);
    }
    this.changed();
  }

  setColor(id, key, color) {
    const inst = this.find(id);
    if (!inst) return;
    inst.colors = { ...inst.colors, [key]: color };
    const m = this.mounted.get(id);
    if (m) { this.styleSeries(inst, m); this.compute(inst); }
    this.changed();
  }

  reset(id) {
    const inst = this.find(id);
    if (!inst) return;
    inst.params = cleanParams(inst.type, defaultParams(inst.type, this.list.filter((x) => x !== inst)));
    inst.colors = {};
    const m = this.mounted.get(id);
    if (m) { this.styleSeries(inst, m); this.compute(inst); }
    this.changed();
  }

  find(id) { return this.list.find((x) => x.id === id) || null; }

  changed() {
    this.layout();
    this.render();
    this.save();
    this.onChange();
  }

  /* ── on the chart ──────────────────────────────────────────────── */

  mount(inst) {
    if (this.mounted.has(inst.id)) return;
    const def = INDICATORS[inst.type];
    const sub = def.pane === "sub";
    // A pane index one past the last asks the chart for a new pane.
    let pane = sub ? this.chart.panes().length : 0;
    const series = {};
    for (const o of def.outputs) {
      const s = this.chart.addSeries(o.type === "histogram" ? LWC.HistogramSeries : LWC.LineSeries, this.seriesOptions(inst, o), pane);
      series[o.key] = s;
      if (sub) pane = s.getPane().paneIndex();
    }
    const m = { series, out: {}, sub, legend: null, levels: [] };
    if (def.levels) {
      const first = series[def.outputs.find((o) => o.type !== "histogram")?.key || def.outputs[0].key];
      m.levels = def.levels.map((price) => first.createPriceLine({
        price, color: css("--text-muted"), lineWidth: 1, lineStyle: LWC.LineStyle.Dotted, axisLabelVisible: false,
      }));
    }
    if (sub) {
      m.legend = el("div", { class: "chart-legend ind-legend ind-sub" });
      this.stage.append(m.legend);
      const node = series[def.outputs[0].key].getPane().getHTMLElement();
      if (node) this.observer.observe(node);
    }
    this.mounted.set(inst.id, m);
  }

  unmount(inst) {
    const m = this.mounted.get(inst.id);
    if (!m) return;
    // The last series leaving a pane takes the pane with it.
    for (const s of Object.values(m.series)) this.chart.removeSeries(s);
    m.legend?.remove();
    this.mounted.delete(inst.id);
  }

  seriesOptions(inst, o) {
    const def = INDICATORS[inst.type];
    const precision = Number.isFinite(def.precision) ? def.precision : this.digits();
    const opts = {
      color: this.colorOf(inst, o),
      priceLineVisible: false,
      // The price pane would fill up with labels; in its own pane the value on
      // the axis is the reading.
      lastValueVisible: def.pane === "sub",
      crosshairMarkerVisible: false,
      priceFormat: { type: "price", precision, minMove: Math.pow(10, -precision) },
    };
    if (o.type !== "histogram") {
      opts.lineWidth = o.width || 1.5;
      opts.lineStyle = o.dash ? LWC.LineStyle.Dashed : LWC.LineStyle.Solid;
    }
    // A bounded oscillator keeps its whole scale: 30 and 70 mean something
    // only when they sit in the same place every time.
    if (def.range) {
      const [lo, hi] = def.range;
      opts.autoscaleInfoProvider = () => ({ priceRange: { minValue: lo, maxValue: hi } });
    }
    return opts;
  }

  styleSeries(inst, m) {
    const def = INDICATORS[inst.type];
    for (const o of def.outputs) m.series[o.key]?.applyOptions(this.seriesOptions(inst, o));
  }

  // colorOf resolves an output's colour: one picked by hand (a hex), one given
  // by rotation (a theme token), or the catalogue's default.
  colorOf(inst, o, down = false) {
    const own = inst.colors?.[down ? `${o.key}Down` : o.key];
    if (own) return own.startsWith("--") ? css(own) : own;
    return css(down ? o.colorDown || o.color : o.color);
  }

  compute(inst) {
    const m = this.mounted.get(inst.id);
    if (!m) return;
    const def = INDICATORS[inst.type];
    const bars = this.bars();
    m.out = def.calc(bars, inst.params);
    for (const o of def.outputs) {
      const vals = m.out[o.key] || [];
      const up = this.colorOf(inst, o), down = this.colorOf(inst, o, true);
      const data = [];
      for (let k = 0; k < bars.length; k++) {
        const v = vals[k];
        if (!Number.isFinite(v)) continue;
        data.push(o.type === "histogram" ? { time: bars[k].time, value: v, color: (v >= 0 ? up : down) + "b3" } : { time: bars[k].time, value: v });
      }
      m.series[o.key].setData(data);
    }
  }

  recompute() {
    for (const inst of this.list) this.compute(inst);
    this.values();
  }

  // updateLast is the live-tick path: the maths reruns (cheap), but only the
  // newest point is handed to the chart.
  updateLast() {
    const bars = this.bars();
    if (!bars.length) return;
    const t = bars[bars.length - 1].time;
    for (const inst of this.list) {
      const m = this.mounted.get(inst.id);
      if (!m) continue;
      const def = INDICATORS[inst.type];
      m.out = def.calc(bars, inst.params);
      for (const o of def.outputs) {
        const v = m.out[o.key]?.[bars.length - 1];
        if (!Number.isFinite(v)) continue;
        m.series[o.key].update(o.type === "histogram"
          ? { time: t, value: v, color: this.colorOf(inst, o, v < 0) + "b3" }
          : { time: t, value: v });
      }
    }
    if (this.hover === null) this.values();
  }

  // remount rebuilds every series — after a theme change, whose colours the
  // defaults follow.
  remount() {
    for (const inst of this.list) this.unmount(inst);
    for (const inst of this.list) if (this.visible(inst)) this.mount(inst);
    this.recompute();
    this.changed();
  }

  /* ── panes ─────────────────────────────────────────────────────── */

  layout() {
    // Panes follow the list's order, whatever order they were shown in.
    const subs = this.list.filter((i) => this.mounted.get(i.id)?.sub);
    subs.forEach((inst, k) => {
      const m = this.mounted.get(inst.id);
      const first = Object.values(m.series)[0];
      const at = first.getPane().paneIndex();
      if (at !== k + 1) this.chart.swapPanes(at, k + 1);
    });
    const panes = this.chart.panes();
    // Proportions are set when the number of panes changes, and left alone
    // otherwise, so a separator dragged by hand stays where it was put.
    if (panes.length !== this.paneCount) {
      this.paneCount = panes.length;
      panes.forEach((p, i) => p.setStretchFactor(i === 0 ? MAIN_STRETCH : 1));
    }
    this.place();
    // The chart lays panes out on its next frame; place again once it has.
    requestAnimationFrame(() => this.place());
  }

  // place puts each oscillator's legend at the top of its pane, and tells the
  // owner how tall the price pane now is.
  place() {
    const panes = this.chart.panes();
    const top = this.stage.getBoundingClientRect().top;
    for (const inst of this.list) {
      const m = this.mounted.get(inst.id);
      if (!m?.sub || !m.legend) continue;
      const node = Object.values(m.series)[0].getPane().getHTMLElement();
      if (node) m.legend.style.top = `${Math.round(node.getBoundingClientRect().top - top) + 4}px`;
    }
    this.onLayout(panes.length > 1 ? panes[0].getHeight() : null);
  }

  /* ── legend ────────────────────────────────────────────────────── */

  setHover(time) {
    this.hover = time ?? null;
    this.values();
  }

  render() {
    const main = [];
    if (this.allHidden && (this.list.length || this.extras.some(shownExtra))) {
      main.push(el("div", { class: "ind-row ind-pill" }, [
        el("button", {
          type: "button", class: "ind-show-all", title: "Göstergeleri göster (⌥H)",
          text: `ƒx ${this.list.length + this.extras.filter(shownExtra).length} gösterge gizli · göster`,
          onclick: () => this.setAllHidden(false),
        }),
      ]));
    } else {
      for (const x of this.extras) if (shownExtra(x)) main.push(this.extraRow(x));
      for (const inst of this.list) {
        const m = this.mounted.get(inst.id);
        const row = this.row(inst);
        if (m?.sub) m.legend.replaceChildren(row);
        else main.push(row);
      }
    }
    this.legend.replaceChildren(...main);
    this.values();
  }

  row(inst) {
    const def = INDICATORS[inst.type];
    const on = this.mounted.has(inst.id);
    const btn = (icon, title, fn, cls = "") => el("button", {
      type: "button", class: `ind-act ${cls}`, title, "aria-label": title,
      onclick: (ev) => { ev.stopPropagation(); fn(ev); },
    }, [svg(icon)]);
    return el("div", { class: `ind-row${on ? "" : " off"}`, "data-id": inst.id }, [
      el("button", {
        type: "button", class: "ind-name", title: `${def.title} — ayarlar`,
        text: def.label(inst.params),
        onclick: (ev) => this.openSettings(inst.id, ev.currentTarget),
      }),
      el("span", { class: "ind-vals" }),
      el("span", { class: "ind-acts" }, [
        btn(on ? ICON.eye : ICON.eyeOff, on ? "Gizle" : "Göster", () => this.toggle(inst.id)),
        btn(ICON.gear, "Ayarlar", (ev) => this.openSettings(inst.id, ev.currentTarget.closest(".ind-row"))),
        btn(ICON.close, "Kaldır", () => this.remove(inst.id), "danger"),
      ]),
    ]);
  }

  extraRow(x) {
    // A switch with settings of its own opens them the way an indicator does.
    const settings = x.settings || null;
    return el("div", { class: "ind-row", "data-extra": x.key }, [
      settings
        ? el("button", { type: "button", class: "ind-name", title: `${x.name} — ayarlar`, text: x.name, onclick: (ev) => settings(ev.currentTarget) })
        : el("span", { class: "ind-name static", text: x.name }),
      el("span", { class: "ind-acts" }, [
        settings ? el("button", {
          type: "button", class: "ind-act", title: "Ayarlar", "aria-label": `${x.name}: ayarlar`,
          onclick: (ev) => { ev.stopPropagation(); settings(ev.currentTarget.closest(".ind-row")); },
        }, [svg(ICON.gear)]) : null,
        el("button", {
          type: "button", class: "ind-act danger", title: `${x.name}: kapat`, "aria-label": `${x.name}: kapat`,
          onclick: (ev) => { ev.stopPropagation(); x.set(false); this.render(); },
        }, [svg(ICON.close)]),
      ]),
    ]);
  }

  // values writes each row's readings for the bar under the crosshair, or the
  // newest bar when there is none — a legend that empties when the pointer
  // leaves says nothing exactly when one glances at it.
  values() {
    const bars = this.bars();
    if (!bars.length) return;
    let i = bars.length - 1;
    if (this.hover !== null) {
      let lo = 0, hi = bars.length - 1;
      while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (bars[mid].time <= this.hover) lo = mid; else hi = mid - 1;
      }
      i = lo;
    }
    for (const inst of this.list) {
      const m = this.mounted.get(inst.id);
      const host = (m?.sub ? m.legend : this.legend)?.querySelector(`.ind-row[data-id="${inst.id}"] .ind-vals`);
      if (!host) continue;
      if (!m) { host.replaceChildren(); continue; }
      const def = INDICATORS[inst.type];
      const precision = Number.isFinite(def.precision) ? def.precision : this.digits();
      host.replaceChildren(...def.outputs.map((o) => {
        const v = m.out[o.key]?.[i];
        return el("span", {
          style: `color:${o.type === "histogram" ? this.colorOf(inst, o, v < 0) : this.colorOf(inst, o)}`,
          text: Number.isFinite(v) ? v.toFixed(precision) : "—",
        });
      }));
    }
  }

  /* ── settings ──────────────────────────────────────────────────── */

  openSettings(id, anchor) {
    closePanel();
    const inst = this.find(id);
    if (!inst) return;
    const def = INDICATORS[inst.type];
    let timer = 0;
    const apply = (key, value) => {
      clearTimeout(timer);
      // Typing "200" passes through 2 and 20; the series is rebuilt once the
      // number settles rather than at each digit.
      timer = setTimeout(() => { this.setParams(id, { [key]: value }); head.textContent = def.label(this.find(id).params); }, 180);
    };
    const head = el("span", { text: def.label(inst.params) });
    const grid = el("div", { class: "style-grid" });
    for (const p of def.params) {
      grid.append(el("label", { text: p.label }));
      if (p.type === "select") {
        grid.append(el("select", { onchange: (ev) => apply(p.key, ev.target.value) },
          p.options.map(([k, label]) => el("option", { value: k, text: label, selected: inst.params[p.key] === k ? "selected" : null }))));
      } else {
        grid.append(el("input", {
          type: "number", min: p.min, max: p.max, step: p.step, value: inst.params[p.key],
          oninput: (ev) => { if (ev.target.value !== "") apply(p.key, ev.target.value); },
        }));
      }
    }
    for (const o of def.outputs) {
      const keys = o.type === "histogram" ? [[o.key, `${o.label} +`], [`${o.key}Down`, `${o.label} −`]] : [[o.key, o.label]];
      for (const [key, label] of keys) {
        grid.append(el("label", { text: label }));
        const current = () => (key.endsWith("Down") ? this.colorOf(this.find(id), o, true) : this.colorOf(this.find(id), o));
        const sw = el("div", { class: "swatches" });
        const paint = () => sw.replaceChildren(...PALETTE.map((c) => el("button", {
          type: "button", class: c.toLowerCase() === current().toLowerCase() ? "on" : "", style: `background:${c}`, title: c,
          onclick: () => { this.setColor(id, key, c); paint(); },
        })));
        paint();
        grid.append(sw);
      }
    }
    const panel = el("div", { class: "popover ind-settings" }, [
      el("div", { class: "pop-head" }, [head, el("button", { type: "button", class: "ghost", text: "✕", "aria-label": "Kapat", onclick: closePanel })]),
      el("div", { class: "pop-sub muted", text: def.title + (def.pane === "sub" ? " · alt panel" : "") }),
      grid,
      el("div", { class: "ind-set-foot" }, [
        el("button", { type: "button", class: "ghost", text: "Varsayılan", onclick: () => { this.reset(id); this.openSettings(id, anchor); } }),
        el("span", { class: "spacer" }),
        el("button", { type: "button", class: "ghost danger", text: "Kaldır", onclick: () => { closePanel(); this.remove(id); } }),
      ]),
    ]);
    openPanel(panel, anchor);
  }

  /* ── search ────────────────────────────────────────────────────── */

  openSearch(anchor) {
    // The button toggles its own chart's search; another chart's ƒx closes
    // this one and opens its own.
    const was = closePanel();
    if (was?.kind === "ind-search" && was.owner === this) return;
    const input = el("input", { type: "search", class: "ind-q", placeholder: "Gösterge ara — RSI, ortalama, ATR…", autocomplete: "off", spellcheck: "false" });
    const results = el("div", { class: "ind-results" });
    let items = [];
    let active = 0;
    const count = (type) => this.list.filter((x) => x.type === type).length;
    const indicatorItem = (type, d) => {
      const n = count(type);
      return el("button", {
        type: "button", class: "ind-item",
        onclick: () => { this.add(type); draw(); input.focus(); },
      }, [
        el("b", { text: d.name }),
        el("span", { class: "muted", text: d.title }),
        d.pane === "sub" ? el("span", { class: "ind-badge", text: "alt panel" }) : null,
        n ? el("span", { class: "ind-count", text: `×${n}` }) : null,
      ]);
    };
    const extraItem = (x) => el("button", {
      type: "button", class: "ind-item",
      onclick: () => { x.set(!x.on()); this.render(); draw(); input.focus(); },
    }, [
      el("b", { text: x.name }),
      el("span", { class: "muted", text: x.title }),
      el("span", { class: "ind-badge", text: x.on() ? "açık" : "kapalı" }),
    ]);
    const draw = () => {
      const q = fold(input.value.trim());
      const found = searchIndicators(input.value);
      const extras = this.extras
        .map((x) => [x, matchScore(q, x.name, [x.title])])
        .filter(([, score]) => score !== null);
      items = [];
      const blocks = [];
      if (q) {
        // A typed query is answered best match first, in one list: "hacim"
        // must offer Volume before VWAP, whose title merely mentions it.
        const ranked = [
          ...extras.map(([x, score]) => ({ score, node: () => extraItem(x) })),
          ...found.map(([type, d, score]) => ({ score, node: () => indicatorItem(type, d) })),
        ].sort((a, b) => a.score - b.score);
        for (const r of ranked) { const n = r.node(); items.push(n); blocks.push(n); }
      } else {
        const groups = [...GROUPS, ...new Set(extras.map(([x]) => x.group))];
        for (const g of groups) {
          const inGroup = found.filter(([, d]) => d.group === g);
          const ex = extras.filter(([x]) => x.group === g);
          if (!inGroup.length && !ex.length) continue;
          blocks.push(el("div", { class: "ind-group", text: g }));
          for (const [type, d] of inGroup) { const n = indicatorItem(type, d); items.push(n); blocks.push(n); }
          for (const [x] of ex) { const n = extraItem(x); items.push(n); blocks.push(n); }
        }
      }
      if (!items.length) blocks.push(el("div", { class: "muted ind-empty", text: "Eşleşen gösterge yok" }));
      results.replaceChildren(...blocks);
      active = Math.min(active, Math.max(0, items.length - 1));
      items.forEach((n, k) => n.classList.toggle("active", k === active));
    };
    input.addEventListener("input", () => { active = 0; draw(); });
    input.addEventListener("keydown", (ev) => {
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
        ev.preventDefault();
        if (!items.length) return;
        active = (active + (ev.key === "ArrowDown" ? 1 : items.length - 1)) % items.length;
        items.forEach((n, k) => n.classList.toggle("active", k === active));
        items[active].scrollIntoView({ block: "nearest" });
      } else if (ev.key === "Enter") {
        ev.preventDefault();
        items[active]?.click();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        closePanel();
      }
    });
    const panel = el("div", { class: "popover ind-search", "data-kind": "ind-search" }, [
      el("div", { class: "pop-head" }, [input]),
      results,
      el("div", { class: "ind-hint muted", text: "↵ ekle · ↑↓ seç · Esc kapat · ⌥H tümünü gizle" }),
    ]);
    draw();
    openPanel(panel, anchor, this);
    input.focus();
  }
}

// shownExtra: a switch earns a legend row when it is on and has something to
// show — volume on a forex pair, which has none, would be a row about nothing.
const shownExtra = (x) => x.on() && (x.available ? x.available() : true);

/* ── floating panels ──────────────────────────────────────────────── */

// One panel at a time, closed by a click anywhere else or by Escape.
let panel = null;
let panelOwner = null;

export function openPanel(node, anchor, owner = null) {
  document.body.append(node);
  placeMenu(node, anchor, 6);
  panel = node;
  panelOwner = owner;
  setTimeout(() => document.addEventListener("pointerdown", outside, true), 0);
  document.addEventListener("keydown", escape, true);
}

// closePanel reports which panel it closed and whose it was, so a toggle
// button can tell "close mine" from "open mine".
export function closePanel() {
  if (!panel) return null;
  const was = { kind: panel.dataset.kind || "", owner: panelOwner };
  panel.remove();
  panel = null;
  panelOwner = null;
  document.removeEventListener("pointerdown", outside, true);
  document.removeEventListener("keydown", escape, true);
  return was;
}

// A press on an ƒx button is left to its click, which toggles.
function outside(ev) {
  if (panel && !panel.contains(ev.target) && !ev.target.closest?.("[data-ind-toggle]")) closePanel();
}

function escape(ev) {
  if (ev.key === "Escape" && panel) { ev.stopPropagation(); closePanel(); }
}
