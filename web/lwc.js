// The chart library, for the modules that draw with it. It is the largest file of
// the panel and most visits open on a page without a chart, so it is fetched when
// the first chart is drawn (chart.js openChart); LWC is null until then. A page
// that opens on the chart has asked for it from its head (themeboot.js).
export let LWC = null;
export const loadLWC = () => window.chartLibrary().then((library) => { LWC = library; });
