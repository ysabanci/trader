// The chart as a picture: the candles with every object on them, under a head that
// says whose it is and what it shows, as TradingView writes it, so that it explains
// itself wherever it is sent. The camera's dialog hands it over as a file or on the
// clipboard, and adds it to the saved charts.

import { $, css, el, guard, pct, post, signed, ticker, toast, venueName, whoAmI } from "./core.js";
import { CHART_FONT, lastBar, price, state, zoneStamp } from "./chart.js";

const PAD = 12;

// headLines is what stands over the chart, each line a size and its words with
// their colours: who and when, then what is on it and the last bar's prices. In a
// narrow picture these take a line of their own, and there the close alone when
// they do not fit that either.
function headLines(ctx, k, width, who) {
  const ink = css("--text"), muted = css("--text-muted"), bar = lastBar();
  const lines = [[12, [who && [who, ink, 600], [`${who ? " · " : ""}${zoneStamp()} · Terminal`, muted]].filter(Boolean)]];
  const title = [[ticker(state.symbol), ink, 600], [` · ${state.interval} · ${venueName(state.symbol)}`, muted]];
  if (!bar) return [...lines, [14, title]];
  const o = bar.open ?? bar.value, c = bar.close ?? bar.value, tone = css(c >= o ? "--up" : "--down");
  const v = (letter, value) => [[`  ${letter} `, muted], [price(value), tone]];
  const close = [...v("K", c), [`  ${signed(c - o, price)} (${pct(o ? ((c - o) / o) * 100 : 0)})`, tone]];
  const all = bar.open === undefined ? close : [...v("A", bar.open), ...v("Y", bar.high), ...v("D", bar.low), ...close];
  const fits = (parts) => widthOf(ctx, k, 13, parts) <= width - 2 * PAD * k;
  if (fits([...title, ...all])) return [...lines, [13, [...title, ...all]]];
  return [...lines, [13, title], [13, trimmed(fits(all) ? all : close)]];
}

// trimmed is a run of words without the space that parted it from the one before.
const trimmed = ([[first, ...rest], ...more]) => [[first.trimStart(), ...rest], ...more];

const face = (k, size, weight = 400) => `${weight} ${size * k}px ${CHART_FONT}`;

function widthOf(ctx, k, size, parts) {
  let w = 0;
  for (const [text, , weight] of parts) { ctx.font = face(k, size, weight); w += ctx.measureText(text).width; }
  return w;
}

// chartPicture draws it, in the screen's own pixels; head is how much of its
// height is the head's.
export async function chartPicture() {
  const me = await whoAmI().catch(() => null); // without a name the rest still says enough
  const L = state.layer, held = [L.selected, L.hover];
  // What is held in the hand is no part of the analysis: its rings stay out.
  [L.selected, L.hover] = [null, null];
  L.redraw();
  const base = state.chart.takeScreenshot(), over = $("#draw-layer"), under = $("#under-layer");
  const k = base.width / over.getBoundingClientRect().width;
  const out = document.createElement("canvas"), ctx = out.getContext("2d");
  const lines = headLines(ctx, k, base.width, me?.guest ? "" : me?.username || me?.firstName || "");
  const head = Math.round((PAD + lines.length * 20) * k);
  out.width = base.width;
  out.height = base.height + head;
  ctx.fillStyle = css("--chart-bg");
  ctx.fillRect(0, 0, out.width, out.height);
  ctx.textBaseline = "middle";
  lines.forEach(([size, parts], i) => {
    let x = PAD * k;
    for (const [text, colour, weight] of parts) {
      ctx.font = face(k, size, weight);
      ctx.fillStyle = colour;
      ctx.fillText(text, x, (PAD + 8 + i * 20) * k);
      x += ctx.measureText(text).width;
    }
  });
  // The library paints the candles; the drawings are on two canvases of ours, one
  // under them and one over. Scaled by width only: the library rounds the picture's
  // height its own way, and stretching a layer to it would move every object off
  // its price.
  const layer = (c) => ctx.drawImage(c, 0, head, out.width, c.height * (out.width / c.width));
  layer(under);
  ctx.drawImage(base, 0, head);
  layer(over);
  [L.selected, L.hover] = held;
  L.redraw();
  return { canvas: out, head };
}

function download(file) {
  const url = URL.createObjectURL(file);
  el("a", { href: url, download: file.name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 30e3);
}

export const openPicture = guard(async () => {
  if (!state.symbol || !state.chart) return;
  const { canvas, head } = await chartPicture();
  const image = canvas.toDataURL("image/png"), blob = await new Promise((done) => canvas.toBlob(done, "image/png"));
  const name = `${ticker(state.symbol)} ${state.interval} ${zoneStamp()}`;
  const file = new File([blob], `${name.replace(/[^\p{L}\p{N}]+/gu, "-")}.png`, { type: "image/png" });
  const range = state.chart.timeScale().getVisibleRange(), dlg = $("#save-dialog");

  $("#save-preview").src = image;
  $("#save-preview").dataset.head = String(head);
  $("#save-more").open = false;
  $("#save-name").value = `${ticker(state.symbol)} ${state.interval} ${new Date().toLocaleDateString("tr-TR")}`;
  $("#save-note").value = "";
  $("#save-tags").value = "";

  $("#pic-download").onclick = () => download(file);
  $("#pic-copy").hidden = !(navigator.clipboard?.write && window.ClipboardItem);
  $("#pic-copy").onclick = guard(async () => {
    await navigator.clipboard.write([new ClipboardItem({ "image/png": blob })]);
    toast("Resim kopyalandı");
  });
  $("#pic-share").hidden = !navigator.canShare?.({ files: [file] });
  $("#pic-share").onclick = guard(async () => {
    try { await navigator.share({ files: [file] }); } catch (err) { if (err.name !== "AbortError") throw err; }
  });
  $("#save-cancel").onclick = () => dlg.close("cancel");
  $("#save-form").onsubmit = guard(async (ev) => {
    ev.preventDefault();
    await post("/api/snapshots", {
      name: $("#save-name").value.trim(),
      symbol: state.symbol,
      interval: state.interval,
      note: $("#save-note").value.trim(),
      tags: $("#save-tags").value.split(",").map((s) => s.trim()).filter(Boolean),
      from: range ? new Date(range.from * 1000).toISOString() : "",
      to: range ? new Date(range.to * 1000).toISOString() : "",
      drawings: JSON.stringify(state.layer.exportItems()),
      image,
    });
    dlg.close("saved");
    toast("Grafik kaydedildi");
    document.dispatchEvent(new CustomEvent("snapshots-changed"));
  });
  dlg.returnValue = "";
  dlg.showModal();
});
