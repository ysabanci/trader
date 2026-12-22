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
    theme = localStorage.getItem("terminal-theme");
    if (RENAMED[theme]) localStorage.setItem("terminal-theme", theme = RENAMED[theme]);
  } catch { /* storage blocked: the default theme */ }
  root.dataset.theme = theme || "grafit";
  // The browser's own bar takes the colour of the panel's top bar.
  const bar = getComputedStyle(root).getPropertyValue("--bar").trim();
  if (bar) document.querySelector('meta[name="theme-color"]')?.setAttribute("content", bar);
})();
