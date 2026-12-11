// The command palette: one box that reaches everything, opened with ⌘K (or
// Ctrl+K). Typing finds instruments and commands together — "btc" opens the
// chart, "journal" the journal, "seans" the session boxes — so the screen can
// keep fewer buttons without anything becoming unreachable. Opened empty, it
// offers the symbols looked at last, so ⌘K ↵ goes back to the previous one.

import { el, api, guard, ticker, venue } from "./core.js";
import { recentSymbols } from "./recent.js";

const state = {
  commands: [],     // [{ label, hint, keys, run, words }]
  openSymbol: null, // (symbol) => opens it on the chart
  current: () => "", // the chart's symbol, left out of the recent ones
  node: null,
  items: [],
  cursor: 0,
  seq: 0,
};

// fold makes matching forgiving of Turkish letters and case: "seans" finds
// "Seans kutuları", "gunluk" finds "Günlük".
const fold = (s) => s.toLocaleLowerCase("tr").replace(/[çğıöşü]/g, (c) => ({ ç: "c", ğ: "g", ı: "i", ö: "o", ş: "s", ü: "u" })[c]);

export function registerCommands(list) {
  for (const c of list) state.commands.push({ ...c, words: fold(`${c.label} ${c.words || ""}`) });
}

export function initPalette({ openSymbol, current }) {
  state.openSymbol = openSymbol;
  if (current) state.current = current;
  document.addEventListener("keydown", (ev) => {
    if ((ev.metaKey || ev.ctrlKey) && !ev.altKey && ev.code === "KeyK") {
      ev.preventDefault();
      state.node ? close() : open();
    }
  });
}

export function open() {
  close();
  const input = el("input", { type: "text", class: "pal-input", placeholder: "Sembol ya da komut ara…  (BTC, journal, seans kutuları, 15m)", "aria-label": "Komut ara", autocomplete: "off", spellcheck: "false" });
  const list = el("div", { class: "pal-list", role: "listbox" });
  const box = el("div", { class: "pal", role: "dialog", "aria-label": "Komut çubuğu" }, [input, list,
    el("div", { class: "pal-foot", text: "↑↓ seç · ↵ aç · Esc kapat" })]);
  const shade = el("div", { class: "pal-shade", onclick: (ev) => { if (ev.target === shade) close(); } }, [box]);
  document.body.append(shade);
  state.node = shade;
  input.addEventListener("input", () => search(input.value));
  input.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") { ev.preventDefault(); close(); }
    else if (ev.key === "ArrowDown") { ev.preventDefault(); move(1); }
    else if (ev.key === "ArrowUp") { ev.preventDefault(); move(-1); }
    else if (ev.key === "Enter") { ev.preventDefault(); choose(state.items[state.cursor]); }
  });
  search("");
  input.focus();
}

export function close() {
  state.node?.remove();
  state.node = null;
  state.items = [];
}

function move(d) {
  if (!state.items.length) return;
  state.cursor = (state.cursor + d + state.items.length) % state.items.length;
  render();
}

function choose(item) {
  if (!item) return;
  close();
  Promise.resolve(item.run()).catch(() => {});
}

const search = guard(async (q) => {
  const seq = ++state.seq;
  const f = fold(q.trim());
  const cmds = state.commands
    .map((c) => ({ c, at: f ? c.words.indexOf(f) : 0 }))
    .filter((x) => x.at >= 0)
    .sort((a, b) => a.at - b.at)
    .slice(0, f ? 8 : 12)
    .map(({ c }) => ({ kind: "cmd", label: c.label, hint: c.hint || "", keys: c.keys || "", run: c.run }));
  const recent = f ? [] : recentSymbols().filter((s) => s !== state.current()).slice(0, 5).map((s) => ({
    kind: "sym", label: ticker(s), hint: ["Son bakılan", venue(s)].filter(Boolean).join(" · "),
    run: () => state.openSymbol?.(s),
  }));
  state.items = [...recent, ...cmds];
  state.cursor = 0;
  render();
  if (!f || f.length < 2) return;
  let hits = [];
  try { hits = await api(`/api/symbols?q=${encodeURIComponent(q.trim())}&limit=8`); } catch { return; }
  if (seq !== state.seq || !state.node) return;
  const syms = (hits || []).map((m) => ({
    kind: "sym", label: ticker(m.symbol), hint: [m.name, venue(m.symbol)].filter(Boolean).join(" · "),
    run: () => state.openSymbol?.(m.symbol),
  }));
  // An instrument typed by name is what was meant more often than a command
  // that happens to contain the letters.
  state.items = [...syms, ...cmds];
  render();
});

function render() {
  const list = state.node?.querySelector(".pal-list");
  if (!list) return;
  list.replaceChildren(...state.items.map((it, i) => el("div", {
    class: "pal-item" + (i === state.cursor ? " on" : ""), role: "option", "aria-selected": String(i === state.cursor),
    onpointerenter: () => { state.cursor = i; render(); },
    onclick: () => choose(it),
  }, [
    el("span", { class: "pal-kind " + it.kind, text: it.kind === "sym" ? "Sembol" : "Komut" }),
    el("span", { class: "pal-label", text: it.label }),
    el("span", { class: "pal-hint", text: it.hint }),
    it.keys ? el("kbd", { text: it.keys }) : null,
  ])));
  if (!state.items.length) list.append(el("div", { class: "pal-empty", text: "Sonuç yok" }));
  list.querySelector(".pal-item.on")?.scrollIntoView({ block: "nearest" });
}
