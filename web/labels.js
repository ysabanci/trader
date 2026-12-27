// The chart's labels of one frame, by the box each was written in, so a layer
// whose names come later can keep clear of the ones already there. The chart
// clears it before each repaint; a layer notes every label it writes.

const board = [];
const covers = [];

// drawPart writes a label part's text from x, on the line y. Its ✕ is drawn,
// not written: the face has none, so what a canvas showed for it was up to the
// device's other fonts.
export function drawPart(ctx, text, x, y, color) {
  if (text !== "✕") {
    ctx.fillStyle = color;
    ctx.fillText(text, x, y + 0.5);
    return;
  }
  const w = ctx.measureText(text).width, r = 3.5, cx = x + w / 2;
  ctx.strokeStyle = color;
  ctx.lineWidth = 1.2;
  ctx.beginPath();
  ctx.moveTo(cx - r, y - r); ctx.lineTo(cx + r, y + r);
  ctx.moveTo(cx + r, y - r); ctx.lineTo(cx - r, y + r);
  ctx.stroke();
}

// CORNER is how round a label's corners are: enough to be told from a candle,
// whose edges are prices, and little enough for a box 18 px high.
const CORNER = 5;

// tagBox paints a part of a label, with a border where it has one. Only the
// label's own ends are round (first, last): its parts read as one piece.
export function tagBox(ctx, x, y, w, h, { fill, border }, first = true, last = true) {
  const box = (inset) => {
    const a = first ? CORNER - inset : 0, b = last ? CORNER - inset : 0;
    ctx.beginPath();
    if (ctx.roundRect) ctx.roundRect(x + inset, y + inset, w - inset * 2, h - inset * 2, [a, b, b, a]);
    else ctx.rect(x + inset, y + inset, w - inset * 2, h - inset * 2);
  };
  ctx.fillStyle = fill;
  box(0);
  ctx.fill();
  if (!border) return;
  ctx.strokeStyle = border;
  ctx.lineWidth = 1;
  box(0.5);
  ctx.stroke();
}

export function clearLabels() {
  board.length = 0;
  covers.length = 0;
}

// noteLabel records the box a label was written in, in pane pixels.
export function noteLabel(x0, y0, x1, y1) {
  board.push({ x0, y0, x1, y1 });
}

// labelBoard is this frame's boxes so far; a layer placing its own labels
// adds to it as it goes.
export function labelBoard() {
  return board;
}

// noteCover records a box an element lying over the pane covers — the
// session table — in pane pixels: a name that would fall under it is written
// beside it instead, and none is moved under it.
export function noteCover(x0, y0, x1, y1) {
  covers.push({ x0, y0, x1, y1 });
  board.push({ x0, y0, x1, y1 });
}

// coverOver is the cover a label's box would fall under, or null.
export function coverOver(r) {
  return covers.find((c) => r.x0 < c.x1 && c.x0 < r.x1 && r.y0 < c.y1 && c.y0 < r.y1) || null;
}

// nameColumn is where the names of the levels running past the newest bar
// start, the key levels' and the ICT objects' alike, so they read as one
// column: three bars after it, as on TradingView, and never closer than 12px.
//   lastX    the newest bar's x, or null when it is off the pane
//   spacing  the bar spacing
//   paneW    the pane's width
export function nameColumn(lastX, spacing, paneW) {
  return (lastX ?? paneW) + Math.max(12, 3 * spacing);
}

/* ── labels that would lie over one another ─────────────────────────── */

// spread finds the heights at which boxes that belong at heights of their own
// can stand without covering one another: as near to those as they fit, in the
// same order, between top and bottom. An item is {y, up, down, weight}: how far
// its box reaches above and below y, and how hard it holds its place against
// the others (1 where unsaid). The heights come back in the order asked.
export function spread(items, top, bottom) {
  const order = items.map((_, i) => i).sort((a, b) => items[a].y - items[b].y || a - b);
  // With the room taken by the boxes above it counted off, a height may only
  // grow from one box to the next: neighbours out of turn stand together, at
  // the mean of where they belong.
  const room = [], groups = [];
  let used = 0;
  order.forEach((i, k) => {
    const it = items[i], w = it.weight || 1;
    if (k) used += items[order[k - 1]].down + it.up;
    room[i] = used;
    groups.push({ of: [i], w, mean: it.y - used });
    while (groups.length > 1 && groups.at(-2).mean > groups.at(-1).mean) {
      const b = groups.pop(), a = groups.at(-1);
      a.mean = (a.mean * a.w + b.mean * b.w) / (a.w + b.w);
      a.w += b.w;
      a.of.push(...b.of);
    }
  });
  if (!order.length) return [];
  // Too many for the height there is: they run out at the bottom.
  const lo = top + items[order[0]].up, hi = Math.max(lo, bottom - items[order.at(-1)].down - used);
  const out = [];
  for (const g of groups) for (const i of g.of) out[i] = Math.max(lo, Math.min(hi, g.mean)) + room[i];
  return out;
}

export const HOLDS = 1e6; // the weight of a box the others make way for

// between is where a column of boxes may stand when something lies over its top
// or its foot (the legend, the session table): clear of both, unless they would
// not fit there.
export function between(items, from, to, bottom) {
  const need = items.reduce((sum, it) => sum + it.up + it.down, 0);
  if (to - from >= need) return [from, to];
  return from > 0 ? [Math.max(0, bottom - need), bottom] : [0, bottom];
}

// AXIS is the price axis's own label (Lightweight Charts, 12px type): the text
// starts under the axis's figures, and its box ends just past it, round there
// as the chart's other labels are.
const AXIS = { type: 12, text: 11, tail: 5, h: 18, r: CORNER };

// axisLabelWidth is how wide the axis makes the box of a price. It measures
// every figure from 2 up as a 0, so that the box does not breathe with them.
function axisLabelWidth(ctx, text, font) {
  ctx.font = `${AXIS.type}px ${font}`;
  return Math.ceil(ctx.measureText(text.replace(/[2-9]/g, "0")).width) + AXIS.text + AXIS.tail;
}

// priceTag is a line's price for the axis in its colours ({fill, ink, edge}),
// with a second line under it when there is one (the last price's countdown).
// Tags are collected while the chart is painted ({y, up, down, weight,
// draw(ctx, y, x, right)}) and written at its end by paintTags.
//   below  the height to leave for a label of the library's own above it
export function priceTag(y, text, { fill, ink, edge }, font, { under = "", weight, below = 0 } = {}) {
  const h = AXIS.h + (under ? 15 : 0);
  return { y, weight, up: AXIS.h / 2, down: below + h - AXIS.h / 2 + 1, draw: (ctx, at, x, right) => {
    const w = axisLabelWidth(ctx, text, font), top = Math.round(at - AXIS.h / 2) + below;
    const left = Math.min(x, right - w); // the percentage scale's axis is narrower than a price
    const box = (inset) => {
      const at = [left + inset, top + inset, w - inset * 2, h - inset * 2];
      ctx.beginPath();
      if (ctx.roundRect) ctx.roundRect(...at, [0, AXIS.r, AXIS.r, 0]);
      else ctx.rect(...at);
    };
    box(0);
    ctx.fillStyle = fill;
    ctx.fill();
    if (edge) {
      box(0.5);
      ctx.strokeStyle = edge;
      ctx.lineWidth = 1;
      ctx.stroke();
    }
    ctx.fillStyle = ink;
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    ctx.fillText(text, left + AXIS.text, top + AXIS.h / 2 + 0.5);
    if (under) {
      ctx.font = `11px ${font}`;
      ctx.fillText(under, left + AXIS.text, top + AXIS.h + 6);
    }
  } };
}

// paintTags writes the prices of a chart's lines on its price axis, from x to
// right, none over another and none over the last price: a stop two ticks from
// the entry is read as well as one far from it. A line out of sight has no tag.
// The line between two is the chart's ground, not a slice of the axis's figures.
// It answers the heights they took, [from, to].
export function paintTags(ctx, tags, x, right, bottom, ground) {
  const seen = tags.filter((t) => t.y >= 0 && t.y <= bottom);
  return spread(seen, 0, bottom).map((y, i) => {
    const to = y + seen[i].down;
    ctx.save();
    ctx.fillStyle = ground;
    ctx.fillRect(x + 1, Math.round(to) - 1, right - x - 1, 1);
    seen[i].draw(ctx, y, x, right);
    ctx.restore();
    return [y - seen[i].up, to];
  });
}
