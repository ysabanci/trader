// The chart's labels of one frame, by the box each was written in, so a layer
// whose names come later can keep clear of the ones already there. The chart
// clears it before each repaint; a layer notes every label it writes.

const board = [];
const covers = [];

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
