// Serves what the browser suites' server would otherwise fetch from the
// internet: the economic calendar, in ForexFactory's weekly XML, with events
// placed around the moment it is asked for, so the next release, the
// countdown and the side panel look the same on every run. And the prop
// firms' pages, as the suite that has them read puts them here (rules.mjs):
// PUT /pages/ftmo.com/en/ and then GET it.
//
//   node e2e/fixtures.mjs 18751    # then -calendar-url http://127.0.0.1:18751/calendar.xml
import { createServer } from "node:http";

const port = Number(process.argv[2] || 18751);

// GMT, the way the export writes them: "12-06-2026" and "2:30pm".
const day = (t) => `${String(t.getUTCMonth() + 1).padStart(2, "0")}-${String(t.getUTCDate()).padStart(2, "0")}-${t.getUTCFullYear()}`;
const clock = (t) => {
  const h = t.getUTCHours(), m = String(t.getUTCMinutes()).padStart(2, "0");
  return `${h % 12 || 12}:${m}${h < 12 ? "am" : "pm"}`;
};

function calendar(now) {
  const at = (minutes) => new Date(Math.floor(now / 60000) * 60000 + minutes * 60000);
  const events = [
    { title: "CPI y/y", country: "GBP", t: at(-180), impact: "Medium", forecast: "2.4%", previous: "2.6%" },
    { title: "Non-Farm Employment Change", country: "USD", t: at(30), impact: "High", forecast: "150K", previous: "227K" },
    { title: "ECB Press Conference", country: "EUR", t: at(120), impact: "High", forecast: "", previous: "" },
    { title: "Building Permits", country: "CAD", t: at(300), impact: "Low", forecast: "", previous: "" },
    { title: "BOJ Policy Rate", country: "JPY", t: at(24 * 60), impact: "High", forecast: "0.50%", previous: "0.25%" },
    { title: "Bank Holiday", country: "CNY", t: at(0), impact: "Holiday", time: "All Day" },
    { title: "OPEC-JMMC Meetings", country: "ALL", t: at(26 * 60), impact: "Medium", time: "Tentative" },
  ];
  const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;");
  return `<?xml version="1.0" encoding="windows-1252"?>\n<weeklyevents>\n` + events.map((e) =>
    `<event><title>${esc(e.title)}</title><country>${e.country}</country><date><![CDATA[${day(e.t)}]]></date>` +
    `<time><![CDATA[${e.time || clock(e.t)}]]></time><impact><![CDATA[${e.impact}]]></impact>` +
    `<forecast><![CDATA[${e.forecast || ""}]]></forecast><previous><![CDATA[${e.previous || ""}]]></previous>` +
    `<url>https://www.forexfactory.com/calendar</url></event>`).join("\n") + `\n</weeklyevents>\n`;
}

const pages = new Map();

createServer((req, res) => {
  if (req.url.startsWith("/pages/")) {
    if (req.method === "PUT") {
      let body = "";
      req.on("data", (c) => { body += c; });
      req.on("end", () => { pages.set(req.url, body); res.writeHead(204); res.end(); });
      return;
    }
    const page = pages.get(req.url);
    res.writeHead(page === undefined ? 404 : 200, { "Content-Type": "text/html; charset=utf-8" });
    res.end(page);
    return;
  }
  if (req.url.split("?")[0] === "/calendar.xml") {
    res.writeHead(200, { "Content-Type": "application/xml" });
    res.end(calendar(Date.now()));
    return;
  }
  res.writeHead(404);
  res.end();
}).listen(port, "127.0.0.1", () => console.log(`fixtures: http://127.0.0.1:${port}`));
