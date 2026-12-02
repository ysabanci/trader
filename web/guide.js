// The guide page: the words of guidetext.js laid out with a table of contents
// and a search box. Drawing tools and indicators are listed from their own
// catalogues (tools.js, indmath.js), with their real icons and names, so the
// guide cannot describe a tool the rail does not have or miss one it does.
//
// Built once, on first opening — nobody pays for it until they ask for help.

import { el, svg, ICON } from "./core.js";
import { TOOLS, TOOL_GROUPS } from "./tools.js";
import { INDICATORS, GROUPS, fold } from "./indmath.js";
import { SECTIONS, TOOL_NOTES, INDICATOR_NOTES } from "./guidetext.js";

// The icons the guide shows for controls that are icons on screen. Same paths
// as the controls themselves, so what is described is what is seen.
const ICONS = {
  layout: ["M4 5h16v14H4z", "M12 5v14M12 12h8"],
  bell: ["M6 10a6 6 0 0112 0c0 5 2 6 2 6H4s2-1 2-6M10 20a2 2 0 004 0"],
  cursor: ["M5 3l14 8-6 1.5L10 19z"],
  groups: ["M4 19L20 6"],
  gear: ICON.gear,
  undo: ["M9 14L4 9l5-5M4 9h9a7 7 0 010 14H8"],
  redo: ["M15 14l5-5-5-5M20 9h-9a7 7 0 000 14h5"],
  list: ["M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01"],
  trash: ["M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14"],
  eye: ICON.eye,
  close: ICON.close,
  magnet: ["M6 4v8a6 6 0 0012 0V4h-4v8a2 2 0 01-4 0V4zM6 8h4M14 8h4"],
  lock: ["M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 017 0v3"],
  camera: ["M4 8.5h3.2L9 6h6l1.8 2.5H20V18H4z", "M15.2 13a3.2 3.2 0 11-6.4 0 3.2 3.2 0 016.4 0z"],
  replay: ["M11 6.5L4.5 12l6.5 5.5zM19.5 6.5L13 12l6.5 5.5z"],
  indicators: ["M4 19h16M5 15l4-5 4 3 6-8", "M16 5h3v3"],
  sessions: ["M3.5 6h7v8h-7zM13.5 10h7v8h-7z"],
  candles: ["M7 3v3M7 16v5M17 3v6M17 17v4M5 6h4v10H5zM15 9h4v8h-4z"],
  pencil: ["M4 20h4L19 9l-4-4L4 16zM13.5 6.5l4 4"],
  shield: ["M12 3l7 3v5.5c0 4.4-3 8-7 9.5-4-1.5-7-5.1-7-9.5V6z"],
  user: ["M15.5 8.5a3.5 3.5 0 11-7 0 3.5 3.5 0 017 0zM5 20c.8-3.6 3.6-5.5 7-5.5s6.2 1.9 7 5.5"],
  theme: ["M12 4a8 8 0 100 16 8 8 0 000-16zM12 4v16"],
};

// rich turns **bold** and `code` into nodes. Text only — never HTML — so the
// guide's own words cannot inject anything either.
function rich(text) {
  return String(text).split(/(\*\*[^*]+\*\*|`[^`]+`)/g).filter(Boolean).map((part) => {
    if (part.startsWith("**")) return el("b", { text: part.slice(2, -2) });
    if (part.startsWith("`")) return el("code", { text: part.slice(1, -1) });
    return document.createTextNode(part);
  });
}

// chip draws a control the way it looks on screen.
function chip(ui) {
  if (!ui) return el("span", { class: "g-ui empty" });
  if (ui.startsWith("svg:")) return el("span", { class: "g-ui icon" }, [svg(ICONS[ui.slice(4)] || ICONS.cursor)]);
  return el("span", { class: "g-ui", text: ui });
}

function keycaps(spec) {
  return el("span", { class: "g-keys" }, spec.split(" ").map((k) => el("kbd", { text: k })));
}

// A unit is the smallest thing search shows or hides; it remembers its
// sub-heading so the heading shows whenever something under it does.
function unit(node, text, heading) {
  node.classList.add("g-unit");
  node.dataset.search = fold(text);
  node.gHeading = heading;
  return node;
}

// itemRow lays out one term. In a list where nothing is a control there is no
// chip column at all, rather than an empty one pushing the text inwards.
function itemRow(it, heading, plain = false) {
  return unit(el("div", { class: "g-item" }, [
    plain ? null : chip(it.ui),
    el("div", { class: "g-def" }, [el("div", { class: "g-term" }, rich(it.t)), el("div", { class: "g-desc" }, rich(it.d))]),
  ]), `${it.ui || ""} ${it.t} ${it.d}`, heading);
}

function toolBlocks() {
  const out = [];
  for (const group of TOOL_GROUPS) {
    const h = el("h4", { class: "g-sub", text: group.name });
    out.push(h);
    const rows = group.items.map((def) => {
      const how = def.freehand ? "basılı tutup çiz" : def.points === -1 ? "çok nokta · çift tıkla bitir" : `${def.points} tık`;
      return unit(el("div", { class: "g-item g-tool" }, [
        el("span", { class: "g-ui icon tool" }, [svg(def.icon)]),
        el("div", { class: "g-def" }, [
          el("div", { class: "g-term" }, [
            el("span", { text: def.name }),
            el("span", { class: "g-meta", text: how }),
            def.shortcut ? keycaps(def.shortcut) : null,
          ]),
          el("div", { class: "g-desc" }, rich(TOOL_NOTES[def.key] || "")),
        ]),
      ]), `${def.name} ${group.name} ${def.shortcut || ""} ${TOOL_NOTES[def.key] || ""}`, h);
    });
    out.push(el("div", { class: "g-items" }, rows));
  }
  return out;
}

function indicatorBlocks() {
  const out = [];
  for (const g of GROUPS) {
    const list = Object.entries(INDICATORS).filter(([, d]) => d.group === g);
    if (!list.length) continue;
    const h = el("h4", { class: "g-sub", text: g });
    out.push(h);
    out.push(el("div", { class: "g-items" }, list.map(([type, d]) => {
      const params = d.params.map((p) => {
        const def = p.type === "select" ? p.options.find(([k]) => k === p.def)?.[1] : p.def;
        return `${p.label} ${def}`;
      }).join(" · ");
      return unit(el("div", { class: "g-item g-ind" }, [
        el("span", { class: "g-ui", text: d.name }),
        el("div", { class: "g-def" }, [
          el("div", { class: "g-term" }, [
            el("span", { text: d.title }),
            el("span", { class: "g-meta", text: d.pane === "sub" ? "alt panel" : "fiyat panelinde" }),
          ]),
          el("div", { class: "g-desc" }, rich(INDICATOR_NOTES[type] || "")),
          params ? el("div", { class: "g-params", text: `Varsayılan: ${params}` }) : null,
        ]),
      ]), `${d.name} ${d.title} ${(d.aliases || []).join(" ")} ${INDICATOR_NOTES[type] || ""}`, h);
    })));
  }
  return out;
}

function renderSection(s) {
  const nodes = [];
  let heading = null;
  for (const b of s.blocks) {
    if (b.h) {
      heading = el("h4", { class: "g-sub", text: b.h });
      nodes.push(heading);
    } else if (b.p) {
      nodes.push(unit(el("p", { class: "g-p" }, rich(b.p)), b.p, heading));
    } else if (b.steps) {
      nodes.push(el("ol", { class: "g-steps" }, b.steps.map((st) => unit(el("li", {}, rich(st)), st, heading))));
    } else if (b.items) {
      const items = b.glossary ? [...b.items].sort((x, y) => x.t.localeCompare(y.t, "tr")) : b.items;
      const plain = !items.some((it) => it.ui);
      nodes.push(el("div", { class: "g-items" + (plain ? " plain" : "") + (b.glossary ? " g-glossary" : "") },
        items.map((it) => itemRow(it, heading, plain))));
    } else if (b.keys) {
      nodes.push(el("div", { class: "g-items g-keytable" }, b.keys.map((k) =>
        unit(el("div", { class: "g-item" }, [keycaps(k.k), el("div", { class: "g-desc" }, rich(k.d))]), `${k.k} ${k.d}`, heading))));
    } else if (b.tip || b.warn) {
      const text = b.tip || b.warn;
      nodes.push(unit(el("div", { class: `g-callout ${b.warn ? "warn" : "tip"}` }, [
        el("span", { class: "g-callout-k", text: b.warn ? "Dikkat" : "İpucu" }), el("span", {}, rich(text)),
      ]), text, heading));
    } else if (b.tools) {
      nodes.push(...toolBlocks());
    } else if (b.indicators) {
      nodes.push(...indicatorBlocks());
    }
  }
  const section = el("section", { class: "g-section", id: `kilavuz-${s.id}` }, [
    el("h2", { class: "g-h", text: s.title }),
    s.lead ? el("p", { class: "g-lead" }, rich(s.lead)) : null,
    ...nodes,
  ]);
  section.dataset.title = fold(`${s.title} ${s.lead || ""}`);
  return section;
}

// filter shows what matches the query and hides the rest: a unit whose text
// holds every word of it, every unit of a section whose title does, and the
// headings and lists left with something in them.
function filter(body, q, count) {
  const words = fold(q.trim()).split(/\s+/).filter(Boolean);
  let shown = 0;
  for (const sec of body.querySelectorAll(".g-section")) {
    const whole = words.length && words.every((w) => sec.dataset.title.includes(w));
    let any = false;
    for (const u of sec.querySelectorAll(".g-unit")) {
      const hit = !words.length || whole || words.every((w) => u.dataset.search.includes(w));
      u.hidden = !hit;
      if (hit) { any = true; if (words.length) shown++; }
    }
    for (const h of sec.querySelectorAll(".g-sub")) h.hidden = false;
    if (words.length) {
      for (const h of sec.querySelectorAll(".g-sub")) {
        h.hidden = ![...sec.querySelectorAll(".g-unit")].some((u) => u.gHeading === h && !u.hidden);
      }
    }
    for (const list of sec.querySelectorAll(".g-items, .g-steps")) {
      list.hidden = ![...list.children].some((c) => !c.hidden);
    }
    const lead = sec.querySelector(".g-lead");
    if (lead) lead.hidden = !!words.length && !whole;
    sec.hidden = !!words.length && !any;
  }
  count.textContent = words.length ? (shown ? `${shown} sonuç` : "") : "";
  body.querySelector(".g-none").hidden = !words.length || shown > 0;
}

// onSection hears which section a contents link opened, for the address
// (/kilavuz/demo-hesap); showSection scrolls to one named by an address.
let sectionHook = () => {};
export function showSection(id) {
  document.getElementById(`kilavuz-${id}`)?.scrollIntoView({ block: "start" });
}

export function renderGuide(root, { onSection } = {}) {
  if (onSection) sectionHook = onSection;
  if (root.dataset.built) return;
  root.dataset.built = "1";

  const body = el("div", { class: "guide-body" }, [
    ...SECTIONS.map(renderSection),
    el("p", { class: "g-none muted", hidden: "", text: "Bu aramayla eşleşen bir şey yok. Daha kısa ya da başka bir kelime dene." }),
  ]);
  const count = el("span", { class: "guide-count muted" });
  const search = el("input", {
    type: "search", class: "guide-search", placeholder: "Kılavuzda ara — alarm, FVG, kısayol…",
    "aria-label": "Kılavuzda ara", autocomplete: "off", spellcheck: "false",
  });
  let timer = 0;
  search.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      filter(body, search.value, count);
      main.scrollTop = 0;
    }, 120);
  });
  search.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && search.value) { ev.stopPropagation(); search.value = ""; filter(body, "", count); }
  });

  const links = SECTIONS.map((s) => el("a", {
    href: `#kilavuz-${s.id}`, class: "guide-link", text: s.title, "data-id": s.id,
    onclick: (ev) => {
      ev.preventDefault();
      if (search.value) { search.value = ""; filter(body, "", count); }
      document.getElementById(`kilavuz-${s.id}`)?.scrollIntoView({ behavior: "smooth", block: "start" });
      sectionHook(s.id);
    },
  }));
  const main = el("div", { class: "guide-main" }, [
    el("div", { class: "guide-bar" }, [search, count]),
    body,
  ]);
  root.replaceChildren(
    el("aside", { class: "guide-side" }, [
      el("div", { class: "guide-title", text: "Kılavuz" }),
      el("nav", { class: "guide-toc", "aria-label": "İçindekiler" }, links),
    ]),
    main,
  );

  // The table of contents marks the section being read.
  const seen = new IntersectionObserver((entries) => {
    for (const e of entries) {
      if (!e.isIntersecting) continue;
      const id = e.target.id.replace("kilavuz-", "");
      for (const a of links) a.classList.toggle("on", a.dataset.id === id);
    }
  }, { root: main, rootMargin: "0px 0px -70% 0px" });
  for (const s of body.querySelectorAll(".g-section")) seen.observe(s);
}
