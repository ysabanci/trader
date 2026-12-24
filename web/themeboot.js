// Puts the chosen theme on before anything is drawn: a plain script in the
// head, after the stylesheets. From the module at the end of the page the
// theme arrived after the first paint, and a light theme opened with a dark
// flash. The sign-in pages load it too.
(() => {
  // The three looks before the themes had names (2026-12).
  const RENAMED = { dark: "grafit", light: "kagit", mixed: "tradingview" };
  const root = document.documentElement;
  let theme = null;
  try {
    const kept = (key) => localStorage.getItem(key);
    theme = kept("terminal-theme");
    if (RENAMED[theme]) localStorage.setItem("terminal-theme", theme = RENAMED[theme]);
    // With the system: the night theme while it is dark, the day's otherwise.
    if (kept("theme.auto")) theme = matchMedia("(prefers-color-scheme: dark)").matches ? kept("theme.dark") : kept("theme.light") || "kagit";
    // The choices beside the theme (core.js setLook).
    for (const key of ["rise", "candle", "motion"]) if (kept(`look.${key}`)) root.dataset[key] = kept(`look.${key}`);
  } catch { /* storage blocked: the default theme */ }
  root.dataset.theme = theme || "grafit";
  // A language asked for in the address is on by now and kept (language.go): a
  // reload later should open in the last one chosen, not in this one.
  if (/[?&]lang=/.test(location.search)) {
    const here = new URL(location.href);
    here.searchParams.delete("lang");
    history.replaceState(null, "", here);
  }
  // Opened from an iPhone's home screen, the page lies under the clock.
  if (navigator.standalone) root.classList.add("ios-app");
  // The page's markup opens on the chart; at another address its frame is
  // kept back until the app has drawn the right one (style.css, app.js show).
  if (!/^\/(grafik|chartgo)(\/|$)/.test(location.pathname)) root.dataset.first = "other";
  // The browser's own bar takes the colour of the panel's top bar.
  const bar = getComputedStyle(root).getPropertyValue("--bar").trim();
  if (bar) document.querySelector('meta[name="theme-color"]')?.setAttribute("content", bar);
})();
