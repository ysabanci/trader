// Puts the chosen theme on before anything is drawn: a plain script in the
// head, after the stylesheets. From the module at the end of the page the
// theme arrived after the first paint, and a light theme opened with a dark
// flash. The sign-in pages load it too.
(() => {
  // The three looks before the themes had names (2026-12).
  const RENAMED = { dark: "grafit", light: "kagit", mixed: "tradingview" };
  // The look is the account's (internal/server/look.go), and this browser's copy
  // of it is what a page is first painted in: each choice, and its key here.
  const KEYS = { theme: "terminal-theme", auto: "theme.auto", light: "theme.light", dark: "theme.dark", rise: "look.rise", candle: "look.candle", motion: "look.motion" };
  const root = document.documentElement;
  const kept = (name) => { try { return localStorage.getItem(KEYS[name]) || ""; } catch { return ""; /* storage blocked: the default theme */ } };
  const keep = (name, value) => { try { if (value) localStorage.setItem(KEYS[name], value); else localStorage.removeItem(KEYS[name]); } catch { /* it lasts as long as the page */ } };
  const wear = () => {
    if (RENAMED[kept("theme")]) keep("theme", RENAMED[kept("theme")]);
    // With the system: the night theme while it is dark, the day's otherwise.
    const theme = !kept("auto") ? kept("theme") : matchMedia("(prefers-color-scheme: dark)").matches ? kept("dark") : kept("light") || "kagit";
    root.dataset.theme = theme || "grafit";
    // The choices beside the theme (core.js setLook).
    for (const name of ["rise", "candle", "motion"]) if (kept(name)) root.dataset[name] = kept(name); else delete root.dataset[name];
  };
  wear();
  // For the pages that hear what the account's is (core.js, login.js).
  window.panelLook = {
    wear,
    kept: () => Object.fromEntries(Object.keys(KEYS).map((name) => [name, kept(name)]).filter(([, value]) => value)),
    keep: (look) => { for (const name of Object.keys(KEYS)) keep(name, look[name]); },
  };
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
  // The chart library comes when a chart is first drawn (lwc.js). A page that opens
  // on the chart asks for it here, beside its modules and not after them.
  let library = null;
  window.chartLibrary = () => library ||= new Promise((done, fail) => {
    const s = document.createElement("script");
    s.src = document.querySelector('link[rel="chart-library"]').href;
    s.onload = () => done(window.LightweightCharts);
    s.onerror = () => { library = null; s.remove(); fail(new Error("Grafik yüklenemedi, bağlantını kontrol et")); };
    document.head.append(s);
  });
  if (/^\/(grafik|chartgo)(\/|$)/.test(location.pathname) && document.querySelector('link[rel="chart-library"]')) window.chartLibrary().catch(() => { /* asked for again with the chart */ });
  // The browser's own bar takes the colour of the panel's top bar.
  const bar = getComputedStyle(root).getPropertyValue("--bar").trim();
  if (bar) document.querySelector('meta[name="theme-color"]')?.setAttribute("content", bar);
})();
