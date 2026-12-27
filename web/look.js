// The Görünüm page: the themes by their previews, and the choices beside
// them — with the system or not, which colours say up and down, how a rising
// candle is drawn, less movement. All of it is the account's (core.js,
// startLook).

import { el, onTheme, currentTheme, pickTheme, slotOf, followsSystem, followSystem, look, setLook, pageLang, setLang, LANGS, THEMES, THEME_GROUPS } from "./core.js";

// A preview is the panel in small, drawn in the theme's own tokens: the
// element wears the theme, so it cannot show a colour the panel would not.
const CANDLES = [[6, 22, 12, 9, 1], [18, 18, 11, 7, 1], [30, 16, 13, 12, 0], [42, 20, 12, 10, 0], [54, 13, 14, 13, 1], [66, 9, 12, 9, 1], [78, 12, 11, 7, 0], [90, 5, 13, 11, 1]];
const PREVIEW = `<svg viewBox="0 0 104 68" aria-hidden="true"><rect class="pv-bar" width="104" height="9"/><circle class="pv-live" cx="98" cy="4.5" r="1.6"/>
<text class="pv-price" x="6" y="22">98,264</text><text class="pv-chg" x="42" y="22">+1.2%</text>
<path class="pv-line" d="M0 28.5h104"/><g transform="translate(0 28)">${CANDLES.map(([x, y, h, body, up]) =>
    `<g class="${up ? "pv-up" : "pv-down"}"><path d="M${x + 3} ${y - 3}v${h + 5}"/><rect x="${x}" y="${y}" width="6" height="${body}"/></g>`).join("")}</g></svg>`;

function card(theme) {
  const button = el("button", { type: "button", class: "th-pick", "data-id": theme.id, title: theme.sub, onclick: () => pickTheme(theme.id) }, [
    el("span", { class: "th-view", "data-theme": theme.id, html: PREVIEW }),
    el("span", { class: "th-name", text: theme.name }),
    el("span", { class: "th-slot" }),
  ]);
  return button;
}

const row = (title, note, control) => el("div", { class: "lk-row" }, [
  el("div", { class: "lk-text" }, [el("b", { text: title }), el("span", { text: note })]), control,
]);
// choice is a pair of buttons, one of them on.
const choice = (label, options, get, set) => {
  const box = el("div", { class: "lk-seg", role: "group", "aria-label": label }, options.map(([value, text]) =>
    el("button", { type: "button", "data-value": value, onclick: () => set(value) }, text)));
  box.sync = () => { for (const b of box.children) b.setAttribute("aria-pressed", String(b.dataset.value === get())); };
  return box;
};
const toggle = (label, get, set) => {
  const box = el("input", { type: "checkbox", role: "switch", class: "lk-switch", "aria-label": label, onchange: (ev) => set(ev.target.checked) });
  box.sync = () => { box.checked = get(); };
  return box;
};
const swatches = (...tokens) => tokens.map((t) => el("i", { class: `lk-dot ${t}` }));

let root = null, controls = [];

export function showLook(host) {
  if (!root) {
    root = host;
    const auto = toggle("Sistemle değiştir", followsSystem, (on) => { followSystem(on); sync(); });
    const rise = choice("Yükseliş ve düşüş renkleri", [
      ["", [...swatches("green", "red"), "Yeşil · kırmızı"]],
      ["blue", [...swatches("blue", "orange"), "Mavi · turuncu"]],
    ], () => look("rise"), (v) => setLook("rise", v));
    const candle = choice("Yükselen mum", [["full", "Dolu"], ["hollow", "İçi boş"]],
      () => look("candle") || "full", (v) => setLook("candle", v));
    const motion = toggle("Hareketi azalt", () => look("motion") === "less", (on) => setLook("motion", on ? "less" : ""));
    const language = choice("Dil", LANGS, () => pageLang, (v) => { if (v !== pageLang) setLang(v); });
    controls = [auto, rise, candle, motion, language];
    root.append(
      el("h1", { class: "lk-title", text: "Görünüm" }),
      el("p", { class: "lk-note no-guest", text: "Seçimlerin hesabına kaydolur; telefonda ve bilgisayarda aynı olur." }),
      ...THEME_GROUPS.map(([group, name]) => el("section", { class: "lk-group" }, [
        el("h2", { text: name }),
        el("div", { class: "th-row" }, THEMES.filter((t) => t.group === group).map(card)),
      ])),
      el("section", { class: "lk-group lk-options" }, [
        el("h2", { text: "Seçenekler" }),
        row("Dil", "Sayfaların ve sana gelen bildirimlerin dili.", language),
        row("Sistemle değiştir", "Cihazın koyu görünüme geçince gece temasına, açığa dönünce gündüz temasına geçer. Açıkken koyu bir tema seçersen gecenin, açık bir tema seçersen gündüzün teması olur.", auto),
        row("Yükseliş ve düşüş", "Mavi · turuncu, kırmızıyla yeşili ayırmakta zorlanan gözler için.", rise),
        row("Yükselen mum", "İçi boş mumda yön renkten bağımsız da okunur.", candle),
        row("Hareketi azalt", "Fiyat parlamaları ve geçişler durur.", motion),
      ]),
    );
    onTheme(sync);
  }
  sync();
}

function sync() {
  const auto = followsSystem(), day = slotOf(false).id, night = slotOf(true).id, now = currentTheme();
  for (const b of root.querySelectorAll(".th-pick")) {
    const { id } = b.dataset;
    const slot = !auto ? "" : id === day ? "gündüz" : id === night ? "gece" : "";
    b.setAttribute("aria-pressed", String(auto ? !!slot : id === now));
    b.querySelector(".th-slot").textContent = slot;
  }
  controls.forEach((c) => c.sync());
}
