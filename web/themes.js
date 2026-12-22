// The themes a trader can pick, in the order the picker lists them. What each
// looks like is web/themes.css, written by web/themes/build.mjs; this list is
// only their names, so the pages need not carry the colours twice — a preview
// is an element with the theme's own data-theme on it.
//
// dark is what the account menu's toggle goes between. TradingView's frame is
// black, but its chart is white, so it counts as a light one.

export const THEMES = [
  { id: "kagit", name: "Kâğıt", sub: "Beyaz, sade", group: "acik", dark: false },
  { id: "krem", name: "Krem", sub: "Sıcak, gün ışığında", group: "acik", dark: false },
  { id: "tas", name: "Taş", sub: "Serin gri, parlamaz", group: "acik", dark: false },
  { id: "adacayi", name: "Adaçayı", sub: "Hafif yeşil, sakin", group: "acik", dark: false },
  { id: "pudra", name: "Pudra", sub: "Hafif pembe, yumuşak", group: "acik", dark: false },
  { id: "tradingview", name: "TradingView", sub: "Siyah çerçeve, beyaz grafik", group: "acik", dark: false },
  { id: "sepya", name: "Sepya", sub: "Kahve mürekkep, düşük parlama", group: "goz", dark: false },
  { id: "los", name: "Loş", sub: "Koyu gri, yumuşak kontrast", group: "goz", dark: true },
  { id: "kehribar", name: "Kehribar", sub: "Gece okuması, az mavi ışık", group: "goz", dark: true },
  { id: "kontrast", name: "Yüksek kontrast", sub: "En net okuma", group: "goz", dark: false },
  { id: "grafit", name: "Grafit", sub: "Nötr koyu gri, varsayılan", group: "koyu", dark: true },
  { id: "gece", name: "Gece", sub: "Koyu, sıcak", group: "koyu", dark: true },
  { id: "lacivert", name: "Lacivert", sub: "Koyu, serin", group: "koyu", dark: true },
  { id: "orman", name: "Orman", sub: "Koyu yeşil", group: "koyu", dark: true },
  { id: "murdum", name: "Mürdüm", sub: "Koyu mor", group: "koyu", dark: true },
  { id: "oled", name: "OLED", sub: "Tam siyah, pil dostu", group: "koyu", dark: true },
];

export const THEME_GROUPS = [["acik", "Açık"], ["goz", "Göz rahatlığı"], ["koyu", "Koyu"]];
export const DEFAULT_THEME = "grafit";
export const themeOf = (id) => THEMES.find((t) => t.id === id) || THEMES.find((t) => t.id === DEFAULT_THEME);
